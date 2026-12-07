package store_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

type newsletterFixture struct {
	db       *dbtest.DB
	queue    *store.NewsletterQueue
	document int64
	object   int64
	consents []int64
}

func newNewsletterFixture(t *testing.T) newsletterFixture {
	t.Helper()
	db := dbtest.New(t)
	var document, object, class int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type, published)
		VALUES (1, 'newsletter-email', '/newsletter-email', 'email', true) RETURNING id`).Scan(&document); err != nil {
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
	consents := make([]int64, 2)
	for i, email := range []string{"first@example.test", "second@example.test"} {
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO newsletter_consents (site_id, email, status, consent_text, confirmed_at)
			VALUES (1, $1, 'confirmed', 'Updates', now()) RETURNING id`, email).Scan(&consents[i]); err != nil {
			t.Fatal(err)
		}
	}
	return newsletterFixture{db: db, queue: store.NewNewsletterQueue(db.Pool, db.Queries()), document: document, object: object, consents: consents}
}

func (f newsletterFixture) snapshot(index int, digest byte) store.NewsletterSnapshot {
	placeholder := strings.Repeat(string(rune('a'+digest)), 43)
	return store.NewsletterSnapshot{ConsentID: f.consents[index], ObjectID: f.object, Recipient: []string{"first@example.test", "second@example.test"}[index], Sender: "sender@example.test",
		Subject: "Snapshot", HTMLBody: `<p>Snapshot</p><a href="https://example.test/_tonkago/newsletter/unsubscribe?token=` + placeholder + `">Unsubscribe</a>`, UnsubscribePlaceholder: placeholder}
}

func (f newsletterFixture) releaseThrottle(t *testing.T) {
	t.Helper()
	if _, err := f.db.Pool.Exec(f.db.Ctx, "UPDATE newsletter_throttle SET next_send_at = now()"); err != nil {
		t.Fatal(err)
	}
}

func TestNewsletterQueueUnknownAndExplicitRetry(t *testing.T) {
	f := newNewsletterFixture(t)
	ctx := f.db.Ctx
	campaign, err := f.queue.Create(ctx, 1, f.document, nil, []store.NewsletterSnapshot{f.snapshot(0, 1), f.snapshot(1, 2)})
	if err != nil {
		t.Fatal(err)
	}
	first, err := f.queue.Claim(ctx, 60, 120)
	if err != nil || first == nil || !strings.HasPrefix(first.HTMLBody, "<p>Snapshot</p>") {
		t.Fatalf("first claim = %+v, %v", first, err)
	}
	var delay float64
	if err := f.db.Pool.QueryRow(ctx, "SELECT extract(epoch FROM next_send_at - now()) FROM newsletter_throttle").Scan(&delay); err != nil || delay < 58 || delay > 60 {
		t.Fatalf("global rate delay = %f, %v", delay, err)
	}
	if next, err := f.queue.Claim(ctx, 60, 120); err != nil || next != nil {
		t.Fatalf("concurrent campaign delivery = %+v, %v", next, err)
	}
	if err := f.queue.Finish(ctx, first.ID, first.Token, "unknown", nil, "confirmation lost"); err != nil {
		t.Fatal(err)
	}
	f.releaseThrottle(t)
	if next, err := f.queue.Claim(ctx, 60, 120); err != nil || next != nil {
		t.Fatalf("paused campaign claimed = %+v, %v", next, err)
	}
	if ok, err := f.queue.Resume(ctx, campaign); err != nil || !ok {
		t.Fatalf("resume = %v, %v", ok, err)
	}
	second, err := f.queue.Claim(ctx, 60, 120)
	if err != nil || second == nil || second.ID == first.ID {
		t.Fatalf("resume must skip unknown: %+v, %v", second, err)
	}
	if err := f.queue.Finish(ctx, second.ID, second.Token, "sent", nil, ""); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := f.db.Pool.QueryRow(ctx, "SELECT status FROM newsletter_campaigns WHERE id = $1", campaign).Scan(&status); err != nil || status != "completed" {
		t.Fatalf("campaign status = %q, %v", status, err)
	}
	if ok, err := f.queue.Retry(ctx, first.ID); err != nil || !ok {
		t.Fatalf("explicit retry = %v, %v", ok, err)
	}
	if ok, err := f.queue.Resume(ctx, campaign); err != nil || !ok {
		t.Fatalf("resume retry = %v, %v", ok, err)
	}
	f.releaseThrottle(t)
	retry, err := f.queue.Claim(ctx, 60, 120)
	if err != nil || retry == nil || retry.ID != first.ID {
		t.Fatalf("retry claim = %+v, %v", retry, err)
	}
	if err := f.queue.Finish(ctx, retry.ID, retry.Token, "sent", nil, ""); err != nil {
		t.Fatal(err)
	}
	var attemptCount int
	if err := f.db.Pool.QueryRow(ctx, "SELECT count(*) FROM newsletter_delivery_attempts WHERE delivery_id = $1", first.ID).Scan(&attemptCount); err != nil || attemptCount != 2 {
		t.Fatalf("attempt history = %d, %v", attemptCount, err)
	}
}

