package service

import (
	"context"
	"log/slog"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// SecondFactorStatus is what an admin sees about another user's
// second factors (no secrets, no credential ids).
type SecondFactorStatus struct {
	EmailCode bool `json:"email_code"`
	Passkeys  int  `json:"passkeys"`
	Enabled   bool `json:"enabled"`
}

// SecondFactorReset reports what a reset removed.
type SecondFactorReset struct {
	EmailCode bool `json:"email_code"`
	Passkeys  int  `json:"passkeys"`
}

// secondFactorTarget loads the user an admin acts on. Only admins
// manage other users' second factors, and never their own here: the
// own factors are changed in the profile (with their own checks).
func (s *SecurityService) secondFactorTarget(ctx context.Context, access core.UserAccess, userID int64) (*core.User, error) {
	if !access.IsAdmin {
		return nil, core.ErrForbidden
	}
	target, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, core.ErrNotFound
	}
	return target, nil
}

// SecondFactorStatusOf reports the email code switch and the number
// of passkeys of a user (admin only).
func (s *SecurityService) SecondFactorStatusOf(ctx context.Context, access core.UserAccess, userID int64) (SecondFactorStatus, error) {
	target, err := s.secondFactorTarget(ctx, access, userID)
	if err != nil {
		return SecondFactorStatus{}, err
	}
	keys, err := s.store.ListPasskeys(ctx, userID)
	if err != nil {
		return SecondFactorStatus{}, err
	}
	return SecondFactorStatus{
		EmailCode: target.TwoFAEmailEnabled,
		Passkeys:  len(keys),
		Enabled:   target.TwoFAEmailEnabled || len(keys) > 0,
	}, nil
}

// ResetSecondFactor removes every second factor of another user
// (lost phone, lost security key): the email code is switched off,
// open email challenges are cleared and all passkeys are deleted.
// The user then signs in with the password alone and can set up the
// second factor again in the profile. Admin only, never for the own
// account; logged with actor and target.
func (s *SecurityService) ResetSecondFactor(ctx context.Context, access core.UserAccess, userID int64) (SecondFactorReset, error) {
	if access.UserID == userID {
		return SecondFactorReset{}, &ValidationError{
			Message: "Your own two-factor authentication is managed in your profile.",
			Fields:  map[string][]string{"twofa": {"own_account"}},
		}
	}
	target, err := s.secondFactorTarget(ctx, access, userID)
	if err != nil {
		return SecondFactorReset{}, err
	}
	keys, err := s.store.ListPasskeys(ctx, userID)
	if err != nil {
		return SecondFactorReset{}, err
	}
	result := SecondFactorReset{EmailCode: target.TwoFAEmailEnabled}
	for _, key := range keys {
		if err := s.store.DeletePasskey(ctx, userID, key.ID); err != nil {
			return result, err
		}
		result.Passkeys++
	}
	if err := s.store.SetTwoFAEmail(ctx, userID, false); err != nil {
		return result, err
	}
	if err := s.store.ClearChallenges(ctx, userID, core.ChallengeEmailOTP); err != nil {
		return result, err
	}
	slog.WarnContext(ctx, "second factor reset by admin",
		"actor_id", access.UserID, "user_id", userID, "username", target.Username,
		"email_code", result.EmailCode, "passkeys", result.Passkeys)
	return result, nil
}
