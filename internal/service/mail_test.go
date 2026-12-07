package service

import (
	"context"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/store"
)

type failingMailSender struct{ err error }

func (s failingMailSender) Send(context.Context, mail.Config, mail.Message) error { return s.err }

type failingEmailLog struct{ err error }

func (s failingEmailLog) Insert(context.Context, store.EmailLogEntry) (store.EmailLogEntry, error) {
	return store.EmailLogEntry{}, s.err
}
func (s failingEmailLog) List(context.Context) ([]store.EmailLogEntry, error) { return nil, s.err }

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
	service := NewMailService(Config{SMTPHost: "fake"}, failingMailSender{deliveryErr}, failingEmailLog{logErr}, nil, mailTestDocument{})
	_, err := service.SendDocument(context.Background(), core.UserAccess{IsAdmin: true}, 1, 1, "")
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
