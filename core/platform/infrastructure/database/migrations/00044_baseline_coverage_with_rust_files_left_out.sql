-- +goose Up

UPDATE project_baselines
SET coverage_percent = NULL, coverage_by_file = NULL
WHERE jsonb_path_exists(coverage_by_file, '$[*] ? (@.file_path like_regex "\\.rs$")');
