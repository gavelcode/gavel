-- +goose Up
UPDATE casefiles
SET started_at = to_char(started_at::timestamptz AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
WHERE length(started_at) <> 27;

UPDATE casefiles
SET commit_seen_at = to_char(commit_seen_at::timestamptz AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
WHERE length(commit_seen_at) <> 27;

UPDATE casefiles
SET created_at = to_char(created_at::timestamptz AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
WHERE length(created_at) <> 27;

ALTER TABLE casefiles
    ALTER COLUMN created_at SET DEFAULT (to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'));
