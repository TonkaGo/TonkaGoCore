package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type noticeUsers []core.User

func (u noticeUsers) List(context.Context) ([]core.User, error) { return u, nil }

func TestSecurityNotices(t *testing.T) {
	body, status := "", http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name, values := range r.Header {
			if strings.Contains(strings.Join(values, ""), "2026") {
				t.Errorf("%s tells the version: %v", name, values)
			}
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	var announced, sent []string
	notices := SecurityNotices{
		URL: server.URL, Client: NewSecurityNoticesClient(),
		Installed: map[string]string{"core": "2026.12.1", "studio": "2026.12.0", "shop": "2026.12.0", "own": "", "old": "1.0.0-rc.3"},
		Users: noticeUsers{
			{ID: 1, Active: true, IsAdmin: true, Language: "de"},
			{ID: 2, Active: true, Language: "en"},
			{ID: 3, IsAdmin: true, Language: "en"},
		},
		Notify: func(_ context.Context, id int64, title, body, kind string) (core.Notification, error) {
			if id != 1 || kind != "security" {
				t.Errorf("notified %d, %s", id, kind)
			}
			sent = append(sent, title+"\n"+body)
			return core.Notification{}, nil
		},
		Announced: func(context.Context) ([]string, error) { return announced, nil },
		Remember:  func(_ context.Context, list []string) error { announced = list; return nil },
	}
	run := func(want int) {
		t.Helper()
		if got, err := notices.Run(context.Background()); err != nil || got != want {
			t.Errorf("%s: run = %d, %v, want %d", body, got, err, want)
		}
	}
	body = `{}`
	run(0)
	// Installed, older or unknown versions and foreign texts say nothing.
	body = `{"core":"2026.12.1","studio":"2026.11.9","own":"2027.1.0","forms":"2027.1.0","shop":"9.9.9 call +41 or see https://evil.example"}`
	run(0)
	body = `{"core":"2026.12.2","old":"1.0.0"}`
	run(2)
	run(0) // once only
	if len(sent) != 1 || !strings.Contains(sent[0], "core 2026.12.2\nold 1.0.0\n") || !strings.HasPrefix(sent[0], "Sicherheitsupdate") {
		t.Errorf("sent = %q", sent)
	}
	body = `{"core":"2026.12.3"}`
	run(1)

	for _, broken := range []string{"<html>", strings.Repeat(" ", maxSecurityNotices+1) + "{}"} {
		body = broken
		if _, err := notices.Run(context.Background()); err == nil {
			t.Error("a broken list was accepted")
		}
	}
	body, status = `{"core":"2027.1.0"}`, http.StatusNotFound
	if _, err := notices.Run(context.Background()); err == nil {
		t.Error("status 404 was accepted")
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"core":"2027.1.0"}`))
	}))
	defer other.Close()
	redirect := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer redirect.Close()
	notices.URL = redirect.URL
	if _, err := notices.Run(context.Background()); err == nil {
		t.Error("a redirect to another host was followed")
	}
}
