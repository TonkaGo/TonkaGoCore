-- name: CreateNewsletterCampaign :one
INSERT INTO newsletter_campaigns (site_id, document_id, created_by, status)
SELECT document.site_id, document.id, sqlc.narg(created_by), 'draft'
FROM documents AS document
WHERE document.id = sqlc.arg(document_id) AND document.site_id = sqlc.arg(site_id)
  AND document.type = 'email' AND document.published = true
RETURNING *;

-- name: AddNewsletterDelivery :one
INSERT INTO newsletter_deliveries (
    campaign_id, consent_id, object_id, recipient, sender, reply_to, subject, html_body, unsubscribe_placeholder, status
)
SELECT campaign.id, consent.id, sqlc.arg(object_id), consent.email,
       sqlc.arg(sender), sqlc.arg(reply_to), sqlc.arg(subject), sqlc.arg(html_body), sqlc.arg(unsubscribe_placeholder), 'pending'
FROM newsletter_campaigns AS campaign
JOIN newsletter_consents AS consent ON consent.site_id = campaign.site_id
WHERE campaign.id = sqlc.arg(campaign_id) AND campaign.status = 'draft'
  AND consent.id = sqlc.arg(consent_id) AND consent.status = 'confirmed'
  AND consent.email = sqlc.arg(recipient)
RETURNING *;

-- name: StartNewsletterCampaign :execrows
UPDATE newsletter_campaigns SET status = 'running', updated_at = now()
WHERE newsletter_campaigns.id = sqlc.arg(id) AND newsletter_campaigns.status = 'draft'
  AND EXISTS (SELECT 1 FROM newsletter_deliveries WHERE campaign_id = newsletter_campaigns.id);

-- name: LockNewsletterThrottle :one
SELECT singleton FROM newsletter_throttle WHERE singleton = true FOR UPDATE;

-- name: NextNewsletterDelivery :one
SELECT delivery.* FROM newsletter_deliveries AS delivery
JOIN newsletter_campaigns AS campaign ON campaign.id = delivery.campaign_id
WHERE campaign.status = 'running' AND delivery.status = 'pending'
  AND NOT EXISTS (
      SELECT 1 FROM newsletter_deliveries AS current_delivery
      WHERE current_delivery.campaign_id = campaign.id AND current_delivery.status = 'sending'
  )
ORDER BY delivery.id
FOR UPDATE OF delivery SKIP LOCKED
LIMIT 1;

-- name: LockRunningNewsletterCampaign :one
SELECT * FROM newsletter_campaigns
WHERE id = sqlc.arg(id) AND status = 'running'
FOR UPDATE;

-- name: PrepareNewsletterUnsubscribe :execrows
INSERT INTO newsletter_unsubscribe_tokens (digest, consent_id)
SELECT sqlc.arg(digest), consent.id
FROM newsletter_deliveries AS delivery
JOIN newsletter_consents AS consent ON consent.id = delivery.consent_id
JOIN objects AS object ON object.id = delivery.object_id
WHERE delivery.id = sqlc.arg(id) AND delivery.status = 'sending'
  AND delivery.attempt_token = sqlc.arg(token)
  AND consent.status = 'confirmed' AND consent.email = delivery.recipient
  AND object.type = 'object';

-- name: LockNewsletterCampaign :one
SELECT * FROM newsletter_campaigns WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ReserveNewsletterSendSlot :one
UPDATE newsletter_throttle
SET next_send_at = now() + make_interval(secs => 3600.0 / sqlc.arg(hourly_limit)::float8)
WHERE singleton = true AND next_send_at <= now()
RETURNING next_send_at;

-- name: ClaimNewsletterDelivery :one
WITH delivery AS (
    UPDATE newsletter_deliveries SET
        status = 'sending', attempt_token = sqlc.arg(token),
        lease_expires_at = now() + make_interval(secs => sqlc.arg(lease_seconds)::int),
        updated_at = now()
    WHERE newsletter_deliveries.id = sqlc.arg(id) AND newsletter_deliveries.status = 'pending'
    RETURNING *
), attempt AS (
    INSERT INTO newsletter_delivery_attempts (delivery_id, token, status)
    SELECT id, sqlc.arg(token), 'sending' FROM delivery
    RETURNING id
)
SELECT delivery.* FROM delivery, attempt;

-- name: LockNewsletterDeliveryAttempt :one
SELECT * FROM newsletter_deliveries
WHERE newsletter_deliveries.id = sqlc.arg(id) AND newsletter_deliveries.status = 'sending' AND newsletter_deliveries.attempt_token = sqlc.arg(token)
FOR UPDATE;

