package admin_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	netmail "net/mail"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestPageFormMailpit(t *testing.T) {
	smtpAddress, apiAddress := os.Getenv("TEST_MAILPIT_SMTP"), os.Getenv("TEST_MAILPIT_API")
	if smtpAddress == "" || apiAddress == "" {
		t.Skip("isolated Mailpit is not configured")
	}
	host, _, err := net.SplitHostPort(smtpAddress)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		t.Fatal("TEST_MAILPIT_SMTP must use a loopback address")
	}
	apiURL, err := url.Parse(apiAddress)
	if err != nil || apiURL.Scheme != "http" || net.ParseIP(apiURL.Hostname()) == nil || !net.ParseIP(apiURL.Hostname()).IsLoopback() {
		t.Fatal("TEST_MAILPIT_API must use a loopback HTTP address")
	}
	_, auth, db, state := testState(t)
	state.Config.FormRateLimit, state.Config.FormRateWindow = 20, 60
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            {Data: []byte(`{{template "content" .}}`)},
		"site/documents/default.html": {Data: []byte(`{{define "content"}}<input name="_csrf" value="{{.Form.Token}}">{{end}}`)},
		"site/emails/contact.html":    {Data: []byte(`<html><body>{{ .Data.Message }}</body></html>`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	state.Mails = service.NewMailService(service.Config{SMTPHost: smtpAddress, MailDebugTo: "sink@example.test"}, mail.NewSender(),
		store.NewEmailLogs(sqlc.New(state.Pool)),
		func(_ context.Context, doc *core.Document, _ []core.DocumentEditable, _ string, data map[string]any) (string, error) {
			return templates.Render(doc.Template, map[string]any{"Data": data})
		}, state.Documents)
	// Older messages of the mail catcher do not count.
	subject := "Contact test " + rand.Text()
	emailID := 0
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{{
		Template: "site/documents/default.html",
		Controller: func(context.Context, site.DocumentRequest) (map[string]any, error) {
			return nil, nil
		},
		Form: func(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
			if request.Values.Get("message") == "ambiguous" {
				return site.FormResult{}, &site.DeliveryUnknown{Err: errors.New("SMTP confirmation lost")}
			}
			_, err := request.Email.Send(ctx, site.EmailMessage{
				DocumentID: int64(emailID), Recipients: []string{"original@example.test"},
				Data: map[string]any{"Message": request.Values.Get("message")},
			})
			return site.FormResult{Redirect: "/?sent=1"}, err
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	handler := http.NewServeMux()
	handler.Handle("/admin/", admin.Router(state, render.NewThemeResolverFromEngine(templates)))
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.test", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	create := func(key, kind string) int {
		t.Helper()
		code, result := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
			map[string]any{"site_id": 1, "parent_id": 1, "key": key, "type": kind})
		if code != http.StatusCreated {
			t.Fatalf("create %s = %d, %v", kind, code, result)
		}
		return int(apiMap(t, result)["id"].(float64))
	}
	pageID, emailID := create("form-page", "document"), create("contact-email", "email")
	emailPath := "/admin/api/v1/documents/" + itoa(emailID)
	code, result := apiRequest(t, handler, cookie, http.MethodPut, emailPath+"/settings", token,
		map[string]any{"template": "site/emails/contact.html", "email_subject": subject, "email_from": "sender@example.test"})
	if code != http.StatusOK {
		t.Fatalf("email settings = %d, %v", code, result)
	}
	code, result = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(pageID)+"/publish", token, map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("publish page = %d, %v", code, result)
	}
	code, result = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/1", token,
		map[string]any{"root_document_id": pageID, "domains": []string{"form.example.test"}})
	if code != http.StatusOK {
		t.Fatalf("site = %d, %v", code, result)
	}
	type loadedForm struct {
		token  string
		cookie *http.Cookie
	}
	// Each delivery starts with a form that the visitor opened anew.
	open := func() loadedForm {
		t.Helper()
		get := httptest.NewRecorder()
		handler.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "http://form.example.test/", nil))
		matches := regexp.MustCompile(`name="_csrf" value="([^"]+)"`).FindStringSubmatch(get.Body.String())
		if get.Code != http.StatusOK || len(matches) != 2 || len(get.Result().Cookies()) != 1 {
			t.Fatalf("form GET = %d, %q", get.Code, get.Body.String())
		}
		return loadedForm{token: matches[1], cookie: get.Result().Cookies()[0]}
	}
	submit := func(form loadedForm, message, language string) *httptest.ResponseRecorder {
		t.Helper()
		values := url.Values{"_csrf": {form.token}, "message": {message}}
		req := httptest.NewRequest(http.MethodPost, "http://form.example.test/", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept-Language", language)
		req.AddCookie(form.cookie)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	client := &http.Client{Timeout: 5 * time.Second}
	list := func() []struct{ ID, Subject string } {
		t.Helper()
		response, err := client.Get(strings.TrimRight(apiAddress, "/") + "/api/v1/messages")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		var payload struct {
			Messages []struct{ ID, Subject string }
		}
		if response.StatusCode != http.StatusOK {
			t.Fatalf("Mailpit list = %d", response.StatusCode)
		}
		if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		var matches []struct{ ID, Subject string }
		for _, message := range payload.Messages {
			if message.Subject == subject {
				matches = append(matches, message)
			}
		}
		return matches
	}
	form := open()
	if response := submit(form, "<script>test</script>", ""); response.Code != http.StatusInternalServerError || len(list()) != 0 {
		t.Fatalf("unpublished email: status %d", response.Code)
	}
	code, result = apiRequest(t, handler, cookie, http.MethodPost, emailPath+"/publish", token, map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("publish email = %d, %v", code, result)
	}
	// The same form never sends twice, not even after a failure.
	if response := submit(form, "<script>test</script>", ""); response.Code != http.StatusConflict || len(list()) != 0 {
		t.Fatalf("repeated submit = %d", response.Code)
	}
	if response := submit(open(), "<script>test</script>", ""); response.Code != http.StatusSeeOther {
		t.Fatalf("submit = %d", response.Code)
	}
	for _, tc := range []struct{ language, warning string }{{"", "duplicate"}, {"de", "Duplikat"}} {
		if response := submit(open(), "ambiguous", tc.language); response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), tc.warning) {
			t.Fatalf("ambiguous delivery (%q) = %d, %q", tc.language, response.Code, response.Body.String())
		}
	}
	messages := list()
	if len(messages) != 1 {
		t.Fatalf("Mailpit messages = %d", len(messages))
	}
	response, err := client.Get(strings.TrimRight(apiAddress, "/") + "/api/v1/message/" + url.PathEscape(messages[0].ID) + "/raw")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("Mailpit raw = %d", response.StatusCode)
	}
	message, err := netmail.ReadMessage(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, message.Body))
	if err != nil {
		t.Fatal(err)
	}
	if message.Header.Get("To") != "sink@example.test" || !strings.Contains(string(body), "&lt;script&gt;") || strings.Contains(string(body), "<script>") {
		t.Fatalf("unexpected recipients or body: %v, %q", message.Header, body)
	}
	logs, _, err := state.Mails.ListLog(db.Ctx, core.UserAccess{IsAdmin: true}, store.EmailLogFilter{})
	if err != nil || len(logs) != 1 || logs[0].ActorKind == nil || *logs[0].ActorKind != "system" ||
		logs[0].SentBy != nil || logs[0].Status != "sent" || len(logs[0].Recipients) != 1 || logs[0].Recipients[0] != "sink@example.test" {
		t.Fatalf("system mail log = %+v, %v", logs, err)
	}
	code, result = apiRequest(t, handler, cookie, http.MethodGet, "/admin/api/v1/emails", "", nil)
	rows, ok := result.([]any)
	if code != http.StatusOK || !ok || len(rows) != 1 || apiMap(t, rows[0])["actor_kind"] != "system" {
		t.Fatalf("email log API = %d, %v", code, result)
	}
}
