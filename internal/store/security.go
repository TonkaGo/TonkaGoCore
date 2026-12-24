package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// Security provides persistence for OIDC identities, passkeys, login
// challenges and the per-user 2FA preferences.
type Security struct {
	queries *sqlc.Queries
}

func NewSecurity(queries *sqlc.Queries) *Security {
	return &Security{queries: queries}
}

// CreateIdentity links a user to an OIDC subject.
func (r *Security) CreateIdentity(ctx context.Context, userID int64, provider, subject, email string) (core.AuthIdentity, error) {
	row, err := r.queries.CreateAuthIdentity(ctx, sqlc.CreateAuthIdentityParams{
		UserID: userID, Provider: provider, Subject: subject, Email: &email,
	})
	if err != nil {
		return core.AuthIdentity{}, mapError(err)
	}
	return mapAuthIdentity(row), nil
}

// FindIdentity returns nil when the (provider, subject) pair is unknown.
func (r *Security) FindIdentity(ctx context.Context, provider, subject string) (*core.AuthIdentity, error) {
	row, err := r.queries.FindAuthIdentity(ctx, sqlc.FindAuthIdentityParams{Provider: provider, Subject: subject})
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapAuthIdentity(row)
	return &mapped, nil
}

// ListIdentities returns a user's linked providers.
func (r *Security) ListIdentities(ctx context.Context, userID int64) ([]core.AuthIdentity, error) {
	rows, err := r.queries.ListAuthIdentities(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]core.AuthIdentity, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapAuthIdentity(row))
	}
	return out, nil
}

// DeleteIdentity removes a link owned by the user.
func (r *Security) DeleteIdentity(ctx context.Context, userID, id int64) error {
	affected, err := r.queries.DeleteAuthIdentity(ctx, sqlc.DeleteAuthIdentityParams{ID: id, UserID: userID})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// CreatePasskey stores one WebAuthn credential.
func (r *Security) CreatePasskey(ctx context.Context, key core.Passkey) (core.Passkey, error) {
	row, err := r.queries.CreatePasskey(ctx, sqlc.CreatePasskeyParams{
		ID: key.ID, UserID: key.UserID, PublicKey: key.PublicKey,
		SignCount: int64(key.SignCount), Name: key.Name, Transports: key.Transports, BackupEligible: key.BackupEligible,
	})
	if err != nil {
		return core.Passkey{}, mapError(err)
	}
	return mapPasskey(row), nil
}

// FindPasskey returns nil when the credential id is unknown.
func (r *Security) FindPasskey(ctx context.Context, id []byte) (*core.Passkey, error) {
	row, err := r.queries.FindPasskey(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapPasskey(row)
	return &mapped, nil
}

// ListPasskeys returns a user's credentials.
func (r *Security) ListPasskeys(ctx context.Context, userID int64) ([]core.Passkey, error) {
	rows, err := r.queries.ListPasskeys(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]core.Passkey, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapPasskey(row))
	}
	return out, nil
}

// UpdatePasskeyUse persists the new signature counter after a login.
// The conditional update refuses regressions, so a raced clone
// assertion surfaces as a conflict instead of rewinding the counter.
func (r *Security) UpdatePasskeyUse(ctx context.Context, id []byte, signCount uint64, eligible bool) error {
	affected, err := r.queries.UpdatePasskeyUse(ctx, sqlc.UpdatePasskeyUseParams{ID: id, SignCount: int64(signCount), BackupEligible: &eligible})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrConflict
	}
	return nil
}

