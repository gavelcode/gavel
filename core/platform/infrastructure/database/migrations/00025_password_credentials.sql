-- +goose Up

CREATE TABLE authentication_password_credentials (
    user_id         UUID PRIMARY KEY REFERENCES iam_users(id) ON DELETE CASCADE,
    password_hash   TEXT NOT NULL,
    must_change     BOOLEAN NOT NULL,
    changed_at      TIMESTAMPTZ NOT NULL,
    failed_attempts INTEGER NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    last_failure_at TIMESTAMPTZ,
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
    DROP COLUMN last_seen_at,
    ADD COLUMN password_set_at TIMESTAMPTZ;

UPDATE iam_sessions AS s
SET password_set_at = c.changed_at
FROM authentication_password_credentials AS c
WHERE c.user_id = s.user_id;

ALTER TABLE iam_sessions ALTER COLUMN password_set_at SET NOT NULL;

WITH gap AS (
    SELECT '[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+' AS run
),
cleaned AS (
    SELECT t.id, c.final
    FROM iam_api_tokens AS t
    CROSS JOIN gap
    CROSS JOIN LATERAL (
        SELECT regexp_replace(regexp_replace(t.name, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS before_cut
    ) AS first_trim
    CROSS JOIN LATERAL (
        SELECT regexp_replace(left(first_trim.before_cut, 100),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS after_cut
    ) AS second_trim
    CROSS JOIN LATERAL (
        SELECT CASE WHEN second_trim.after_cut = '' THEN 'token' ELSE second_trim.after_cut END AS final
    ) AS c
)
UPDATE iam_api_tokens AS t
SET name = cleaned.final
FROM cleaned
WHERE cleaned.id = t.id AND cleaned.final <> t.name;
