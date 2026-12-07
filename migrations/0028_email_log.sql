-- Email log (ReferenceCMS-style): every mail send (test and real) is logged
-- with the result so the studio can show the history.

-- +goose Up
CREATE TABLE email_log (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document_id  BIGINT REFERENCES documents(id) ON DELETE SET NULL,
    subject      TEXT NOT NULL DEFAULT '',
    recipients   TEXT[] NOT NULL DEFAULT '{}',
    status       TEXT NOT NULL CHECK (status IN ('sent', 'error')),
    error        TEXT,
    sent_by      BIGINT REFERENCES users(id) ON DELETE SET NULL,
    sent_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX email_log_recent ON email_log (sent_at DESC);

-- +goose Down
DROP TABLE IF EXISTS email_log;
