package admin_test

// Email sending: SMTP round-trip against a local TCP fake, debug
// redirect and the log (DB-backed API tests).

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// newTestMailService points the mail service at the given host:port
// and reads documents from the same test database.
func newTestMailService(t *testing.T, state *service.AppState, hostPort, from, debugTo string) *service.MailService {
	t.Helper()
	queries := sqlc.New(state.Pool)
	documents := service.NewDocumentService(store.NewDocuments(state.Pool, queries), store.NewVersions(queries))
	config := service.Config{SMTPHost: hostPort, SMTPFrom: from, MailDebugTo: debugTo}
	return service.NewMailService(config, mail.NewSender(), newTestEmailLogs(t), nil, documents)
}

type testEmailSender struct {
	messages []mail.Message
	err      error
}

func (s *testEmailSender) Send(_ context.Context, _ mail.Config, message mail.Message) error {
	s.messages = append(s.messages, message)
	return s.err
}

type testEmailDocument struct {
	doc       core.Document
	editables []core.DocumentEditable
}

func (d testEmailDocument) Get(context.Context, core.UserAccess, int64) (*core.Document, error) {
	return &d.doc, nil
}

func (d testEmailDocument) EmailBody(context.Context, *core.Document) ([]core.DocumentEditable, error) {
	return d.editables, nil
}

func TestEmailTemplateRenderFailureDoesNotSend(t *testing.T) {
	sender := &testEmailSender{}
	documents := testEmailDocument{
		doc: core.Document{ID: 1, Type: core.DocumentTypeEmail, Template: "site/emails/newsletter.html",
			EmailTo: "reader@example.test", EmailFrom: "sender@example.test"},
		editables: []core.DocumentEditable{{Name: "content", Type: "wysiwyg", Data: json.RawMessage(`{"text":"Hallo"}`)}},
	}
	renderErr := errors.New("template failed")
	mails := service.NewMailService(service.Config{SMTPHost: "fake"}, sender, newTestEmailLogs(t),
		func(context.Context, *core.Document, []core.DocumentEditable, string, map[string]any) (string, error) {
			return "", renderErr
		}, documents)
	_, err := mails.SendDocument(context.Background(), core.UserAccess{IsAdmin: true}, 1, 1, "", nil)
	if !errors.Is(err, renderErr) || len(sender.messages) != 0 {
		t.Fatalf("send on render error = %v, messages = %d", err, len(sender.messages))
	}
	mails = service.NewMailService(service.Config{SMTPHost: "fake"}, sender, newTestEmailLogs(t),
		func(context.Context, *core.Document, []core.DocumentEditable, string, map[string]any) (string, error) {
			return `<a href="/_tonkago/document/7">Link</a>`, nil
		}, documents)
	_, err = mails.SendDocument(context.Background(), core.UserAccess{IsAdmin: true}, 1, 1, "", nil)
	if !errors.Is(err, core.ErrInvalid) || len(sender.messages) != 0 {
		t.Fatalf("send on relative link = %v, messages = %d", err, len(sender.messages))
	}
}

func TestEmailTemplateSendsRenderedPublishedContent(t *testing.T) {
	sender := &testEmailSender{}
	documents := testEmailDocument{
		doc: core.Document{ID: 1, Type: core.DocumentTypeEmail, Template: "site/emails/newsletter.html",
			EmailTo: "reader@example.test", EmailFrom: "sender@example.test", EmailSubject: "Neu"},
		editables: []core.DocumentEditable{{Name: "headline", Type: "input", Data: json.RawMessage(`{"text":"Hallo"}`)}},
	}
	types, err := editables.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/emails/newsletter.html": {Data: []byte(`<html><body>{{ .Doc.Editable.Input "headline" }}</body></html>`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	mails := service.NewMailService(service.Config{SMTPHost: "fake"}, sender, newTestEmailLogs(t),
		func(ctx context.Context, document *core.Document, rows []core.DocumentEditable, _ string, _ map[string]any) (string, error) {
			return templates.Render(document.Template, map[string]any{
				"Doc": render.NewDocumentView(ctx, rows, nil, types, func(id, _ string) string { return "/asset/" + id }, false, nil),
			})
		}, documents)
	result, err := mails.SendDocument(context.Background(), core.UserAccess{IsAdmin: true}, 1, 1, "", nil)
	if err != nil || result.Status != "sent" || len(sender.messages) != 1 || !strings.Contains(sender.messages[0].HTMLBody, "Hallo") {
		t.Fatalf("send result = %v, error = %v, messages = %v", result.Status, err, sender.messages)
	}
}

