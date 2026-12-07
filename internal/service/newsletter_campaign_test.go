package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
)

type campaignTestDocuments struct {
	document *core.Document
	loads    int
}

func (d *campaignTestDocuments) Get(context.Context, core.UserAccess, int64) (*core.Document, error) {
	return d.document, nil
}

func (d *campaignTestDocuments) EmailBody(context.Context, *core.Document) ([]core.DocumentEditable, error) {
	d.loads++
	return []core.DocumentEditable{{Name: "body", Data: json.RawMessage(`{"text":"Snapshot"}`)}}, nil
}

type campaignTestSites struct{ site *core.Site }

func (s campaignTestSites) GetSite(context.Context, int64) (*core.Site, error) {
	return s.site, nil
}

type campaignTestQueue struct {
	snapshots []store.NewsletterSnapshot
	userID    int64
	calls     int
}

func (q *campaignTestQueue) Create(_ context.Context, _, _ int64, userID *int64, snapshots []store.NewsletterSnapshot) (int64, error) {
	q.calls++
	q.snapshots = snapshots
	if userID != nil {
		q.userID = *userID
	}
	return 123, nil
}

func TestNewsletterCampaignFreezesPersonalizedSnapshots(t *testing.T) {
	source := &testNewsletterRecipientSource{
		objects: []store.NewsletterCandidateObject{
			{ID: 1, Path: "/one", Data: json.RawMessage(`{"email":"one@example.test","name":"One"}`)},
			{ID: 2, Path: "/two", Data: json.RawMessage(`{"email":"two@example.test","name":"Two"}`)},
		},
		consents: []store.NewsletterConfirmedConsent{{ID: 10, Email: "one@example.test"}, {ID: 11, Email: "two@example.test"}},
	}
	document := &core.Document{ID: 7, SiteID: 2, Path: "/newsletter", Type: core.DocumentTypeEmail, Published: true, Template: "site/emails/newsletter.html", EmailFrom: "sender@example.test", EmailSubject: "Frozen"}
	documents := &campaignTestDocuments{document: document}
	class := &core.ObjectClass{ID: 42, Key: "contact", Name: "Contact", Definition: json.RawMessage(`{"fields":[{"name":"email","type":"email"}]}`)}
	selector := NewNewsletterRecipientSelector(source, testNewsletterClass{class}, documents)
	tmpl := template.Must(template.New("newsletter").Parse(`<p>{{.Object.name}}</p><a href="{{.UnsubscribeURL}}">Abmelden</a>`))
	render := func(_ context.Context, _ *core.Document, _ []core.DocumentEditable, _ string, data map[string]any) (string, error) {
		var output bytes.Buffer
		if err := tmpl.Execute(&output, data); err != nil {
			return "", err
		}
		return output.String(), nil
	}
	mails := NewMailService(Config{SMTPHost: "fake"}, &recordingSender{}, &recordingMailLog{}, render, documents)
	queue := &campaignTestQueue{}
	service := NewNewsletterCampaignService(selector, mails, campaignTestSites{&core.Site{ID: 2, Domains: []string{"example.test"}}}, queue)
	filter := NewsletterRecipientFilter{DocumentID: 7, ClassID: 42, EmailField: "email", Data: json.RawMessage(`{}`)}
	access := core.UserAccess{UserID: 9, IsAdmin: true}
	preview, err := selector.Preview(context.Background(), access, filter)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := preview.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	id, result, err := service.Start(context.Background(), access, filter, fingerprint)
	if err != nil || id != 123 || len(result.Recipients) != 2 || queue.calls != 1 || queue.userID != 9 || documents.loads != 1 {
		t.Fatalf("campaign=%d recipients=%d queue calls=%d user=%d editable loads=%d error=%v", id, len(result.Recipients), queue.calls, queue.userID, documents.loads, err)
	}
	if len(queue.snapshots) != 2 || queue.snapshots[0].Recipient != "one@example.test" ||
		!strings.Contains(queue.snapshots[0].HTMLBody, "<p>One</p>") || !strings.Contains(queue.snapshots[1].HTMLBody, "<p>Two</p>") ||
		queue.snapshots[0].UnsubscribePlaceholder == queue.snapshots[1].UnsubscribePlaceholder {
		t.Fatalf("snapshots = %+v", queue.snapshots)
	}
	for _, snapshot := range queue.snapshots {
		if !strings.Contains(snapshot.HTMLBody, "https://example.test/_tonkago/newsletter/unsubscribe?token=") ||
			!core.HasNewsletterUnsubscribeLink(snapshot.HTMLBody, snapshot.UnsubscribePlaceholder) {
			t.Fatal("snapshot has no site unsubscribe link")
		}
	}
	source.objects[0].Data = json.RawMessage(`{"email":"one@example.test","name":"Changed"}`)
	if _, _, err := service.Start(context.Background(), access, filter, fingerprint); !errors.Is(err, core.ErrConflict) || queue.calls != 1 {
		t.Fatalf("changed audience was accepted: %v", err)
	}
	if _, _, err := service.Start(context.Background(), core.UserAccess{IsAdmin: true}, filter, fingerprint); !errors.Is(err, core.ErrForbidden) || queue.calls != 1 {
		t.Fatalf("anonymous campaign was accepted: %v", err)
	}
}

func TestNewsletterSnapshotLinkRequiresSingleMatchingSite(t *testing.T) {
	placeholder := strings.Repeat("x", 43)
	expected, err := url.Parse("https://example.test/_tonkago/newsletter/unsubscribe?token=" + placeholder)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		body string
		want bool
	}{
		{"site link", fmt.Sprintf(`<a href="%s">Abmelden</a>`, expected), true},
		{"wrong host", `<a href="https://other.test/_tonkago/newsletter/unsubscribe?token=` + placeholder + `">Abmelden</a>`, false},
		{"wrong scheme", `<a href="http://example.test/_tonkago/newsletter/unsubscribe?token=` + placeholder + `">Abmelden</a>`, false},
		{"placeholder outside link", fmt.Sprintf(`<a href="%s">Abmelden</a><p>%s</p>`, expected, placeholder), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := validNewsletterSnapshotLink(tt.body, placeholder, expected); got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}
