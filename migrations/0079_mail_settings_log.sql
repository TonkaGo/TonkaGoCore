-- +goose Up
-- E-mail documents: copy addresses next to the recipient.
ALTER TABLE public.documents
    ADD COLUMN email_cc text NOT NULL DEFAULT '',
    ADD COLUMN email_bcc text NOT NULL DEFAULT '';

-- Default sender of a site ('' = TONKAGO_SMTP_FROM).
ALTER TABLE public.sites ADD COLUMN mail_from text NOT NULL DEFAULT '';

-- Mail log: full envelope, the parameters handed to the template and the
-- HTML that was sent (secrets and one-time links are masked before the
-- insert, see internal/service/mail_log.go).
ALTER TABLE public.email_log
    ADD COLUMN sender text NOT NULL DEFAULT '',
    ADD COLUMN reply_to text[] NOT NULL DEFAULT '{}'::text[],
    ADD COLUMN cc text[] NOT NULL DEFAULT '{}'::text[],
    ADD COLUMN bcc text[] NOT NULL DEFAULT '{}'::text[],
    ADD COLUMN params jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN attachments jsonb NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN html text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE public.email_log
    DROP COLUMN html,
    DROP COLUMN attachments,
    DROP COLUMN params,
    DROP COLUMN bcc,
    DROP COLUMN cc,
    DROP COLUMN reply_to,
    DROP COLUMN sender;
ALTER TABLE public.sites DROP COLUMN mail_from;
ALTER TABLE public.documents DROP COLUMN email_bcc, DROP COLUMN email_cc;
