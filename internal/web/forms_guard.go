package web

import (
	"context"
	"crypto/hmac"
	"log/slog"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	siteform "github.com/TonkaGo/TonkaGoCore/site/form"
)

// formGuard runs the bot checks of one submission (site.FormGuard):
// honeypot, time trap from the verified token, JavaScript check and
// captcha. The CSRF token and the rate limit were checked before.
type formGuard struct {
	security *service.FormSecurity
	token    string
	host     string
	client   netip.Addr
	captcha  *service.Captcha
	now      time.Time
}

func (g formGuard) Check(ctx context.Context, definition *siteform.Definition, values url.Values) siteform.Verdict {
	rules := definition.Security()
	if rules.Honeypot && strings.TrimSpace(values.Get(g.security.HoneypotName(definition.Name()))) != "" {
		return siteform.Verdict{Bot: true, Reason: "honeypot"}
	}
	if rules.MinDuration > 0 {
		issued, ok := service.TokenIssued(g.token)
		if !ok || g.now.Sub(issued) < rules.MinDuration {
			return siteform.Verdict{Error: "too_fast", Reason: "time trap"}
		}
	}
	if rules.RequireJS {
		expected := g.security.JSToken(definition.Name(), g.token)
		if !hmac.Equal([]byte(values.Get(siteform.FieldJS)), []byte(expected)) {
			return siteform.Verdict{Error: "js", Reason: "javascript check"}
		}
	}
	if rules.Captcha {
		if g.captcha == nil {
			slog.ErrorContext(ctx, "form requires a captcha but none is configured", "form", definition.Name())
			return siteform.Verdict{Error: "captcha_unavailable", Reason: "captcha not configured"}
		}
		address := ""
		if g.client.IsValid() {
			address = g.client.String()
		}
		if err := g.captcha.Verify(ctx, values.Get(g.captcha.ResponseField()), address, g.host, definition.Name()); err != nil {
			return siteform.Verdict{Error: "captcha", Reason: err.Error()}
		}
	}
	return siteform.Verdict{}
}
