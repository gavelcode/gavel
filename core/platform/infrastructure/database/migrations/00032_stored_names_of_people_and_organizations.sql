-- +goose Up

WITH gap AS (
    SELECT '[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+' AS run
),
cleaned AS (
    SELECT u.id, c.final
    FROM iam_users AS u
    CROSS JOIN gap
    CROSS JOIN LATERAL (
        SELECT regexp_replace(regexp_replace(u.display_name, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS before_cut
    ) AS first_trim
    CROSS JOIN LATERAL (
        SELECT regexp_replace(left(first_trim.before_cut, 100),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS after_cut
    ) AS second_trim
    CROSS JOIN LATERAL (
        SELECT CASE WHEN second_trim.after_cut = '' THEN 'user' ELSE second_trim.after_cut END AS final
    ) AS c
)
UPDATE iam_users AS u
SET display_name = cleaned.final
FROM cleaned
WHERE cleaned.id = u.id AND cleaned.final <> u.display_name;

WITH gap AS (
    SELECT '[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+' AS run
),
cleaned AS (
    SELECT t.id, c.final
    FROM iam_tenants AS t
    CROSS JOIN gap
    CROSS JOIN LATERAL (
        SELECT regexp_replace(regexp_replace(t.display_name, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS before_cut
    ) AS first_trim
    CROSS JOIN LATERAL (
        SELECT regexp_replace(left(first_trim.before_cut, 100),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS after_cut
    ) AS second_trim
    CROSS JOIN LATERAL (
        SELECT CASE WHEN second_trim.after_cut = '' THEN t.slug ELSE second_trim.after_cut END AS final
    ) AS c
)
UPDATE iam_tenants AS t
SET display_name = cleaned.final
FROM cleaned
WHERE cleaned.id = t.id AND cleaned.final <> t.display_name;