func TestNewsletterQueueExpiredAttemptIsNotResent(t *testing.T) {
	f := newNewsletterFixture(t)
	ctx := f.db.Ctx
	campaign, err := f.queue.Create(ctx, 1, f.document, nil, []store.NewsletterSnapshot{f.snapshot(0, 3)})
	if err != nil {
		t.Fatal(err)
	}
	delivery, err := f.queue.Claim(ctx, 60, 120)
	if err != nil || delivery == nil {
		t.Fatalf("claim = %+v, %v", delivery, err)
	}
	if _, err := f.db.Pool.Exec(ctx, "UPDATE newsletter_deliveries SET lease_expires_at = now() - interval '1 second' WHERE id = $1", delivery.ID); err != nil {
		t.Fatal(err)
	}
	if count, err := f.queue.Expire(ctx); err != nil || count != 1 {
		t.Fatalf("expire = %d, %v", count, err)
	}
	if err := f.queue.Finish(ctx, delivery.ID, delivery.Token, "sent", nil, ""); err == nil {
		t.Fatal("late sender overwrote unknown delivery")
	}
	var status, campaignStatus string
	if err := f.db.Pool.QueryRow(ctx, "SELECT status FROM newsletter_deliveries WHERE id = $1", delivery.ID).Scan(&status); err != nil || status != "unknown" {
		t.Fatalf("delivery = %q, %v", status, err)
	}
	if err := f.db.Pool.QueryRow(ctx, "SELECT status FROM newsletter_campaigns WHERE id = $1", campaign).Scan(&campaignStatus); err != nil || campaignStatus != "paused" {
		t.Fatalf("campaign = %q, %v", campaignStatus, err)
	}
	if ok, err := f.queue.Resume(ctx, campaign); err != nil || !ok {
		t.Fatalf("resume = %v, %v", ok, err)
	}
	f.releaseThrottle(t)
	if next, err := f.queue.Claim(ctx, 60, 120); err != nil || next != nil {
		t.Fatalf("unknown delivery was retried: %+v, %v", next, err)
	}
}

func TestNewsletterQueueThrottleIsGlobalAndAtomic(t *testing.T) {
	f := newNewsletterFixture(t)
	ctx := f.db.Ctx
	for i := range 2 {
		if _, err := f.queue.Create(ctx, 1, f.document, nil, []store.NewsletterSnapshot{f.snapshot(i, byte(i+4))}); err != nil {
			t.Fatal(err)
		}
	}
	results := make(chan *store.NewsletterDelivery, 8)
	errorsFound := make(chan error, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			delivery, err := f.queue.Claim(ctx, 60, 120)
			results <- delivery
			errorsFound <- err
		}()
	}
	wg.Wait()
	close(results)
	close(errorsFound)
	for err := range errorsFound {
		if err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	for delivery := range results {
		if delivery != nil {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("global send slots = %d", count)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.queue.Claim(cancelled, 60, 120); err == nil {
		t.Fatal("database failure was hidden")
	}
}
