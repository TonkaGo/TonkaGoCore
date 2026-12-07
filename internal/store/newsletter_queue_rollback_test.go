package store_test

import (
	"testing"

	"github.com/tonkago/tonkago/internal/store"
)

func TestNewsletterQueueRejectsUnconfirmedConsentAtomically(t *testing.T) {
	f := newNewsletterFixture(t)
	ctx := f.db.Ctx
	if _, err := f.db.Pool.Exec(ctx, "UPDATE newsletter_consents SET status = 'unsubscribed' WHERE id = $1", f.consents[1]); err != nil {
		t.Fatal(err)
	}

	_, err := f.queue.Create(ctx, 1, f.document, nil, []store.NewsletterSnapshot{f.snapshot(0, 10), f.snapshot(1, 11)})
	if err == nil {
		t.Fatal("campaign accepted unconfirmed consent")
	}
	var campaigns, deliveries int
	if err := f.db.Pool.QueryRow(ctx, "SELECT count(*) FROM newsletter_campaigns").Scan(&campaigns); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Pool.QueryRow(ctx, "SELECT count(*) FROM newsletter_deliveries").Scan(&deliveries); err != nil {
		t.Fatal(err)
	}
	if campaigns != 0 || deliveries != 0 {
		t.Fatalf("partial campaign persisted: campaigns=%d deliveries=%d", campaigns, deliveries)
	}
}

func TestNewsletterQueueRejectsChangedRecipient(t *testing.T) {
	f := newNewsletterFixture(t)
	snapshot := f.snapshot(0, 1)
	snapshot.Recipient = "different@example.test"
	if _, err := f.queue.Create(f.db.Ctx, 1, f.document, nil, []store.NewsletterSnapshot{snapshot}); err == nil {
		t.Fatal("campaign accepted a snapshot for a different recipient")
	}
	var count int
	if err := f.db.Pool.QueryRow(f.db.Ctx, "SELECT count(*) FROM newsletter_campaigns").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("campaign persisted after recipient mismatch")
	}
}

func TestNewsletterQueueRejectsMissingUnsubscribeLink(t *testing.T) {
	f := newNewsletterFixture(t)
	snapshot := f.snapshot(0, 1)
	snapshot.HTMLBody = "<p>" + snapshot.UnsubscribePlaceholder + "</p>"
	if _, err := f.queue.Create(f.db.Ctx, 1, f.document, nil, []store.NewsletterSnapshot{snapshot}); err == nil {
		t.Fatal("campaign accepted a placeholder without an unsubscribe link")
	}
}
