-- +goose Up

ALTER TABLE new_code_coverage_data ADD COLUMN unmeasured_files JSONB;
