-- +goose Up
ALTER TABLE casefiles ADD COLUMN not_looked_at JSONB;
