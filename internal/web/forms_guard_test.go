package web

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	siteform "github.com/TonkaGo/TonkaGoCore/site/form"
)

func TestFormGuard(t *testing.T) {
	security, err := service.NewFormSecurity(strings.Repeat("k", 64))
	if err != nil {
		t.Fatal(err)
	}
	shown := time.Unix(1_700_000_000, 0)
	_, token, _ := security.IssueToken("", "example.com", 1, shown)
	definition := siteform.New("contact").Text("name").RequireJS()
	guard := formGuard{security: security, token: token, now: shown.Add(10 * time.Second)}
	valid := url.Values{siteform.FieldJS: {security.JSToken("contact", token)}}

	if verdict := guard.Check(context.Background(), definition, valid); verdict.Bot || verdict.Error != "" {
		t.Fatalf("valid submission refused: %+v", verdict)
	}
	trap := url.Values{siteform.FieldJS: valid[siteform.FieldJS], security.HoneypotName("contact"): {"http://spam"}}
	if verdict := guard.Check(context.Background(), definition, trap); !verdict.Bot {
		t.Fatalf("honeypot ignored: %+v", verdict)
	}
	fast := guard
	fast.now = shown.Add(time.Second)
	if verdict := fast.Check(context.Background(), definition, valid); verdict.Error != "too_fast" {
		t.Fatalf("time trap ignored: %+v", verdict)
	}
	if verdict := guard.Check(context.Background(), definition, url.Values{}); verdict.Error != "js" {
		t.Fatalf("missing js value accepted: %+v", verdict)
	}
	if verdict := guard.Check(context.Background(), siteform.New("x").Captcha(), url.Values{}); verdict.Error != "captcha_unavailable" {
		t.Fatalf("missing captcha config accepted: %+v", verdict)
	}
}
