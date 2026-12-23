package bundlehost

import (
	"context"
	"errors"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

var _ bundle.CaptchaHost = (*Host)(nil)

// Captcha implements bundle.CaptchaHost.
func (h *Host) Captcha(ctx context.Context, access bundle.Access) (bundle.CaptchaSettings, error) {
	if !access.Valid() {
		return bundle.CaptchaSettings{}, bundle.ErrNoAccess
	}
	if h.captcha == nil {
		return bundle.CaptchaSettings{}, core.ErrNotFound
	}
	settings, err := h.captcha.Settings(ctx)
	settings.Secret = ""
	return bundle.CaptchaSettings(settings), err
}

// SaveCaptcha implements bundle.CaptchaHost. Only a user with
// settings.manage may save, system access is not enough.
func (h *Host) SaveCaptcha(ctx context.Context, access bundle.Access, settings bundle.CaptchaSettings) (writeErr error) {
	ctx = h.writeContext(ctx, access, "SaveCaptcha")
	defer h.deniedWrite(ctx, &writeErr)
	if !access.Valid() || access.IsSystem() {
		return bundle.ErrNoAccess
	}
	if h.captcha == nil {
		return core.ErrNotFound
	}
	err := h.captcha.Save(ctx, h.toCoreAccess(access), service.CaptchaSettings(settings))
	var invalid *service.ValidationError
	if errors.As(err, &invalid) {
		for field := range invalid.Fields {
			return &bundle.CaptchaError{Field: field}
		}
	}
	return err
}
