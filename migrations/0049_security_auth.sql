-- +goose Up
-- Security: OIDC identities, WebAuthn passkeys, second-factor login
-- challenges and per-user 2FA preferences.
--
-- - auth_identities links a user to an external OIDC subject (JIT
--   provisioning creates the user row on first login; the subject is
--   the stable key, email is only a fallback hint).
-- - passkeys stores WebAuthn credentials (public key + counter);
--   neither secrets nor private keys ever leave the authenticator.
-- - login_challenges holds short-lived second-factor state between
--   the password step and session issuance: email OTP hashes and
--   WebAuthn ceremonies share the table (kind = email_otp | webauthn).
-- - users.twofa_email_enabled opts a user into the email code;
--   users.password_login_disabled lets operators (or SSO-only
--   accounts) turn the password step off entirely.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS twofa_email_enabled boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS password_login_disabled boolean NOT NULL DEFAULT false;

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS auth_identities (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider   text NOT NULL,
    subject    text NOT NULL,
    email      text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, subject)
);
-- +goose StatementEnd

CREATE INDEX IF NOT EXISTS auth_identities_user_idx ON auth_identities (user_id);

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS passkeys (
    id              bytea PRIMARY KEY,
    user_id         bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    public_key      bytea NOT NULL,
    sign_count      bigint NOT NULL DEFAULT 0,
    name            text NOT NULL DEFAULT '',
    transports      text[] NOT NULL DEFAULT '{}',
    created_at      timestamptz NOT NULL DEFAULT now(),
    last_used_at    timestamptz
);
-- +goose StatementEnd

CREATE INDEX IF NOT EXISTS passkeys_user_idx ON passkeys (user_id);

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS login_challenges (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id       bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind          text NOT NULL,
    payload       text NOT NULL DEFAULT '',
    attempts      integer NOT NULL DEFAULT 0,
    expires_at    timestamptz NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

CREATE INDEX IF NOT EXISTS login_challenges_user_exp_idx
    ON login_challenges (user_id, kind, expires_at);

-- +goose Down
DROP TABLE IF EXISTS login_challenges;
DROP TABLE IF EXISTS passkeys;
DROP TABLE IF EXISTS auth_identities;
ALTER TABLE users
    DROP COLUMN IF EXISTS twofa_email_enabled,
    DROP COLUMN IF EXISTS password_login_disabled;
