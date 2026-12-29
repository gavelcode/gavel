-- +goose Up
UPDATE casefiles
SET started_at = replace(started_at, 'Z', '.000000Z')
WHERE started_at ~ '^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$';

UPDATE casefiles
SET commit_seen_at = replace(commit_seen_at, 'Z', '.000000Z')
WHERE commit_seen_at ~ '^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$';

UPDATE casefiles
SET created_at = replace(created_at, 'Z', '.000000Z')
WHERE created_at ~ '^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$';

ALTER TABLE casefiles
    ALTER COLUMN created_at SET DEFAULT (to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'));
