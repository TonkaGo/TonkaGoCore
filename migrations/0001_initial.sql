-- Users, roles and permissions (`ARCHITECTURE.md` §5.1).
-- Forward-only migration: never edit after it has been applied.

-- +goose Up

CREATE TABLE users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name  TEXT NOT NULL,
    language      TEXT NOT NULL DEFAULT 'de',
    is_admin      BOOLEAN NOT NULL DEFAULT FALSE,
    active        BOOLEAN NOT NULL DEFAULT TRUE,
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE roles (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE,
    description TEXT
);

CREATE TABLE user_roles (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE role_permissions (
    role_id    BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission TEXT   NOT NULL,
    PRIMARY KEY (role_id, permission)
);

CREATE TABLE role_workspaces (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    role_id      BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    element_type TEXT   NOT NULL CHECK (element_type IN ('document', 'asset', 'object')),
    path_prefix  TEXT   NOT NULL CHECK (path_prefix LIKE '/%'),
    can_list     BOOLEAN NOT NULL DEFAULT FALSE,
    can_view     BOOLEAN NOT NULL DEFAULT FALSE,
    can_create   BOOLEAN NOT NULL DEFAULT FALSE,
    can_save     BOOLEAN NOT NULL DEFAULT FALSE,
    can_publish  BOOLEAN NOT NULL DEFAULT FALSE,
    can_rename   BOOLEAN NOT NULL DEFAULT FALSE,
    can_delete   BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (role_id, element_type, path_prefix)
);

CREATE INDEX role_workspaces_lookup
    ON role_workspaces (role_id, element_type, path_prefix text_pattern_ops);
