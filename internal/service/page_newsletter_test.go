package service

import (
	"context"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
	"github.com/tonkago/tonkago/site"
)

func TestNewsletterSubscriptionRejectsUnsafeDeliveryConfiguration(t *testing.T) {
	db := dbtest.New(t)
	consents := NewNewsletterConsentService(store.NewNewsletterConsents(db.Queries()))
	sender := &recordingSender{}
	documents := systemMailDocuments{core.Document{ID: 1, SiteID: 1, Type: core.DocumentTypeEmail, Published: true, EmailFrom: "sender@example.test"}}
	currentSite := &core.Site{ID: 1, Domains: []string{"site.example.test"}}
	input := site.NewsletterSubscription{Email: "subscriber@example.test", ConsentText: "Updates", ConfirmationDocumentID: 1}
	subscriber := NewPageNewsletterSubscriber(consents,
		NewMailService(Config{SMTPHost: "fake", MailDebugTo: "sink@example.test"}, sender, &recordingMailLog{}, nil, documents), currentSite, true)
	if err := subscriber.Subscribe(db.Ctx, input); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("mismatched debug recipient: %v", err)
	}
	if len(sender.messages) != 0 {
		t.Fatal("sent confirmation to debug recipient")
	}
	var count int
	if err := db.Pool.QueryRow(db.Ctx, "SELECT count(*) FROM newsletter_consents").Scan(&count); err != nil || count != 0 {
		t.Fatalf("unexpected consent records: %d, %v", count, err)
	}
	documents.document.Published = false
	subscriber = NewPageNewsletterSubscriber(consents,
		NewMailService(Config{SMTPHost: "fake"}, sender, &recordingMailLog{}, nil, documents), currentSite, true)
	if err := subscriber.Subscribe(db.Ctx, input); !errors.Is(err, core.ErrInvalid) || len(sender.messages) != 0 {
		t.Fatalf("unpublished confirmation document: %v", err)
	}
	documents.document.Published, documents.document.SiteID = true, 2
	subscriber = NewPageNewsletterSubscriber(consents,
		NewMailService(Config{SMTPHost: "fake"}, sender, &recordingMailLog{}, nil, documents), currentSite, true)
	if err := subscriber.Subscribe(db.Ctx, input); !errors.Is(err, core.ErrInvalid) || len(sender.messages) != 0 {
		t.Fatalf("other site's confirmation document: %v", err)
	}
}

func TestNewsletterSubscriptionReportsAmbiguousDelivery(t *testing.T) {
	db := dbtest.New(t)
	consents := NewNewsletterConsentService(store.NewNewsletterConsents(db.Queries()))
	sender := &recordingSender{err: &mail.DeliveryUnknown{Err: errors.New("connection lost")}}
	documents := systemMailDocuments{core.Document{ID: 1, SiteID: 1, Type: core.DocumentTypeEmail, Published: true, EmailFrom: "sender@example.test"}}
	subscriber := NewPageNewsletterSubscriber(consents,
		NewMailService(Config{SMTPHost: "fake"}, sender, &recordingMailLog{}, nil, documents),
		&core.Site{ID: 1, Domains: []string{"site.example.test"}}, true)
	err := subscriber.Subscribe(context.Background(), site.NewsletterSubscription{
		Email: "subscriber@example.test", ConsentText: "Updates", ConfirmationDocumentID: 1,
	})
	var unknown *site.DeliveryUnknown
	if !errors.As(err, &unknown) || len(sender.messages) != 1 {
		t.Fatalf("ambiguous confirmation delivery: %v", err)
	}
	if confirmed, err := consents.Confirmed(db.Ctx, 1, "subscriber@example.test"); err != nil || confirmed {
		t.Fatalf("unconfirmed after ambiguous delivery: %v, %v", confirmed, err)
	}
}
