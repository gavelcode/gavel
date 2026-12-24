-- +goose Up

ALTER TABLE coverage_data ADD COLUMN untested_files JSONB;

UPDATE project_baselines SET coverage_percent = NULL, coverage_by_file = NULL;
