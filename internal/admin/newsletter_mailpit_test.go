package admin_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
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

	"github.com/tonkago/tonkago/internal/admin"
	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/sqlc"
	"github.com/tonkago/tonkago/internal/web"
	"github.com/tonkago/tonkago/site"
)

func TestNewsletterSubscriptionMailpit(t *testing.T) {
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
		"site/emails/confirm.html":    {Data: []byte(`<html><body><a href="{{.Data.ConfirmationURL}}">Confirm</a></body></html>`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	state.Mails = service.NewMailService(service.Config{SMTPHost: smtpAddress}, mail.NewSender(),
		store.NewEmailLogs(sqlc.New(state.Pool)),
		func(_ context.Context, doc *core.Document, _ []core.DocumentEditable, _ string, data map[string]any) (string, error) {
			return templates.Render(doc.Template, map[string]any{"Data": data})
		}, state.Documents)
	emailID := 0
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{{
		Template:   "site/documents/default.html",
		Controller: func(context.Context, site.DocumentRequest) (map[string]any, error) { return nil, nil },
		Form: func(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
			if request.Values.Get("consent") != "yes" {
				return site.FormResult{Errors: map[string]string{"consent": "Bitte zustimmen."}}, nil
			}
			err := request.Newsletter.Subscribe(ctx, site.NewsletterSubscription{
				Email: request.Values.Get("email"), ConsentText: "Receive newsletter",
				ConfirmationDocumentID: int64(emailID),
			})
			return site.FormResult{Redirect: "/?requested=1"}, err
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
	pageID, emailID := create("form-page", "document"), create("confirmation", "email")
	emailPath := "/admin/api/v1/documents/" + itoa(emailID)
	code, result := apiRequest(t, handler, cookie, http.MethodPut, emailPath+"/settings", token,
		map[string]any{"template": "site/emails/confirm.html", "email_subject": "Confirm", "email_from": "sender@example.test"})
	if code != http.StatusOK {
		t.Fatalf("email settings = %d, %v", code, result)
	}
	for _, path := range []string{"/admin/api/v1/documents/" + itoa(pageID), emailPath} {
		code, result = apiRequest(t, handler, cookie, http.MethodPost, path+"/publish", token, map[string]any{"editables": []any{}})
		if code != http.StatusOK {
			t.Fatalf("publish = %d, %v", code, result)
		}
	}
	code, result = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/1", token,
		map[string]any{"root_document_id": pageID, "domains": []string{"form.example.test"}})
	if code != http.StatusOK {
		t.Fatalf("site = %d, %v", code, result)
	}
	get := httptest.NewRecorder()
	handler.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "http://form.example.test/", nil))
	matches := regexp.MustCompile(`name="_csrf" value="([^"]+)"`).FindStringSubmatch(get.Body.String())
	if get.Code != http.StatusOK || len(matches) != 2 || len(get.Result().Cookies()) != 1 {
		t.Fatalf("form GET = %d, %q", get.Code, get.Body.String())
	}
	submit := func(consent string) int {
		t.Helper()
		values := url.Values{"_csrf": {matches[1]}, "email": {"subscriber@example.test"}, "consent": {consent}}
		req := httptest.NewRequest(http.MethodPost, "http://form.example.test/", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(get.Result().Cookies()[0])
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response.Code
	}
	if status := submit(""); status != http.StatusUnprocessableEntity {
		t.Fatalf("missing consent = %d", status)
	}
	if status := submit("yes"); status != http.StatusSeeOther {
		t.Fatalf("subscribe = %d", status)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(strings.TrimRight(apiAddress, "/") + "/api/v1/messages")
	if err != nil {
		t.Fatal(err)
	}
	var messages struct {
		Messages []struct{ ID, Subject string }
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("Mailpit list = %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(&messages); err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	var confirmationIDs []string
	for _, message := range messages.Messages {
		if message.Subject == "Confirm" {
			confirmationIDs = append(confirmationIDs, message.ID)
		}
	}
	if len(confirmationIDs) != 1 {
		t.Fatalf("confirmation messages = %d", len(confirmationIDs))
	}
	response, err = client.Get(strings.TrimRight(apiAddress, "/") + "/api/v1/message/" + url.PathEscape(confirmationIDs[0]) + "/raw")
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
	linkMatch := regexp.MustCompile(`href="([^"]+)"`).FindStringSubmatch(string(body))
	if message.Header.Get("To") != "subscriber@example.test" || len(linkMatch) != 2 {
		t.Fatalf("confirmation recipient or link missing: %v", message.Header)
	}
	link, err := url.Parse(linkMatch[1])
	if err != nil || link.Host != "form.example.test" || link.Path != "/_tonkago/newsletter/confirm" {
		t.Fatal("invalid confirmation URL")
	}
	check := func(want bool) {
		t.Helper()
		confirmed, err := state.NewsletterConsents.Confirmed(db.Ctx, 1, "subscriber@example.test")
		if err != nil || confirmed != want {
			t.Fatalf("confirmed = %v, error %v", confirmed, err)
		}
	}
	getAction := httptest.NewRecorder()
	handler.ServeHTTP(getAction, httptest.NewRequest(http.MethodGet, link.String(), nil))
	if getAction.Code != http.StatusOK || getAction.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("confirmation GET = %d", getAction.Code)
	}
	check(false)
	action := func(path, token string) int {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "http://form.example.test"+path, strings.NewReader(url.Values{"token": {token}}.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	if status := action(link.Path, link.Query().Get("token")); status != http.StatusOK {
		t.Fatalf("confirmation POST = %d", status)
	}
	check(true)
	if status := submit("yes"); status != http.StatusSeeOther {
		t.Fatalf("already confirmed subscription = %d", status)
	}
	response, err = client.Get(strings.TrimRight(apiAddress, "/") + "/api/v1/messages")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(response.Body).Decode(&messages); err != nil {
		_ = response.Body.Close()
		t.Fatal(err)
	}
	_ = response.Body.Close()
	confirmationCount := 0
	for _, message := range messages.Messages {
		if message.Subject == "Confirm" {
			confirmationCount++
		}
	}
	if confirmationCount != 1 {
		t.Fatalf("already confirmed subscription sent another email: %d", confirmationCount)
	}
	if status := action(link.Path, link.Query().Get("token")); status != http.StatusBadRequest {
		t.Fatalf("confirmation replay = %d", status)
	}
	unsubscribe, err := state.NewsletterConsents.NewUnsubscribeToken(db.Ctx, 1, "subscriber@example.test")
	if err != nil {
		t.Fatal(err)
	}
	unsubscribePath := "/_tonkago/newsletter/unsubscribe"
	getAction = httptest.NewRecorder()
	handler.ServeHTTP(getAction, httptest.NewRequest(http.MethodGet, "http://form.example.test"+unsubscribePath+"?token="+url.QueryEscape(unsubscribe), nil))
	if getAction.Code != http.StatusOK {
		t.Fatalf("unsubscribe GET = %d", getAction.Code)
	}
	check(true)
	if status := action(unsubscribePath, unsubscribe); status != http.StatusOK {
		t.Fatalf("unsubscribe POST = %d", status)
	}
	check(false)
}