func TestEmailTemplateEscapesFormData(t *testing.T) {
	sender := &testEmailSender{}
	documents := testEmailDocument{
		doc: core.Document{ID: 1, Type: core.DocumentTypeEmail, Published: true, Template: "site/emails/contact.html",
			EmailFrom: "sender@example.test", EmailSubject: "Kontakt"},
	}
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/emails/contact.html": {Data: []byte(`<html><body>{{ .Data.Message }}</body></html>`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	mails := service.NewMailService(service.Config{SMTPHost: "fake"}, sender, newTestEmailLogs(t),
		func(_ context.Context, document *core.Document, _ []core.DocumentEditable, _ string, data map[string]any) (string, error) {
			return templates.Render(document.Template, map[string]any{"Data": data})
		}, documents)
	_, err = mails.SendSystemDocument(context.Background(), 1, []string{"recipient@example.test"}, []string{"blind@example.test"}, map[string]any{"Message": "<script>alert(1)</script>"})
	if err != nil || len(sender.messages) != 1 || strings.Contains(sender.messages[0].HTMLBody, "<script>") ||
		!strings.Contains(sender.messages[0].HTMLBody, "&lt;script&gt;") {
		t.Fatalf("escaped message = %+v, error %v", sender.messages, err)
	}
	if len(sender.messages[0].Bcc) != 1 || sender.messages[0].Bcc[0] != "blind@example.test" {
		t.Fatalf("bcc = %+v", sender.messages[0].Bcc)
	}
}

func TestEmailUnknownDeliveryIsLoggedAndWarned(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.test", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	sender := &testEmailSender{err: &mail.DeliveryUnknown{Err: errors.New("connection lost")}}
	documents := testEmailDocument{
		doc: core.Document{ID: 1, Type: core.DocumentTypeEmail,
			EmailTo: "reader@example.test", EmailFrom: "sender@example.test"},
	}
	logs := &testEmailLogStore{}
	state.Mails = service.NewMailService(service.Config{SMTPHost: "fake"}, sender, logs, nil, documents)

	path := "/admin/api/v1/documents/1/email/send"
	code, _ := apiRequest(t, handler, "", http.MethodPost, path, "", map[string]any{})
	if code != http.StatusForbidden {
		t.Fatalf("anonymous send = %d", code)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, path, "", map[string]any{})
	if code != http.StatusForbidden {
		t.Fatalf("send without CSRF = %d", code)
	}
	code, response := apiRequest(t, handler, cookies, http.MethodPost, path, token, map[string]any{})
	if code != http.StatusBadGateway {
		t.Fatalf("send = %d, %v", code, response)
	}
	payload := apiMap(t, apiMap(t, response)["error"])
	if payload["code"] != "delivery_unknown" || !strings.Contains(payload["message"].(string), "can create a duplicate") {
		t.Fatalf("warning = %v", response)
	}
	entries, _, err := logs.List(db.Ctx, store.EmailLogFilter{})
	if err != nil || len(entries) != 1 || entries[0].Status != "unknown" || len(sender.messages) != 1 {
		t.Fatalf("entries = %v, messages = %d, error = %v", entries, len(sender.messages), err)
	}
}

