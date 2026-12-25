-- +goose Up

UPDATE projects
SET name = CASE
    WHEN btrim(regexp_replace(name, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'), ' ') = '' THEN key
    ELSE btrim(regexp_replace(name, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'), ' ')
END
WHERE name ~ '[\x01-\x1f\x7f-\x9f]';

DELETE FROM project_languages doomed
USING (
    SELECT stored.project_id,
           stored.language,
           stored.language ~ '[\x01-\x1f\x7f-\x9f]' AS touched,
           CASE WHEN stored.language ~ '[\x01-\x1f\x7f-\x9f]'
                THEN btrim(regexp_replace(stored.language, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'), ' ')
                ELSE stored.language
           END AS final
    FROM project_languages stored
) AS candidate
WHERE doomed.project_id = candidate.project_id
  AND doomed.language = candidate.language
  AND candidate.touched
  AND (
      candidate.final = ''
      OR EXISTS (
          SELECT 1
          FROM (
              SELECT other.project_id,
                     other.language,
                     other.language ~ '[\x01-\x1f\x7f-\x9f]' AS touched,
                     CASE WHEN other.language ~ '[\x01-\x1f\x7f-\x9f]'
                          THEN btrim(regexp_replace(other.language, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'), ' ')
                          ELSE other.language
                     END AS final
              FROM project_languages other
          ) AS rival
          WHERE rival.project_id = candidate.project_id
            AND rival.final = candidate.final
            AND rival.language <> candidate.language
            AND (NOT rival.touched OR rival.language < candidate.language)
      )
  );

UPDATE project_languages
SET language = btrim(regexp_replace(language, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'), ' ')
WHERE language ~ '[\x01-\x1f\x7f-\x9f]';
