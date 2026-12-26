-- +goose Up

UPDATE projects
SET default_branch = CASE
    WHEN cleaned.value = ''
         OR cleaned.value IN ('HEAD', '@')
         OR cleaned.value ~ '[\x01-\x20\x7f~^:?*\[\\]|\.\.|@\{|//|/\.|\.lock(/|$)|[/.]$|^[-/.]'
    THEN 'main'
    ELSE cleaned.value
END
FROM (
    SELECT id,
           regexp_replace(
               default_branch,
               '[\x01-\x1f\x7f-\x9f\u00ad\u0600-\u0605\u061c\u06dd\u070f\u0890\u0891\u08e2\u180e\u200b-\u200f\u2028\u2029\u202a-\u202e\u2060-\u2064\u2066-\u206f\ue000-\uf8ff\ufeff\ufff9-\ufffb\U000110bd\U000110cd\U00013430-\U0001343f\U0001bca0-\U0001bca3\U0001d173-\U0001d17a\U000e0001\U000e0020-\U000e007f\U000f0000-\U000ffffd\U00100000-\U0010fffd]+',
               '',
               'g'
           ) AS value
    FROM projects
) AS cleaned
WHERE projects.id = cleaned.id
  AND projects.default_branch <> cleaned.value;
