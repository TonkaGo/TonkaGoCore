package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle/outbound"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

// CaptchaConfig selects the captcha of site forms
// (TONKAGO_CAPTCHA_PROVIDER, _SITE_KEY, _SECRET, _MIN_SCORE).
type CaptchaConfig struct {
	Provider string
	SiteKey  string
	Secret   string
	// MinScore is the reCAPTCHA v3 threshold (0 … 1, default 0.5).
	MinScore float64
}

type captchaProvider struct {
	verifyURL     string
	script        func(siteKey string) string
	responseField string
	scored        bool
	// actions: the provider reports the action (form.CaptchaAction).
	actions bool
	// testSecrets are the public test secrets of the provider. They
	// accept every visitor and report a hostname of the provider.
	testSecrets []string
}

var captchaProviders = map[string]captchaProvider{
	"recaptcha-v3": {
		verifyURL: "https://www.google.com/recaptcha/api/siteverify",
		script: func(key string) string {
			return "https://www.google.com/recaptcha/api.js?render=" + url.QueryEscape(key)
		},
		responseField: "g-recaptcha-response",
		scored:        true,
		actions:       true,
	},
	"recaptcha-v2": {
		verifyURL:     "https://www.google.com/recaptcha/api/siteverify",
		script:        func(string) string { return "https://www.google.com/recaptcha/api.js" },
		responseField: "g-recaptcha-response",
		testSecrets:   []string{"6LeIxAcTAAAAAGG-vFI1TnRWxMZNFuojJ4WifJWe"},
	},
	"turnstile": {
		verifyURL:     "https://challenges.cloudflare.com/turnstile/v0/siteverify",
		script:        func(string) string { return "https://challenges.cloudflare.com/turnstile/v0/api.js" },
		responseField: "cf-turnstile-response",
		actions:       true,
		testSecrets: []string{
			"1x0000000000000000000000000000000AA",
			"2x0000000000000000000000000000000AA",
			"3x0000000000000000000000000000000AA",
		},
	},
	"hcaptcha": {
		verifyURL:     "https://api.hcaptcha.com/siteverify",
		script:        func(string) string { return "https://js.hcaptcha.com/1/api.js" },
		responseField: "h-captcha-response",
		testSecrets:   []string{"0x0000000000000000000000000000000000000000"},
	},
}

// ValidCaptchaProvider reports a supported provider name.
func ValidCaptchaProvider(name string) bool {
	_, ok := captchaProviders[name]
	return ok
}

// Captcha verifies captcha tokens of site forms server-side.
type Captcha struct {
	config   CaptchaConfig
	provider captchaProvider
	client   *http.Client
	// verifyURL may be replaced in tests.
	verifyURL string
	testKey   bool
}

// NewCaptcha returns nil without a configured provider.
func NewCaptcha(config CaptchaConfig) *Captcha {
	provider, ok := captchaProviders[config.Provider]
	if !ok || config.SiteKey == "" || config.Secret == "" {
		return nil
	}
	if config.MinScore <= 0 || config.MinScore > 1 {
		config.MinScore = 0.5
	}
	testKey := slices.Contains(provider.testSecrets, config.Secret)
	if testKey {
		slog.Warn("captcha uses a public test key: site forms are not protected", "provider", config.Provider)
	}
	return &Captcha{testKey: testKey, config: config, provider: provider, verifyURL: provider.verifyURL, client: &http.Client{CheckRedirect: outbound.SameOriginRedirect, Timeout: 5 * time.Second}}
}

// Widget describes the captcha for rendering.
func (c *Captcha) Widget() *form.CaptchaWidget {
	if c == nil {
		return nil
	}
	return &form.CaptchaWidget{
		Provider:      c.config.Provider,
		SiteKey:       c.config.SiteKey,
		Script:        c.provider.script(c.config.SiteKey),
		ResponseField: c.provider.responseField,
	}
}

// ResponseField is the request field with the captcha token.
func (c *Captcha) ResponseField() string {
	if c == nil {
		return ""
	}
	return c.provider.responseField
}

type captchaAnswer struct {
	Success  bool     `json:"success"`
	Score    *float64 `json:"score"`
	Action   string   `json:"action"`
	Hostname string   `json:"hostname"`
	Errors   []string `json:"error-codes"`
}

// Verify checks a token with the provider: success, hostname of the
// request, action (form.CaptchaAction of the form name; reCAPTCHA v3 and
// Turnstile) and, for reCAPTCHA v3, the score. With a public test key only
// success counts.
func (c *Captcha) Verify(ctx context.Context, token, remoteIP, host, formName string) error {
	if c == nil {
		return fmt.Errorf("captcha not configured")
	}
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 4096 {
		return fmt.Errorf("captcha token missing or too long")
	}
	answer, err := c.ask(ctx, token, remoteIP)
	if err != nil {
		return err
	}
	if !answer.Success {
		return fmt.Errorf("captcha rejected: %s", strings.Join(answer.Errors, ","))
	}
	if c.testKey {
		return nil
	}
	if answer.Hostname != "" && host != "" && !strings.EqualFold(answer.Hostname, stripPort(host)) {
		return fmt.Errorf("captcha hostname %q does not match %q", answer.Hostname, host)
	}
	if action := form.CaptchaAction(formName); c.provider.actions && answer.Action != "" && answer.Action != action {
		return fmt.Errorf("captcha action %q does not match %q", answer.Action, action)
	}
	if c.provider.scored {
		if answer.Score == nil || *answer.Score < c.config.MinScore {
			return fmt.Errorf("captcha score below %.2f", c.config.MinScore)
		}
	}
	return nil
}

func stripPort(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		return name
	}
	return host
}

// ask sends one token to the provider.
func (c *Captcha) ask(ctx context.Context, token, remoteIP string) (captchaAnswer, error) {
	values := url.Values{"secret": {c.config.Secret}, "response": {token}}
	if remoteIP != "" {
		values.Set("remoteip", remoteIP)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.verifyURL, strings.NewReader(values.Encode()))
	if err != nil {
		return captchaAnswer{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.client.Do(request)
	if err != nil {
		return captchaAnswer{}, fmt.Errorf("captcha verify: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	// Turnstile answers a wrong secret key with status 400.
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusBadRequest {
		return captchaAnswer{}, fmt.Errorf("captcha verify: status %d", response.StatusCode)
	}
	var answer captchaAnswer
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&answer); err != nil {
		return captchaAnswer{}, fmt.Errorf("captcha verify: %w", err)
	}
	return answer, nil
}

// refusesSecret asks the provider with a token that cannot be valid. Only the
// clear answer that the secret key is wrong counts, a provider that cannot be
// reached does not stop the administrator.
func (c *Captcha) refusesSecret(ctx context.Context) bool {
	answer, err := c.ask(ctx, "secret-key-check", "")
	return err == nil && slices.Contains(answer.Errors, "invalid-input-secret")
}