-- name: LockNewsletterDelivery :one
SELECT * FROM newsletter_deliveries WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: FinishNewsletterDelivery :one
WITH delivery AS (
    UPDATE newsletter_deliveries SET
        status = sqlc.arg(status), attempt_token = NULL, lease_expires_at = NULL, updated_at = now()
    WHERE newsletter_deliveries.id = sqlc.arg(id) AND newsletter_deliveries.status = 'sending'
      AND newsletter_deliveries.attempt_token = sqlc.arg(token)
    RETURNING *
), attempt AS (
    UPDATE newsletter_delivery_attempts SET
        status = sqlc.arg(status), email_log_id = sqlc.narg(email_log_id),
        error = sqlc.arg(error), completed_at = now()
    WHERE delivery_id = sqlc.arg(id) AND token = sqlc.arg(token) AND status = 'sending'
      AND EXISTS (SELECT 1 FROM delivery)
    RETURNING id
)
SELECT delivery.* FROM delivery, attempt;

-- name: PauseNewsletterCampaign :execrows
UPDATE newsletter_campaigns SET status = 'paused', pause_reason = sqlc.arg(reason), updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'running';

-- name: ResumeNewsletterCampaign :execrows
UPDATE newsletter_campaigns SET status = 'running', pause_reason = '', updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'paused';

-- name: CompleteNewsletterCampaign :execrows
UPDATE newsletter_campaigns SET status = 'completed', updated_at = now()
WHERE newsletter_campaigns.id = sqlc.arg(id) AND newsletter_campaigns.status = 'running'
  AND NOT EXISTS (
      SELECT 1 FROM newsletter_deliveries
      WHERE campaign_id = newsletter_campaigns.id AND status IN ('pending', 'sending')
  );

-- name: RetryNewsletterDelivery :execrows
UPDATE newsletter_deliveries AS delivery
SET status = 'pending', updated_at = now()
FROM newsletter_campaigns AS campaign
WHERE delivery.id = sqlc.arg(id) AND campaign.id = delivery.campaign_id
  AND campaign.status IN ('paused', 'completed') AND delivery.status IN ('failed', 'unknown');

-- name: ReopenCompletedNewsletterCampaign :execrows
UPDATE newsletter_campaigns SET status = 'paused', pause_reason = 'explicit retry', updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'completed';

-- name: ExpireNewsletterDeliveries :many
WITH expired AS (
    UPDATE newsletter_deliveries SET
        status = 'unknown', attempt_token = NULL, lease_expires_at = NULL, updated_at = now()
    WHERE status = 'sending' AND lease_expires_at <= now()
    RETURNING id, campaign_id
), attempts AS (
    UPDATE newsletter_delivery_attempts SET
        status = 'unknown', error = 'send interrupted', completed_at = now()
    WHERE status = 'sending' AND delivery_id IN (SELECT id FROM expired)
    RETURNING delivery_id
), paused AS (
    UPDATE newsletter_campaigns SET status = 'paused', pause_reason = 'send interrupted', updated_at = now()
    WHERE status = 'running' AND id IN (SELECT campaign_id FROM expired)
    RETURNING id
)
SELECT expired.id, expired.campaign_id FROM expired
JOIN attempts ON attempts.delivery_id = expired.id;

-- name: GetNewsletterCampaign :one
SELECT * FROM newsletter_campaigns WHERE id = sqlc.arg(id);

-- name: ListNewsletterCampaignsForDocument :many
SELECT * FROM newsletter_campaigns
WHERE document_id = sqlc.arg(document_id)
ORDER BY id DESC;

-- name: ListNewsletterDeliveryDetails :many
SELECT delivery.id, delivery.object_id, delivery.recipient, delivery.status,
       object.path AS object_path, class.key AS class_key, class.name AS class_name
FROM newsletter_deliveries AS delivery
LEFT JOIN objects AS object ON object.id = delivery.object_id AND object.type = 'object'
LEFT JOIN object_classes AS class ON class.id = object.class_id
WHERE delivery.campaign_id = sqlc.arg(campaign_id)
ORDER BY delivery.id;

-- name: ListNewsletterCampaignAttempts :many
SELECT attempt.id, attempt.delivery_id, attempt.status, attempt.email_log_id,
       attempt.error, attempt.started_at, attempt.completed_at
FROM newsletter_delivery_attempts AS attempt
JOIN newsletter_deliveries AS delivery ON delivery.id = attempt.delivery_id
WHERE delivery.campaign_id = sqlc.arg(campaign_id)
ORDER BY attempt.id;
