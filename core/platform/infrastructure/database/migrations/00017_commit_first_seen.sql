-- +goose Up

ALTER TABLE casefiles ADD COLUMN commit_seen_at TEXT;

UPDATE casefiles SET commit_seen_at = started_at;

ALTER TABLE casefiles ALTER COLUMN commit_seen_at SET NOT NULL;