// DeletePasskey removes a credential owned by the user.
func (r *Security) DeletePasskey(ctx context.Context, userID int64, id []byte) error {
	affected, err := r.queries.DeletePasskey(ctx, sqlc.DeletePasskeyParams{ID: id, UserID: userID})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// CreateChallenge stores one second-factor challenge.
func (r *Security) CreateChallenge(ctx context.Context, challenge core.LoginChallenge) (core.LoginChallenge, error) {
	row, err := r.queries.CreateLoginChallenge(ctx, sqlc.CreateLoginChallengeParams{
		UserID: challenge.UserID, Kind: challenge.Kind,
		Payload:   challenge.Payload,
		ExpiresAt: pgtype.Timestamptz{Time: challenge.ExpiresAt, Valid: true},
	})
	if err != nil {
		return core.LoginChallenge{}, mapError(err)
	}
	return mapChallenge(row), nil
}

// LatestChallenge returns the newest unexpired challenge of a kind,
// or nil when none exists.
func (r *Security) LatestChallenge(ctx context.Context, userID int64, kind string) (*core.LoginChallenge, error) {
	row, err := r.queries.LatestLoginChallenge(ctx, sqlc.LatestLoginChallengeParams{UserID: userID, Kind: kind})
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapChallenge(row)
	return &mapped, nil
}

// IncChallengeAttempts atomically consumes one attempt and returns
// the new count; ErrNotFound when the challenge is burned (attempts
// exhausted) or expired.
func (r *Security) IncChallengeAttempts(ctx context.Context, id int64) (int64, error) {
	attempts, err := r.queries.IncLoginChallengeAttempts(ctx, id)
	if err != nil {
		return 0, mapError(err)
	}
	return int64(attempts), nil
}

// DeleteChallenge removes one challenge; ErrNotFound when it was already
// gone (another request consumed the code first).
func (r *Security) DeleteChallenge(ctx context.Context, id int64) error {
	rows, err := r.queries.DeleteLoginChallenge(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return core.ErrNotFound
	}
	return nil
}

// ClearChallenges removes every challenge of a kind for a user.
func (r *Security) ClearChallenges(ctx context.Context, userID int64, kind string) error {
	_, err := r.queries.DeleteUserLoginChallenges(ctx, sqlc.DeleteUserLoginChallengesParams{UserID: userID, Kind: kind})
	if err != nil {
		return mapError(err)
	}
	return nil
}

// SetPasswordLoginDisabled toggles the password step for a user.
func (r *Security) SetPasswordLoginDisabled(ctx context.Context, userID int64, disabled bool) error {
	_, err := r.queries.SetUserPasswordLoginDisabled(ctx, sqlc.SetUserPasswordLoginDisabledParams{ID: userID, PasswordLoginDisabled: disabled})
	if err != nil {
		return mapError(err)
	}
	return nil
}

// SetTwoFAEmail toggles the email second factor.
func (r *Security) SetTwoFAEmail(ctx context.Context, userID int64, enabled bool) error {
	_, err := r.queries.SetUserTwoFAEmail(ctx, sqlc.SetUserTwoFAEmailParams{ID: userID, TwofaEmailEnabled: enabled})
	if err != nil {
		return mapError(err)
	}
	return nil
}

func mapAuthIdentity(row sqlc.AuthIdentity) core.AuthIdentity {
	email := ""
	if row.Email != nil {
		email = *row.Email
	}
	return core.AuthIdentity{
		ID: row.ID, UserID: row.UserID, Provider: row.Provider,
		Subject: row.Subject, Email: email,
		CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
	}
}

func mapPasskey(row sqlc.Passkey) core.Passkey {
	var lastUsed *time.Time
	if row.LastUsedAt.Valid {
		t := row.LastUsedAt.Time
		lastUsed = &t
	}
	return core.Passkey{
		ID: row.ID, UserID: row.UserID, PublicKey: row.PublicKey,
		SignCount: uint64(row.SignCount), Name: row.Name,
		Transports: row.Transports, CreatedAt: row.CreatedAt.Time,
		LastUsedAt: lastUsed, BackupEligible: row.BackupEligible,
	}
}

func mapChallenge(row sqlc.LoginChallenge) core.LoginChallenge {
	return core.LoginChallenge{
		ID: row.ID, UserID: row.UserID, Kind: row.Kind,
		Payload: row.Payload, Attempts: int(row.Attempts),
		ExpiresAt: row.ExpiresAt.Time, CreatedAt: row.CreatedAt.Time,
	}
}
