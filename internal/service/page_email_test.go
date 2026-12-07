package service

import (
	"context"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/site"
)

type systemMailDocuments struct{ document core.Document }

func (d systemMailDocuments) Get(context.Context, core.UserAccess, int64) (*core.Document, error) {
	return &d.document, nil
}
func (systemMailDocuments) EmailBody(context.Context, *core.Document) ([]core.DocumentEditable, error) {
	return nil, nil
}

type recordingSender struct {
	messages []mail.Message
	err      error
}

func (s *recordingSender) Send(_ context.Context, _ mail.Config, message mail.Message) error {
	s.messages = append(s.messages, message)
	return s.err
}

type recordingMailLog struct {
	entries []store.EmailLogEntry
	err     error
}

func (l *recordingMailLog) Insert(_ context.Context, entry store.EmailLogEntry) (store.EmailLogEntry, error) {
	l.entries = append(l.entries, entry)
	entry.ID = 1
	return entry, l.err
}
func (l *recordingMailLog) List(context.Context) ([]store.EmailLogEntry, error) {
	return l.entries, l.err
}

func TestFormEmailUsesPublishedDocumentAndSystemIdentity(t *testing.T) {
	sender := &recordingSender{}
	logs := &recordingMailLog{}
	documents := systemMailDocuments{core.Document{ID: 1, Type: core.DocumentTypeEmail, Published: true, EmailFrom: "sender@example.test", EmailSubject: "Test"}}
	var data map[string]any
	render := func(_ context.Context, _ *core.Document, _ []core.DocumentEditable, _ string, values map[string]any) (string, error) {
		data = values
		return "<p>Example</p>", nil
	}
	mails := NewMailService(Config{SMTPHost: "fake", MailDebugTo: "sink@example.test"}, sender, logs, render, documents)
	page := NewPageEmailSender(mails)
	receipt, err := page.Send(context.Background(), site.EmailMessage{
		DocumentID: 1, Recipients: []string{"recipient@example.test"}, Data: map[string]any{"name": "Example"},
	})
	if err != nil || receipt.LogID != 1 || len(sender.messages) != 1 || sender.messages[0].To[0] != "sink@example.test" ||
		len(logs.entries) != 1 || logs.entries[0].SentBy != nil || logs.entries[0].ActorKind == nil ||
		*logs.entries[0].ActorKind != "system" || data["name"] != "Example" {
		t.Fatalf("receipt = %+v, messages = %+v, log = %+v, error %v", receipt, sender.messages, logs.entries, err)
	}
	for _, invalid := range []string{"invalid", "test@example.test\r\nBcc: other@example.test", "Name <test@example.test>"} {
		if _, err := page.Send(context.Background(), site.EmailMessage{DocumentID: 1, Recipients: []string{invalid}}); err == nil {
			t.Fatalf("invalid recipient accepted: %q", invalid)
		}
	}
	if len(sender.messages) != 1 {
		t.Fatal("sent invalid mail")
	}
	documents.document.Published = false
	page = NewPageEmailSender(NewMailService(Config{SMTPHost: "fake"}, sender, logs, render, documents))
	if _, err := page.Send(context.Background(), site.EmailMessage{DocumentID: 1, Recipients: []string{"recipient@example.test"}}); err == nil || len(sender.messages) != 1 {
		t.Fatalf("unpublished mail sent: %v", err)
	}
}

func TestFormEmailReportsAmbiguousDelivery(t *testing.T) {
	documents := systemMailDocuments{core.Document{ID: 1, Type: core.DocumentTypeEmail, Published: true, EmailFrom: "sender@example.test"}}
	for _, tt := range []struct {
		sendErr error
		logErr  error
	}{
		{sendErr: &mail.DeliveryUnknown{Err: errors.New("connection lost")}},
		{logErr: errors.New("database unavailable")},
	} {
		sender, logs := &recordingSender{err: tt.sendErr}, &recordingMailLog{err: tt.logErr}
		page := NewPageEmailSender(NewMailService(Config{SMTPHost: "fake"}, sender, logs, nil, documents))
		_, err := page.Send(context.Background(), site.EmailMessage{DocumentID: 1, Recipients: []string{"recipient@example.test"}})
		var unknown *site.DeliveryUnknown
		if !errors.As(err, &unknown) || len(sender.messages) != 1 {
			t.Fatalf("unknown result = %v, sends %d", err, len(sender.messages))
		}
	}
}
