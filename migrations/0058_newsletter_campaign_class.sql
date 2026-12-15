-- +goose Up
-- Newsletter campaigns as CMS objects: every send gets one object of
-- this class mirroring status, email template and the frozen
-- recipient relations, so campaigns are manageable and inspectable
-- with the normal object tools (the queue tables stay the source of
-- truth for delivery state; the mirror is synced by the services).
INSERT INTO public.object_classes (name, definition, key, group_name)
SELECT 'NewsletterCampaign', '{
  "name": "NewsletterCampaign",
  "fields": [
    {"name": "campaign_id", "type": "number", "required": true, "title": "Kampagne-ID"},
    {"name": "status", "type": "select", "required": true, "options": ["queued", "running", "paused", "completed", "error"], "title": "Status"},
    {"name": "subject", "type": "input", "title": "Betreff"},
    {"name": "sender", "type": "input", "title": "Absender"},
    {"name": "email_document", "type": "relation", "title": "E-Mail-Vorlage", "allowed": ["document"], "allowed_document_types": ["email"]},
    {"name": "recipients", "type": "relations", "title": "Empfänger", "allowed": ["object"]},
    {"name": "recipient_count", "type": "number", "title": "Empfängeranzahl"},
    {"name": "sent_count", "type": "number", "title": "Versendet"},
    {"name": "failed_count", "type": "number", "title": "Fehlgeschlagen"}
  ]
}'::jsonb, 'newsletter_campaign', 'Newsletter'
WHERE NOT EXISTS (SELECT 1 FROM public.object_classes WHERE key = 'newsletter_campaign');

-- +goose Down
DELETE FROM public.object_classes WHERE key = 'newsletter_campaign';