func TestEmailTemplateDraftPreviewAndPublish(t *testing.T) {
	_, auth, db, state := testState(t)
	registry, err := editables.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	state.Editables = registry
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/emails/newsletter.html": {Data: []byte(`<html><body>{{ .Doc.Editable.Input "headline" }}{{ .Doc.Editable.Wysiwyg "content" }}</body></html>`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	handler := admin.Router(state, render.NewThemeResolverFromEngine(templates))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	if code, _ := apiRequest(t, handler, "", http.MethodGet, "/admin/api/v1/email-templates", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous templates = %d", code)
	}
	code, list := apiRequest(t, handler, cookie, http.MethodGet, "/admin/api/v1/email-templates", "", nil)
	if code != http.StatusOK || len(list.([]any)) != 1 {
		t.Fatalf("templates = %d %v", code, list)
	}
	code, created := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": 1, "key": "email-template-test", "type": "email"})
	if code != http.StatusCreated {
		t.Fatalf("create email = %d %v", code, created)
	}
	id := int(apiMap(t, created)["id"].(float64))
	path := "/admin/api/v1/documents/" + itoa(id)
	code, result := apiRequest(t, handler, cookie, http.MethodPut, path+"/settings", token,
		map[string]any{"template": "site/emails/newsletter.html"})
	if code != http.StatusOK {
		t.Fatalf("settings = %d %v", code, result)
	}
	payload := map[string]any{"editables": []any{
		map[string]any{"name": "headline", "type": "input", "data": `{"text":"Hallo"}`},
		map[string]any{"name": "content", "type": "wysiwyg", "data": `{"text":"<p>Text</p><script>bad()</script>"}`},
	}}
	code, result = apiRequest(t, handler, cookie, http.MethodPost, path+"/save", "", payload)
	if code != http.StatusForbidden {
		t.Fatalf("save without CSRF = %d %v", code, result)
	}
	code, result = apiRequest(t, handler, cookie, http.MethodPost, path+"/save", token, payload)
	if code != http.StatusOK {
		t.Fatalf("save draft = %d %v", code, result)
	}
	preview := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path+"/preview", nil)
	req.Header.Set("Cookie", cookie)
	handler.ServeHTTP(preview, req)
	if preview.Code != http.StatusOK || !strings.Contains(preview.Body.String(), "Hallo") || strings.Contains(preview.Body.String(), "bad()") {
		t.Fatalf("preview = %d %s", preview.Code, preview.Body.String())
	}
	code, loaded := apiRequest(t, handler, cookie, http.MethodGet, path, "", nil)
	if code != http.StatusOK || !strings.Contains(mustJSON(t, loaded), "Hallo") {
		t.Fatalf("draft reload = %d %v", code, loaded)
	}
	publishedPayload := map[string]any{"editables": []any{
		map[string]any{"name": "headline", "type": "input", "data": `{"text":"Veröffentlicht"}`},
		map[string]any{"name": "content", "type": "wysiwyg", "data": `{"text":"<p>Text</p><script>bad()</script>"}`},
	}}
	code, result = apiRequest(t, handler, cookie, http.MethodPost, path+"/publish", token, publishedPayload)
	if code != http.StatusOK {
		t.Fatalf("publish = %d %v", code, result)
	}
	code, loaded = apiRequest(t, handler, cookie, http.MethodGet, path, "", nil)
	if code != http.StatusOK || !strings.Contains(mustJSON(t, loaded), "Veröffentlicht") {
		t.Fatalf("published reload = %d %v", code, loaded)
	}
	doc, err := state.Documents.Get(db.Ctx, core.UserAccess{IsAdmin: true}, int64(id))
	if err != nil {
		t.Fatal(err)
	}
	live, err := state.Documents.EmailBody(db.Ctx, doc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(mustJSON(t, live), "bad()") || !strings.Contains(mustJSON(t, live), "Text") {
		t.Fatalf("live email editables = %s", mustJSON(t, live))
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// testEmailLogStore remembers the log in memory (the test asserts the
// API responses; the store-level persistence lives in store tests).
type testEmailLogStore struct {
	mu      sync.Mutex
	entries []store.EmailLogEntry
}

func (s *testEmailLogStore) Insert(ctx context.Context, entry store.EmailLogEntry) (store.EmailLogEntry, error) {
	entry.ID = int64(len(s.entries) + 1)
	s.mu.Lock()
	s.entries = append(s.entries, entry)
	s.mu.Unlock()
	return entry, nil
}

func (s *testEmailLogStore) List(context.Context, store.EmailLogFilter) ([]store.EmailLogEntry, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]store.EmailLogEntry{}, s.entries...), int64(len(s.entries)), nil
}

func (s *testEmailLogStore) Get(_ context.Context, id int64) (*store.EmailLogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id < 1 || int(id) > len(s.entries) {
		return nil, nil
	}
	return &s.entries[id-1], nil
}

func (s *testEmailLogStore) DeleteOld(context.Context, int64, time.Time) (int64, error) {
	return 0, nil
}

func newTestEmailLogs(t *testing.T) service.EmailLogStore {
	t.Helper()
	return &testEmailLogStore{}
}

