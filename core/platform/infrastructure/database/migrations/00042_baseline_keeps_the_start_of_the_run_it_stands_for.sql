-- +goose Up
ALTER TABLE project_baselines ADD COLUMN stands_for_started_at TIMESTAMPTZ;
