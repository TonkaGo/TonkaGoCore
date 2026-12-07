package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/store"
)

type testNewsletterQueue struct {
	delivery  *store.NewsletterDelivery
	eligible  bool
	checkErr  error
	finishErr error
	status    string
}

func (q *testNewsletterQueue) Claim(context.Context, int32, int32) (*store.NewsletterDelivery, error) {
	return q.delivery, nil
}
func (q *testNewsletterQueue) PrepareUnsubscribe(context.Context, int64, []byte, []byte) (bool, error) {
	return q.eligible, q.checkErr
}
func (q *testNewsletterQueue) Finish(_ context.Context, _ int64, _ []byte, status string, _ *int64, _ string) error {
	q.status = status
	return q.finishErr
}
func (*testNewsletterQueue) Expire(context.Context) (int, error) { return 0, nil }

func TestNewsletterWorkerChecksConsentBeforeSending(t *testing.T) {
	placeholder := strings.Repeat("x", 43)
	delivery := &store.NewsletterDelivery{ID: 1, Recipient: "recipient@example.test", Sender: "sender@example.test",
		Subject: "Frozen", HTMLBody: `<p>Snapshot</p><a href="https://example.test/_tonkago/newsletter/unsubscribe?token=` + placeholder + `">Unsubscribe</a>`, UnsubscribePlaceholder: placeholder}
	for _, tt := range []struct {
		name      string
		eligible  bool
		checkErr  error
		senderErr error
		status    string
		wantErr   bool
		wantSends int
	}{
		{name: "revoked", status: "skipped"},
		{name: "database error", checkErr: errors.New("database failed"), status: "failed", wantErr: true},
		{name: "delivered", eligible: true, status: "sent", wantSends: 1},
		{name: "rejected", eligible: true, senderErr: errors.New("SMTP rejected"), status: "failed", wantErr: true, wantSends: 1},
		{name: "unknown", eligible: true, senderErr: &mail.DeliveryUnknown{Err: errors.New("connection lost")}, status: "unknown", wantErr: true, wantSends: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			snapshot := *delivery
			queue := &testNewsletterQueue{delivery: &snapshot, eligible: tt.eligible, checkErr: tt.checkErr}
			sender := &recordingSender{err: tt.senderErr}
			mails := NewMailService(Config{SMTPHost: "fake", MailDebugTo: "sink@example.test"}, sender, &recordingMailLog{}, nil, nil)
			processed, err := NewNewsletterWorker(queue, mails).ProcessOne(context.Background(), 60)
			if !processed || (err != nil) != tt.wantErr || queue.status != tt.status || len(sender.messages) != tt.wantSends {
				t.Fatalf("processed=%v error=%v status=%q sends=%d", processed, err, queue.status, len(sender.messages))
			}
			if tt.wantSends == 1 && (sender.messages[0].To[0] != "sink@example.test" ||
				sender.messages[0].Subject != "Frozen" || !strings.HasPrefix(sender.messages[0].HTMLBody, "<p>Snapshot</p>") ||
				strings.Contains(sender.messages[0].HTMLBody, placeholder)) {
				t.Fatalf("snapshot or debug redirect changed: %+v", sender.messages[0])
			}
		})
	}
}
