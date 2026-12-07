-- +goose Up
CREATE TABLE newsletter_campaigns (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    site_id BIGINT NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    document_id BIGINT REFERENCES documents(id) ON DELETE SET NULL,
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    status TEXT NOT NULL CHECK (status IN ('draft', 'running', 'paused', 'completed')),
    pause_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE newsletter_deliveries (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    campaign_id BIGINT NOT NULL REFERENCES newsletter_campaigns(id) ON DELETE CASCADE,
    consent_id BIGINT NOT NULL REFERENCES newsletter_consents(id) ON DELETE CASCADE,
    object_id BIGINT REFERENCES objects(id) ON DELETE SET NULL,
    recipient TEXT NOT NULL,
    sender TEXT NOT NULL,
    reply_to TEXT[] NOT NULL,
    subject TEXT NOT NULL,
    html_body TEXT NOT NULL,
    unsubscribe_placeholder TEXT NOT NULL CHECK (length(unsubscribe_placeholder) = 43 AND position(unsubscribe_placeholder IN html_body) > 0),
    status TEXT NOT NULL CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'unknown', 'skipped')),
    attempt_token BYTEA,
    lease_expires_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (campaign_id, consent_id),
    CHECK (
        (status = 'sending' AND attempt_token IS NOT NULL AND octet_length(attempt_token) = 32 AND lease_expires_at IS NOT NULL)
        OR
        (status <> 'sending' AND attempt_token IS NULL AND lease_expires_at IS NULL)
    )
);

CREATE TABLE newsletter_delivery_attempts (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    delivery_id BIGINT NOT NULL REFERENCES newsletter_deliveries(id) ON DELETE CASCADE,
    token BYTEA NOT NULL UNIQUE CHECK (octet_length(token) = 32),
    status TEXT NOT NULL CHECK (status IN ('sending', 'sent', 'failed', 'unknown', 'skipped')),
    email_log_id BIGINT REFERENCES email_log(id) ON DELETE SET NULL,
    error TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    CHECK ((status = 'sending' AND completed_at IS NULL) OR (status <> 'sending' AND completed_at IS NOT NULL))
);

CREATE TABLE newsletter_throttle (
    singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK (singleton),
    next_send_at TIMESTAMPTZ NOT NULL DEFAULT '-infinity'
);
INSERT INTO newsletter_throttle (singleton) VALUES (true);

CREATE INDEX newsletter_deliveries_pending ON newsletter_deliveries (campaign_id, id) WHERE status = 'pending';
CREATE INDEX newsletter_deliveries_lease ON newsletter_deliveries (lease_expires_at) WHERE status = 'sending';
CREATE INDEX newsletter_delivery_attempts_delivery ON newsletter_delivery_attempts (delivery_id, id);
CREATE UNIQUE INDEX newsletter_delivery_attempts_one_sending ON newsletter_delivery_attempts (delivery_id) WHERE status = 'sending';
