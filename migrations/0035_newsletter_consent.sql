-- +goose Up
CREATE TABLE newsletter_consents (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    site_id BIGINT NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'confirmed', 'unsubscribed')),
    consent_text TEXT NOT NULL,
    confirmation_digest BYTEA UNIQUE,
    confirmation_expires_at TIMESTAMPTZ,
    confirmed_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (site_id, email),
    CHECK (
        (status = 'pending' AND confirmation_digest IS NOT NULL AND octet_length(confirmation_digest) = 32 AND confirmation_expires_at IS NOT NULL)
        OR
        (status <> 'pending' AND confirmation_digest IS NULL AND confirmation_expires_at IS NULL)
    ),
    CHECK (status <> 'confirmed' OR confirmed_at IS NOT NULL)
);

CREATE TABLE newsletter_consent_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    consent_id BIGINT NOT NULL REFERENCES newsletter_consents(id) ON DELETE CASCADE,
    event TEXT NOT NULL CHECK (event IN ('requested', 'confirmed', 'unsubscribed')),
    consent_text TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE newsletter_unsubscribe_tokens (
    digest BYTEA PRIMARY KEY CHECK (octet_length(digest) = 32),
    consent_id BIGINT NOT NULL REFERENCES newsletter_consents(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX newsletter_consent_events_consent_id ON newsletter_consent_events (consent_id);
CREATE INDEX newsletter_unsubscribe_tokens_consent_id ON newsletter_unsubscribe_tokens (consent_id);
