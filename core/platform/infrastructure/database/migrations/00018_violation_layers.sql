-- +goose Up

ALTER TABLE architecture_violations ADD COLUMN source_layer TEXT NOT NULL DEFAULT '';
ALTER TABLE architecture_violations ADD COLUMN target_layer TEXT NOT NULL DEFAULT '';
