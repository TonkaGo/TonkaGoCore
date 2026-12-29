package service

import (
	"context"
	"errors"
	"html/template"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestMailLogMasksSecrets(t *testing.T) {
	const token = "q3J8xkLm2Pz7Wv9Rt4Yb6Nc1Hd5Fg0Sa"
	message := mail.Message{
		ListUnsubscribe: "https://example.test/b/newsletter/unsubscribe?token=" + token + "U",
		HTMLBody: `<a href="https://example.test/confirm?a=1&amp;token=` + token + `">Bestätigen</a>` +
			`<p>Passwort: geheim-123</p><a href="https://example.test/angebote">Angebote</a>` + token + "U",
	}
	params, html, _ := mailLogContent(message, mailLogDetails{params: map[string]any{
		"ConfirmationURL": "https://example.test/confirm?token=" + token,
		"password":        "geheim-123",
		"postcode":        "8000",
		"name":            "Anna\x00",
		"summary":         template.HTML("<b>ok</b>"),
		"nested":          map[string]any{"api_key": "abc", "list": []any{"x", 3}},
		"func":            func() {},
	}})
	stored := string(params) + html
	for _, secret := range []string{token, "geheim-123", "abc", `\u0000`} {
		if strings.Contains(stored, secret) {
			t.Errorf("log contains %q: %s", secret, stored)
		}
	}
	for _, want := range []string{"8000", "Anna", "https://example.test/angebote", "ok", mailLogMask} {
		if !strings.Contains(stored, want) {
			t.Errorf("log misses %q: %s", want, stored)
		}
	}
	if params, html, _ := mailLogContent(message, mailLogDetails{hideContent: true}); string(params) != "{}" || html != "" {
		t.Errorf("hidden content was stored: %s %s", params, html)
	}
}

func TestSendPlainKeepsCodeOutOfLog(t *testing.T) {
	logs := &recordingMailLog{}
	service := NewMailService(Config{SMTPHost: "fake", SMTPFrom: "a@example.test"}, &recordingSender{}, logs, nil, nil)
	if err := service.SendPlain(context.Background(), "b@example.test", "Code", "Ihr Code 123456"); err != nil {
		t.Fatal(err)
	}
	if len(logs.entries) != 1 || logs.entries[0].HTML != "" || string(logs.entries[0].Params) != "{}" {
		t.Fatalf("log = %+v", logs.entries)
	}
}

// The addresses of the document are the default; the caller replaces them.
func TestDocumentAddressesAreDefaults(t *testing.T) {
	document := core.Document{
		ID: 1, SiteID: 2, Type: core.DocumentTypeEmail, Published: true, EmailSubject: "Test",
		EmailTo: "team@example.test", EmailCc: "cc@example.test", EmailBcc: "bcc@example.test",
	}
	sender, logs := &recordingSender{}, &recordingMailLog{}
	render := func(context.Context, *core.Document, []core.DocumentEditable, string, map[string]any) (string, error) {
		return "<p>Hallo</p>", nil
	}
	service := NewMailService(Config{SMTPHost: "fake", SMTPFrom: "global@example.test"}, sender, logs, render, systemMailDocuments{document})
	service.SetSiteSender(func(_ context.Context, siteID int64) (string, error) {
		if siteID == 2 {
			return "site@example.test", nil
		}
		return "", nil
	})
	page, ctx := NewPageEmailSender(service), context.Background()
	if _, err := page.Send(ctx, site.EmailMessage{DocumentID: 1, Data: map[string]any{"name": "Anna"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := page.Send(ctx, site.EmailMessage{DocumentID: 1, Recipients: []string{"visitor@example.test"}, Cc: []string{"c2@example.test"}, Bcc: []string{"b2@example.test"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SendDocument(ctx, core.UserAccess{IsAdmin: true}, 1, 1, "test@example.test", nil); err != nil {
		t.Fatal(err)
	}
	service.SetDebugRedirect(func(context.Context) ([]string, string, error) { return []string{"debug@example.test"}, "env", nil })
	if _, err := page.Send(ctx, site.EmailMessage{DocumentID: 1}); err != nil {
		t.Fatal(err)
	}
	want := [][3]string{
		{"team@example.test", "cc@example.test", "bcc@example.test"},
		{"visitor@example.test", "c2@example.test", "b2@example.test"},
		{"test@example.test", "", ""},
		{"debug@example.test", "", ""},
	}
	for index, message := range sender.messages {
		got := [3]string{strings.Join(message.To, ","), strings.Join(message.Cc, ","), strings.Join(message.Bcc, ",")}
		if got != want[index] || message.From != "site@example.test" {
			t.Errorf("mail %d = %v from %s, want %v", index, got, message.From, want[index])
		}
	}
	if len(sender.messages) != len(want) || logs.entries[0].HTML != "<p>Hallo</p>" ||
		string(logs.entries[0].Params) != `{"name":"Anna"}` || logs.entries[0].Sender != "site@example.test" {
		t.Errorf("messages = %d, log = %+v", len(sender.messages), logs.entries[0])
	}
}

func TestMailLogNeedsSettingsRight(t *testing.T) {
	service := NewMailService(Config{}, nil, &recordingMailLog{}, nil, nil)
	if _, _, err := service.ListLog(context.Background(), core.UserAccess{}, store.EmailLogFilter{}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("ListLog = %v", err)
	}
	if _, err := service.LogEntry(context.Background(), core.UserAccess{}, 1); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("LogEntry = %v", err)
	}
}

func TestNormalizeSiteDomainsAllowsPorts(t *testing.T) {
	got, err := normalizeSiteDomains([]string{" LOCALHOST:8080", "www.example.ch", "127.0.0.1:90"})
	if err != nil || strings.Join(got, " ") != "localhost:8080 www.example.ch 127.0.0.1:90" {
		t.Fatalf("domains = %v, %v", got, err)
	}
	for _, bad := range []string{"localhost:", "localhost:0", "localhost:99999", "localhost:80a", "http://a.ch", "a.ch/x", ":80", ""} {
		if _, err := normalizeSiteDomains([]string{bad}); err == nil {
			t.Errorf("domain %q accepted", bad)
		}
	}
	if _, err := normalizeSiteDomains([]string{"a.ch:80", "a.ch"}); err == nil {
		t.Error("the same host with two ports was accepted")
	}
}

func TestMailLogCredentialsAndTransport(t *testing.T) {
	params, html, _ := mailLogContent(mail.Message{HTMLBody: "https://admin:PRIVATE@host/?token=ABCDEFZ&amp;api-key=A%2FB"}, mailLogDetails{params: map[string]any{
		"authorization": "ABCDEF", "Cookie": "PRIVATE", "session_id": "PRIVATE", "private_key": "PRIVATE",
	}})
	for _, value := range []string{"PRIVATE", "ABCDEF", "A%2FB", mailLogMask + "Z"} {
		if strings.Contains(string(params)+html, value) {
			t.Fatalf("credential fragment in %s %s", params, html)
		}
	}
	logs := &recordingMailLog{}
	cause := errors.New("PRIVATE smtp detail")
	svc := NewMailService(Config{}, &recordingSender{err: cause}, logs, nil, nil)
	entry, err := svc.deliver(t.Context(), nil, nil, mail.Message{}, true, mailLogDetails{}, "")
	if !errors.Is(err, cause) || entry.Status != "error" || entry.Error != "Delivery failed." {
		t.Fatalf("unexpected delivery outcome %v %v", entry, err)
	}
}

func TestMailLogRejectsSiteOnlySettingsGrant(t *testing.T) {
	access := core.UserAccess{GlobalPermissions: map[string]bool{PermissionSettingsManage: true}, Sites: &core.SitePolicy{
		Roles: map[int64]map[int64]bool{7: {1: true}}, Permissions: map[string][]int64{PermissionSettingsManage: {7}},
	}}
	svc := NewMailService(Config{}, nil, &recordingMailLog{}, nil, nil)
	if _, _, err := svc.ListLog(t.Context(), access, store.EmailLogFilter{}); !errors.Is(err, core.ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := svc.LogEntry(t.Context(), access, 1); !errors.Is(err, core.ErrForbidden) {
		t.Fatal(err)
	}
}
