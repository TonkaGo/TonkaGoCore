-- +goose Up
ALTER TABLE thumbnail_configs
    ADD COLUMN pipeline_only BOOLEAN NOT NULL DEFAULT false;
