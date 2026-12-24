-- +goose Up

ALTER TABLE casefiles DROP CONSTRAINT casefiles_project_id_commit_sha_key;

CREATE INDEX idx_casefiles_project_commit_branch ON casefiles(project_id, commit_sha, branch);
