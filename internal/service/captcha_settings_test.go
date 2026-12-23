package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type memorySettings struct {
	SettingsStore
	rows map[string]json.RawMessage
	err  error
}

func (m *memorySettings) List(context.Context) ([]core.Setting, error) {
	var rows []core.Setting
	for key, value := range m.rows {
		rows = append(rows, core.Setting{Key: key, Value: value})
	}
	return rows, m.err
}

func (m *memorySettings) Upsert(_ context.Context, key string, value json.RawMessage) error {
	m.rows[key] = value
	return nil
}

const testSecret = "0123456789012345678901234567890123456789012345678901234567890123"

func captchaService(store *memorySettings, config CaptchaConfig) *CaptchaService {
	s := NewCaptchaService(config, store, testSecret)
	s.refuses = func(_ context.Context, c *Captcha) bool { return c.config.Secret == "refused-secret-key" }
	return s
}

func TestCaptchaSettings(t *testing.T) {
	ctx, store := t.Context(), &memorySettings{rows: map[string]json.RawMessage{}}
	s := captchaService(store, CaptchaConfig{})
	admin, editor := core.UserAccess{IsAdmin: true}, core.UserAccess{}
	valid := CaptchaSettings{Provider: "turnstile", SiteKey: "0x4AAAAAAAsite", Secret: "0x4AAAAAAAsecret"}

	if s.Current(ctx) != nil {
		t.Fatal("no captcha without a setting")
	}
	if err := s.Save(ctx, editor, valid); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("editor saves: %v", err)
	}
	for name, change := range map[string]func(*CaptchaSettings){
		"provider":       func(c *CaptchaSettings) { c.Provider = "https://evil.example" },
		"site key":       func(c *CaptchaSettings) { c.SiteKey = `"><script>` },
		"no secret":      func(c *CaptchaSettings) { c.Secret = "" },
		"line break":     func(c *CaptchaSettings) { c.Secret = "0x4AAAA\r\nAAAsecret" },
		"refused secret": func(c *CaptchaSettings) { c.Secret = "refused-secret-key" },
		"same keys":      func(c *CaptchaSettings) { c.Secret = c.SiteKey },
		"score":          func(c *CaptchaSettings) { c.Provider, c.MinScore = "recaptcha-v3", 2 },
	} {
		wrong := valid
		change(&wrong)
		var invalid *ValidationError
		if err := s.Save(ctx, admin, wrong); !errors.As(err, &invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(store.rows) != 0 {
		t.Fatal("a refused setting was stored")
	}
	if err := s.Save(ctx, admin, valid); err != nil {
		t.Fatal(err)
	}
	if raw := string(store.rows[settingCaptcha]); strings.Contains(raw, valid.Secret) || !strings.Contains(raw, "enc:v1:") {
		t.Fatalf("secret key is not sealed: %s", raw)
	}
	if got := s.Current(ctx); got == nil || got.config.Secret != valid.Secret || got.Widget().Provider != "turnstile" {
		t.Fatalf("current = %+v", got)
	}
	view, err := s.Settings(ctx)
	if err != nil || view.Secret != "" || !view.SecretSet || view.Fixed {
		t.Fatalf("view = %+v %v", view, err)
	}

	// The site key can change alone, another provider needs its own secret.
	if err := s.Save(ctx, admin, CaptchaSettings{Provider: "turnstile", SiteKey: "0x4AAAAAAAother"}); err != nil || s.Current(ctx).config.Secret != valid.Secret {
		t.Fatalf("keep the secret key: %v", err)
	}
	if err := s.Save(ctx, admin, CaptchaSettings{Provider: "hcaptcha", SiteKey: "0x4AAAAAAAother"}); err == nil {
		t.Fatal("the secret key of one provider went to another")
	}

	// A new session secret makes the key unreadable: no protection is
	// reported, forms that need it refuse.
	other := NewCaptchaService(CaptchaConfig{}, store, strings.Repeat("x", 64))
	if view, err := other.Settings(ctx); err != nil || view.SecretSet || other.Current(ctx) != nil {
		t.Fatalf("other key: %+v %v", view, err)
	}

	// A database error keeps the last protection.
	store.err = errors.New("down")
	s.loaded = s.loaded.Add(-captchaCacheTime)
	if s.Current(ctx) == nil {
		t.Fatal("a failed read switched the captcha off")
	}
	store.err = nil
	if err := s.Save(ctx, admin, CaptchaSettings{}); err != nil || s.Current(ctx) != nil {
		t.Fatalf("switch off: %v", err)
	}
	if strings.Contains(string(store.rows[settingCaptcha]), "enc:v1:") {
		t.Fatal("the secret key stays after switching off")
	}
}

func TestCaptchaEnvironmentWins(t *testing.T) {
	store := &memorySettings{rows: map[string]json.RawMessage{}}
	s := captchaService(store, CaptchaConfig{Provider: "hcaptcha", SiteKey: "environment", Secret: "environment-secret"})
	if err := s.Save(t.Context(), core.UserAccess{IsAdmin: true}, CaptchaSettings{}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("save = %v", err)
	}
	view, err := s.Settings(t.Context())
	if err != nil || !view.Fixed || view.Provider != "hcaptcha" || s.Current(t.Context()) == nil {
		t.Fatalf("view = %+v %v", view, err)
	}
	if (*CaptchaService)(nil).Current(t.Context()) != nil {
		t.Fatal("nil service")
	}
}
