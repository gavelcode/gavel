-- +goose Up

UPDATE findings SET status = 'not_compared'
WHERE casefile_id IN (SELECT id FROM casefiles WHERE is_fresh_evaluation OR verdict_outcome IS NULL OR verdict_outcome = '');
