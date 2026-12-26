-- +goose Up

ALTER TABLE projects ADD COLUMN former_default_branches JSONB NOT NULL DEFAULT '[]';
