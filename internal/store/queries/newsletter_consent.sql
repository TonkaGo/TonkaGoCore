-- name: RequestNewsletterConsent :one
WITH consent AS (
    INSERT INTO newsletter_consents (
        site_id, email, status, consent_text, confirmation_digest, confirmation_expires_at
    ) VALUES (
        sqlc.arg(site_id), sqlc.arg(email), 'pending', sqlc.arg(consent_text),
        sqlc.arg(digest), now() + make_interval(secs => sqlc.arg(lifetime_seconds)::int)
    )
    ON CONFLICT (site_id, email) DO UPDATE SET
        status = 'pending',
        consent_text = EXCLUDED.consent_text,
        confirmation_digest = EXCLUDED.confirmation_digest,
        confirmation_expires_at = EXCLUDED.confirmation_expires_at,
        confirmed_at = NULL,
        updated_at = now()
    WHERE newsletter_consents.status <> 'confirmed'
      -- cooldown: at most one confirmation mail per address and site
      -- every 15 minutes, whatever the client address
      AND newsletter_consents.updated_at < now() - interval '15 minutes'
    RETURNING *
), cleanup AS (
    DELETE FROM newsletter_unsubscribe_tokens WHERE consent_id IN (SELECT id FROM consent) RETURNING consent_id
), event AS (
    INSERT INTO newsletter_consent_events (consent_id, event, consent_text)
    SELECT id, 'requested', consent_text FROM consent
    RETURNING id
)
SELECT consent.* FROM consent, event;

-- name: ConfirmNewsletterConsent :one
WITH consent AS (
    UPDATE newsletter_consents SET
        status = 'confirmed', confirmation_digest = NULL,
        confirmation_expires_at = NULL, confirmed_at = now(), updated_at = now()
    WHERE confirmation_digest = sqlc.arg(digest)
      AND status = 'pending' AND confirmation_expires_at > now()
    RETURNING *
), cleanup AS (
    DELETE FROM newsletter_unsubscribe_tokens WHERE consent_id IN (SELECT id FROM consent) RETURNING consent_id
), event AS (
    INSERT INTO newsletter_consent_events (consent_id, event, consent_text)
    SELECT id, 'confirmed', consent_text FROM consent
    RETURNING id
)
SELECT consent.* FROM consent, event;

-- name: CreateNewsletterUnsubscribeToken :execrows
INSERT INTO newsletter_unsubscribe_tokens (digest, consent_id)
SELECT sqlc.arg(digest), id FROM newsletter_consents
WHERE id = sqlc.arg(consent_id) AND status = 'confirmed';

-- name: UnsubscribeNewsletter :one
WITH consent AS (
    UPDATE newsletter_consents SET
        status = 'unsubscribed', confirmation_digest = NULL,
        confirmation_expires_at = NULL, updated_at = now()
    WHERE id = (SELECT consent_id FROM newsletter_unsubscribe_tokens WHERE newsletter_unsubscribe_tokens.digest = sqlc.arg(token_digest))
      AND status <> 'unsubscribed'
    RETURNING *
), cleanup AS (
    DELETE FROM newsletter_unsubscribe_tokens WHERE consent_id IN (SELECT id FROM consent) RETURNING consent_id
), event AS (
    INSERT INTO newsletter_consent_events (consent_id, event, consent_text)
    SELECT id, 'unsubscribed', consent_text FROM consent
    RETURNING id
)
SELECT consent.* FROM consent, event;

-- name: GetNewsletterConsent :one
SELECT * FROM newsletter_consents WHERE site_id = sqlc.arg(site_id) AND email = sqlc.arg(email);
