package bundlehost

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func TestCaptchaHostNeedsSettingsRight(t *testing.T) {
	h := &Host{captcha: service.NewCaptchaService(service.CaptchaConfig{}, nil, "session")}
	next := bundle.CaptchaSettings{Provider: "other", SiteKey: "0123456789", Secret: "9876543210"}
	for name, access := range map[string]bundle.Access{
		"nobody": {}, "system": bundleaccess.System("test"), "editor": bundleaccess.FromUser(core.UserAccess{UserID: 7}),
	} {
		if err := h.SaveCaptcha(t.Context(), access, next); !errors.Is(err, bundle.ErrForbidden) && !errors.Is(err, bundle.ErrNoAccess) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := h.Captcha(t.Context(), bundle.Access{}); !errors.Is(err, bundle.ErrNoAccess) {
		t.Errorf("read without a user: %v", err)
	}
	var invalid *bundle.CaptchaError
	err := h.SaveCaptcha(t.Context(), bundleaccess.FromUser(core.UserAccess{UserID: 1, IsAdmin: true}), next)
	if !errors.As(err, &invalid) || invalid.Field != "provider" || !errors.Is(err, bundle.ErrInvalid) {
		t.Errorf("invalid provider: %v", err)
	}
}