func TestAPIEmailSend(t *testing.T) {
	// Local fake SMTP server (no TLS/auth): records the dialogue.
	var mu sync.Mutex
	var received []string
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = listener.Close() }()
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				_, _ = conn.Write([]byte("220 fake ready\r\n"))
				reader := bufio.NewReader(conn)
				inData := false
				for {
					line, readErr := reader.ReadString('\n')
					if readErr != nil {
						return
					}
					trimmed := strings.TrimSpace(line)
					mu.Lock()
					received = append(received, trimmed)
					mu.Unlock()
					if inData {
						// The dot terminates the message body; everything
						// before it is message content (recorded, silent).
						if trimmed == "." {
							inData = false
							_, _ = conn.Write([]byte("250 queued\r\n"))
						}
						continue
					}
					switch {
					case strings.HasPrefix(strings.ToUpper(trimmed), "QUIT"):
						_, _ = conn.Write([]byte("221 bye\r\n"))
						return
					case strings.ToUpper(trimmed) == "DATA":
						inData = true
						_, _ = conn.Write([]byte("354 go ahead\r\n"))
					default:
						_, _ = conn.Write([]byte("250 ok\r\n"))
					}
				}
			}()
		}
	}()

	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Point the mail service at the fake (publish right required).
	_ = handler
	state.Mails = newTestMailService(t, state, listener.Addr().String(), "newsletter@example.com", "")

	// An email document with body and envelope.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1,
		"site_id": 1, "key": "newsletter", "type": "email",
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	documentID := int(apiMap(t, created)["id"].(float64))
	idPath := "/admin/api/v1/documents/" + itoa(documentID)
	code, _ = apiRequest(t, handler, cookies, http.MethodPut, idPath+"/settings", token, map[string]any{
		"email_subject": "Mai-News", "email_from": "sender@example.com",
		"email_to": "reader@example.com, second@example.com",
	})
	if code != http.StatusOK {
		t.Fatalf("settings = %d", code)
	}
	code, published := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/publish", token, map[string]any{
		"editables": []map[string]any{
			{"name": "body", "type": "wysiwyg", "data": map[string]any{"text": "<p>Neuigkeiten</p>"}},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("publish = %d, %v", code, published)
	}

	// Someone else changed the recipients after the confirmation: no mail.
	code, refused := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/email/send", token, map[string]any{
		"recipients": map[string]any{"to": "reader@example.com", "cc": "", "bcc": ""},
	})
	if code != http.StatusConflict {
		t.Fatalf("stale recipients = %d, %v", code, refused)
	}

	// Send it.
	code, sent := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/email/send", token, map[string]any{
		"recipients": map[string]any{"to": "reader@example.com,second@example.com", "cc": "", "bcc": ""},
	})
	if code != http.StatusOK {
		t.Fatalf("send = %d, %v", code, sent)
	}
	if apiMap(t, sent)["status"] != "sent" {
		t.Fatalf("send result = %v", sent)
	}

	// The fake saw the envelope and the HTML body.
	mu.Lock()
	dialogue := strings.Join(received, "\n")
	mu.Unlock()
	if !strings.Contains(dialogue, "MAIL FROM:<sender@example.com>") {
		t.Fatalf("envelope from missing: %q", dialogue)
	}
	if !strings.Contains(dialogue, "RCPT TO:<reader@example.com>") || !strings.Contains(dialogue, "RCPT TO:<second@example.com>") {
		t.Fatalf("recipients missing: %q", dialogue)
	}
	// The subject travels plain; the HTML body travels base64-encoded
	// (Content-Transfer-Encoding) and the fallback wrapper carries the
	// encoded subject headline.
	if !strings.Contains(dialogue, "Subject: Mai-News") || !strings.Contains(dialogue, "PGh0bWw+") {
		t.Fatalf("body missing: %q", dialogue)
	}

	// The log lists the attempt (settings.manage).
	code, logBody := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/emails", "", nil)
	if code != http.StatusOK {
		t.Fatalf("log = %d", code)
	}
	rows, _ := logBody.([]any)
	if len(rows) != 1 {
		t.Fatalf("log rows = %v", logBody)
	}

	// A test send goes only to the test address (debug redirect).
	code, sent = apiRequest(t, handler, cookies, http.MethodPost, idPath+"/email/send", token, map[string]any{
		"test_to": "preview@example.com",
	})
	if code != http.StatusOK || apiMap(t, sent)["status"] != "sent" {
		t.Fatalf("test send = %d, %v", code, sent)
	}
	mu.Lock()
	dialogue = strings.Join(received, "\n")
	mu.Unlock()
	if !strings.Contains(dialogue, "RCPT TO:<preview@example.com>") {
		t.Fatalf("test recipient missing: %q", dialogue)
	}
}
