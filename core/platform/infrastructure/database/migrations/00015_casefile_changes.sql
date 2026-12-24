-- +goose Up

ALTER TABLE casefiles ADD COLUMN compared BOOLEAN NOT NULL DEFAULT false;

UPDATE casefiles SET compared = true WHERE verdict_outcome IS NOT NULL AND NOT is_fresh_evaluation;
