-- +goose Up

ALTER TABLE project_baselines ADD COLUMN stands_for_run_started_at TIMESTAMPTZ;
