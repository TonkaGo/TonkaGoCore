-- +goose Up
ALTER TABLE thumbnail_configs
    ADD COLUMN group_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN description TEXT NOT NULL DEFAULT '';
