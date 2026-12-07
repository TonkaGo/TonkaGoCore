package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestNewsletterWorkerPersistsResultsAndSkipsRevokedConsent(t *testing.T) {
	db := dbtest.New(t)
	var document, class, object, firstConsent, secondConsent int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type, published)
		VALUES (1, 'newsletter', '/newsletter', 'email', true) RETURNING id`).Scan(&document); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO object_classes (key, name, definition)
		VALUES ('newsletter_test', 'Newsletter Test', '{}') RETURNING id`).Scan(&class); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO objects (key, path, type, class_id)
		VALUES ('subscriber', '/subscriber', 'object', $1) RETURNING id`, class).Scan(&object); err != nil {
		t.Fatal(err)
	}
	for i, target := range []*int64{&firstConsent, &secondConsent} {
		email := []string{"first@example.test", "second@example.test"}[i]
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO newsletter_consents (site_id, email, status, consent_text, confirmed_at)
			VALUES (1, $1, 'confirmed', 'Updates', now()) RETURNING id`, email).Scan(target); err != nil {
			t.Fatal(err)
		}
	}
	queue := store.NewNewsletterQueue(db.Pool, db.Queries())
	placeholder := strings.Repeat("x", 43)
	campaign, err := queue.Create(db.Ctx, 1, document, nil, []store.NewsletterSnapshot{
		{ConsentID: firstConsent, ObjectID: object, Recipient: "first@example.test", Sender: "sender@example.test", Subject: "Frozen", HTMLBody: `<p>Snapshot 1</p><a href="https://example.test/_tonkago/newsletter/unsubscribe?token=` + placeholder + `">Unsubscribe</a>`, UnsubscribePlaceholder: placeholder},
		{ConsentID: secondConsent, ObjectID: object, Recipient: "second@example.test", Sender: "sender@example.test", Subject: "Frozen", HTMLBody: `<p>Snapshot 2</p><a href="https://example.test/_tonkago/newsletter/unsubscribe?token=` + placeholder + `">Unsubscribe</a>`, UnsubscribePlaceholder: placeholder},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, "UPDATE newsletter_consents SET status = 'unsubscribed' WHERE id = $1", firstConsent); err != nil {
		t.Fatal(err)
	}
	sender := &recordingSender{}
	mails := NewMailService(Config{SMTPHost: "fake", MailDebugTo: "sink@example.test"}, sender, store.NewEmailLogs(db.Queries()), nil, nil)
	worker := NewNewsletterWorker(queue, mails)
	if processed, err := worker.ProcessOne(db.Ctx, 60); err != nil || !processed || len(sender.messages) != 0 {
		t.Fatalf("revoked: processed=%v error=%v sends=%d", processed, err, len(sender.messages))
	}
	if _, err := db.Pool.Exec(db.Ctx, "UPDATE newsletter_throttle SET next_send_at = now()"); err != nil {
		t.Fatal(err)
	}
	if processed, err := worker.ProcessOne(db.Ctx, 60); err != nil || !processed || len(sender.messages) != 1 {
		t.Fatalf("send: processed=%v error=%v sends=%d", processed, err, len(sender.messages))
	}
	if sender.messages[0].To[0] != "sink@example.test" || !strings.HasPrefix(sender.messages[0].HTMLBody, "<p>Snapshot 2</p>") ||
		strings.Contains(sender.messages[0].HTMLBody, placeholder) {
		t.Fatalf("snapshot = %+v", sender.messages[0])
	}
	unsubscribe := strings.TrimPrefix(sender.messages[0].HTMLBody, `<p>Snapshot 2</p><a href="https://example.test/_tonkago/newsletter/unsubscribe?token=`)
	unsubscribe = strings.TrimSuffix(unsubscribe, `">Unsubscribe</a>`)
	var savedBody string
	if err := db.Pool.QueryRow(db.Ctx, "SELECT html_body FROM newsletter_deliveries WHERE campaign_id = $1 AND consent_id = $2", campaign, secondConsent).Scan(&savedBody); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(savedBody, unsubscribe) || !strings.Contains(savedBody, placeholder) {
		t.Fatal("snapshot persisted the unsubscribe token")
	}
	consents := NewNewsletterConsentService(store.NewNewsletterConsents(db.Queries()))
	if ok, err := consents.Unsubscribe(db.Ctx, unsubscribe); err != nil || !ok {
		t.Fatalf("sent unsubscribe token = %v, %v", ok, err)
	}
	var status, firstStatus, secondStatus string
	if err := db.Pool.QueryRow(db.Ctx, "SELECT status FROM newsletter_campaigns WHERE id = $1", campaign).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, "SELECT status FROM newsletter_deliveries WHERE campaign_id = $1 AND consent_id = $2", campaign, firstConsent).Scan(&firstStatus); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, "SELECT status FROM newsletter_deliveries WHERE campaign_id = $1 AND consent_id = $2", campaign, secondConsent).Scan(&secondStatus); err != nil {
		t.Fatal(err)
	}
	if status != "completed" || firstStatus != "skipped" || secondStatus != "sent" {
		t.Fatalf("campaign=%q deliveries=%q,%q", status, firstStatus, secondStatus)
	}
}

func TestNewsletterWorkerMarksUncertainMailAsUnknown(t *testing.T) {
	queue := &testNewsletterQueue{delivery: &store.NewsletterDelivery{
		ID: 1, Recipient: "recipient@example.test", Sender: "sender@example.test",
		HTMLBody: `<a href="https://example.test/_tonkago/newsletter/unsubscribe?token=` + strings.Repeat("x", 43) + `">Unsubscribe</a>`, UnsubscribePlaceholder: strings.Repeat("x", 43),
	}, eligible: true}
	logFailure := errors.New("log failure")
	mails := NewMailService(Config{SMTPHost: "fake"}, &recordingSender{}, failingEmailLog{err: logFailure}, nil, nil)
	processed, err := NewNewsletterWorker(queue, mails).ProcessOne(t.Context(), 60)
	var unknown *mail.DeliveryUnknown
	if !processed || !errors.As(err, &unknown) || queue.status != "unknown" {
		t.Fatalf("unknown log failure: processed=%v error=%v status=%q", processed, err, queue.status)
	}
}
