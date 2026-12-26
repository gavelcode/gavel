-- +goose Up

CREATE TABLE authentication_password_credentials (
    user_id         UUID PRIMARY KEY REFERENCES iam_users(id) ON DELETE CASCADE,
    password_hash   TEXT NOT NULL,
    must_change     BOOLEAN NOT NULL,
    changed_at      TIMESTAMPTZ NOT NULL,
    failed_attempts INTEGER NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    last_attempt_at TIMESTAMPTZ,
    version         BIGINT NOT NULL DEFAULT 1
);

INSERT INTO authentication_password_credentials (user_id, password_hash, must_change, changed_at)
SELECT id, password_hash, must_change_password, created_at FROM iam_users;

ALTER TABLE iam_users
    DROP COLUMN password_hash,
    DROP COLUMN must_change_password,
    DROP COLUMN last_login_at,
    ADD COLUMN version BIGINT NOT NULL DEFAULT 1;

ALTER TABLE iam_api_tokens ADD COLUMN version BIGINT NOT NULL DEFAULT 1;

ALTER TABLE iam_sessions
    DROP COLUMN user_agent,
    DROP COLUMN ip_address,
    DROP COLUMN last_seen_at;
