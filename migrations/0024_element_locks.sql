-- Element locks (ReferenceCMS-style edit lock): one advisory lock per
-- element, held by the user editing it. Locks expire (TTL), release on
-- unmount and are removed with the element.

-- +goose Up
CREATE TABLE element_locks (
    element_kind TEXT NOT NULL CHECK (element_kind IN ('document', 'asset', 'object')),
    element_id   BIGINT NOT NULL,
    user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    locked_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (element_kind, element_id)
);

-- +goose Down
DROP TABLE IF EXISTS element_locks;
