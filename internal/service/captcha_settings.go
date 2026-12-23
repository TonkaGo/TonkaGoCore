package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle/secret"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

const (
	settingCaptcha = "forms.captcha"
	// Other instances follow a change after this time at the latest.
	captchaCacheTime = 10 * time.Second
)

var (
	captchaSiteKey = regexp.MustCompile(`^[A-Za-z0-9_.-]{10,200}$`)
	captchaSecret  = regexp.MustCompile(`^[!-~]{10,300}$`)
)

// CaptchaSettings is the CAPTCHA of site forms as an administrator edits it.
// The secret key goes in only, SecretSet tells that one is stored.
type CaptchaSettings struct {
	Provider  string
	SiteKey   string
	Secret    string
	SecretSet bool
	MinScore  float64
	// Fixed tells that the environment decides and nothing can be saved.
	Fixed bool
}

type storedCaptcha struct {
	Provider string  `json:"provider"`
	SiteKey  string  `json:"site_key"`
	Secret   string  `json:"secret"` // sealed
	MinScore float64 `json:"min_score,omitempty"`
}

// CaptchaService finds the CAPTCHA of site forms: TONKAGO_CAPTCHA_* first,
// then the setting saved in Studio.
type CaptchaService struct {
	config CaptchaConfig
	fixed  *Captcha
	store  SettingsStore
	key    []byte
	// refuses asks the provider about a secret key, replaced in tests.
	refuses func(context.Context, *Captcha) bool

	mu      sync.Mutex
	loaded  time.Time
	raw     string
	current *Captcha
}

// NewCaptchaService seals the stored secret key with a key derived from the
// session secret.
func NewCaptchaService(config CaptchaConfig, store SettingsStore, sessionSecret string) *CaptchaService {
	mac := hmac.New(sha256.New, []byte(sessionSecret))
	mac.Write([]byte("tonkago captcha secret v1"))
	return &CaptchaService{config: config, fixed: NewCaptcha(config), store: store, key: mac.Sum(nil), refuses: func(ctx context.Context, c *Captcha) bool { return c.refusesSecret(ctx) }}
}

// Current is the active CAPTCHA, nil without one. Forms that need one refuse
// submissions then.
func (s *CaptchaService) Current(ctx context.Context) *Captcha {
	if s == nil {
		return nil
	}
	if s.fixed != nil {
		return s.fixed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded.IsZero() && time.Since(s.loaded) < captchaCacheTime {
		return s.current
	}
	raw, err := s.read(ctx)
	if err != nil {
		// Keep the last known protection, never switch it off by accident.
		slog.ErrorContext(ctx, "captcha setting not readable", "error", err)
		return s.current
	}
	s.loaded = time.Now()
	if string(raw) != s.raw {
		s.raw, s.current = string(raw), s.open(ctx, raw)
	}
	return s.current
}

func (s *CaptchaService) read(ctx context.Context) (json.RawMessage, error) {
	rows, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.Key == settingCaptcha {
			return row.Value, nil
		}
	}
	return nil, nil
}

func (s *CaptchaService) open(ctx context.Context, raw json.RawMessage) *Captcha {
	var stored storedCaptcha
	if len(raw) == 0 || json.Unmarshal(raw, &stored) != nil || stored.Provider == "" {
		return nil
	}
	key, err := secret.Open(s.key, stored.Secret)
	if err != nil {
		slog.ErrorContext(ctx, "captcha secret key not readable, save it again", "error", err)
		return nil
	}
	return NewCaptcha(CaptchaConfig{Provider: stored.Provider, SiteKey: stored.SiteKey, Secret: key, MinScore: stored.MinScore})
}

// Settings returns the setting without the secret key.
func (s *CaptchaService) Settings(ctx context.Context) (CaptchaSettings, error) {
	if s.fixed != nil {
		return CaptchaSettings{Provider: s.config.Provider, SiteKey: s.config.SiteKey, MinScore: s.config.MinScore, SecretSet: true, Fixed: true}, nil
	}
	raw, err := s.read(ctx)
	if err != nil {
		return CaptchaSettings{}, err
	}
	var stored storedCaptcha
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &stored); err != nil {
			return CaptchaSettings{}, fmt.Errorf("captcha setting: %w", err)
		}
	}
	key, err := secret.Open(s.key, stored.Secret)
	return CaptchaSettings{Provider: stored.Provider, SiteKey: stored.SiteKey, MinScore: stored.MinScore, SecretSet: err == nil && key != ""}, nil
}

// Save stores the setting. An empty provider switches the CAPTCHA off, an
// empty secret key keeps the stored one of the same provider.
func (s *CaptchaService) Save(ctx context.Context, access core.UserAccess, next CaptchaSettings) error {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ErrForbidden
	}
	if s.fixed != nil {
		return fmt.Errorf("%w: TONKAGO_CAPTCHA_PROVIDER sets the CAPTCHA", core.ErrConflict)
	}
	invalid := func(field string) error {
		return &ValidationError{Message: "Invalid value.", Fields: map[string][]string{field: {"invalid"}}}
	}
	stored := storedCaptcha{Provider: next.Provider, SiteKey: strings.TrimSpace(next.SiteKey)}
	if next.Provider == "" {
		stored = storedCaptcha{}
	} else {
		if !ValidCaptchaProvider(next.Provider) {
			return invalid("provider")
		}
		if !captchaSiteKey.MatchString(stored.SiteKey) {
			return invalid("site_key")
		}
		if next.Provider == "recaptcha-v3" {
			if next.MinScore < 0 || next.MinScore > 1 {
				return invalid("min_score")
			}
			stored.MinScore = next.MinScore
		}
		key := strings.TrimSpace(next.Secret)
		if key == "" {
			var err error
			if key, err = s.storedSecret(ctx, next.Provider); err != nil {
				return err
			}
		}
		if !captchaSecret.MatchString(key) || key == stored.SiteKey {
			return invalid("secret")
		}
		if s.refuses(ctx, NewCaptcha(CaptchaConfig{Provider: stored.Provider, SiteKey: stored.SiteKey, Secret: key})) {
			return invalid("secret")
		}
		sealed, err := secret.Seal(s.key, key)
		if err != nil {
			return err
		}
		stored.Secret = sealed
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	if err := s.store.Upsert(ctx, settingCaptcha, raw); err != nil {
		return err
	}
	slog.InfoContext(ctx, "captcha setting changed", "provider", stored.Provider, "user", access.UserID)
	s.mu.Lock()
	s.loaded = time.Time{}
	s.mu.Unlock()
	return nil
}

// storedSecret is the saved secret key, but only for the same provider: the
// key of one provider must not go to another.
func (s *CaptchaService) storedSecret(ctx context.Context, provider string) (string, error) {
	raw, err := s.read(ctx)
	if err != nil || len(raw) == 0 {
		return "", err
	}
	var stored storedCaptcha
	if json.Unmarshal(raw, &stored) != nil || stored.Provider != provider {
		return "", nil
	}
	key, err := secret.Open(s.key, stored.Secret)
	if err != nil {
		return "", nil //nolint:nilerr // an unreadable key has to be entered again
	}
	return key, nil
}
