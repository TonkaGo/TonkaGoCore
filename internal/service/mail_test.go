package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

type failingMailSender struct{ err error }

func (s failingMailSender) Send(context.Context, mail.Config, mail.Message) error { return s.err }

type failingEmailLog struct {
	noLogReads
	err error
}

func (s failingEmailLog) Insert(context.Context, store.EmailLogEntry) (store.EmailLogEntry, error) {
	return store.EmailLogEntry{}, s.err
}

// noLogReads is the read side of the log that these tests never use.
type noLogReads struct{}

func (noLogReads) List(context.Context, store.EmailLogFilter) ([]store.EmailLogEntry, int64, error) {
	return nil, 0, nil
}
func (noLogReads) Get(context.Context, int64) (*store.EmailLogEntry, error) { return nil, nil }
func (noLogReads) DeleteOld(context.Context, int64, time.Time) (int64, error) {
	return 0, nil
}

type mailTestDocument struct{}

func (mailTestDocument) Get(context.Context, core.UserAccess, int64) (*core.Document, error) {
	return &core.Document{ID: 1, Type: core.DocumentTypeEmail, EmailFrom: "a@example.test", EmailTo: "b@example.test"}, nil
}
func (mailTestDocument) EmailBody(context.Context, *core.Document) ([]core.DocumentEditable, error) {
	return nil, nil
}

func TestUnknownDeliverySurvivesLogFailure(t *testing.T) {
	deliveryErr := &mail.DeliveryUnknown{Err: errors.New("connection lost")}
	logErr := errors.New("log unavailable")
	service := NewMailService(Config{SMTPHost: "fake"}, failingMailSender{deliveryErr}, failingEmailLog{err: logErr}, nil, mailTestDocument{})
	_, err := service.SendDocument(context.Background(), core.UserAccess{IsAdmin: true}, 1, 1, "", nil)
	if !errors.Is(err, deliveryErr) || !errors.Is(err, logErr) {
		t.Fatalf("send error = %v", err)
	}
}

func TestEmailTemplateURLs(t *testing.T) {
	tests := []struct {
		html    string
		invalid bool
	}{
		{html: `<a href="https://example.test/a">Link</a><img src="https://example.test/a.png">`},
		{html: `<a href="mailto:test@example.test">Mail</a><a href="#section">Abschnitt</a>`},
		{html: `<a href="/_tonkago/document/7">Link</a>`, invalid: true},
		{html: `<img src="/asset/9">`, invalid: true},
		{html: `<a href="javascript:alert(1)">Link</a>`, invalid: true},
	}
	for _, tt := range tests {
		err := validateEmailURLs(tt.html)
		if errors.Is(err, core.ErrInvalid) != tt.invalid || err != nil && !tt.invalid {
			t.Errorf("validate %q = %v, invalid %v", tt.html, err, tt.invalid)
		}
	}
}

type capturingMailSender struct{ message *mail.Message }

func (s capturingMailSender) Send(_ context.Context, _ mail.Config, message mail.Message) error {
	*s.message = message
	return nil
}

type memoryEmailLog struct {
	noLogReads
	entry *store.EmailLogEntry
}

func (s memoryEmailLog) Insert(_ context.Context, entry store.EmailLogEntry) (store.EmailLogEntry, error) {
	entry.ID = 7
	*s.entry = entry
	return entry, nil
}

func TestPrepareAndSendRendered(t *testing.T) {
	var sent mail.Message
	var logged store.EmailLogEntry
	render := func(_ context.Context, _ *core.Document, _ []core.DocumentEditable, _ string, data map[string]any) (string, error) {
		return "<p>" + data["name"].(string) + "</p>", nil
	}
	service := NewMailService(Config{SMTPHost: "fake", SMTPFrom: "default@example.test"}, capturingMailSender{&sent}, memoryEmailLog{entry: &logged}, render, mailTestDocument{})
	ctx := context.Background()
	document := &core.Document{ID: 3, Type: core.DocumentTypeEmail, Template: "x", EmailSubject: "Hallo {{ name }}", EmailReplyTo: "reply@example.test"}
	prepared, err := service.Prepare(ctx, document)
	if err != nil || prepared.From != "default@example.test" || len(prepared.ReplyTo) != 1 {
		t.Fatalf("prepared = %+v, %v", prepared, err)
	}
	subject, html, err := prepared.Render(ctx, map[string]any{"name": "Anna"})
	if err != nil || subject != "Hallo Anna" || html != "<p>Anna</p>" {
		t.Fatalf("rendered = %q %q %v", subject, html, err)
	}
	entry, err := service.SendRendered(ctx, RenderedMail{DocumentID: 3, From: prepared.From, To: "anna@example.test", Subject: subject, HTML: html, ListUnsubscribe: "https://example.test/u"})
	if err != nil || entry.ID != 7 || *logged.DocumentID != 3 || *logged.ActorKind != "system" {
		t.Fatalf("entry = %+v, %v", logged, err)
	}
	if len(sent.To) != 1 || sent.To[0] != "anna@example.test" || sent.ListUnsubscribe != "https://example.test/u" {
		t.Fatalf("sent = %+v", sent)
	}
	for _, bad := range []RenderedMail{
		{From: "a@example.test", To: "b@example.test", Subject: "x\r\nBcc: c@example.test"},
		{From: "a@example.test", To: "no address"},
		{From: "", To: "b@example.test"},
	} {
		if _, err := service.SendRendered(ctx, bad); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("SendRendered(%+v) = %v", bad, err)
		}
	}
	document.EmailFrom = "bad\r\naddress"
	if _, err := service.Prepare(ctx, document); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Prepare with a bad sender = %v", err)
	}
}
