-- name: GetDiscovery :one
SELECT * FROM discoveries WHERE user_id = $1;

-- name: SetDiscoveryConsent :exec
INSERT INTO discoveries (user_id, llm_host) VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE SET llm_host = excluded.llm_host;

-- name: CountDiscovery :execrows
-- Takes one of the day's searches. No row changes when none is left.
INSERT INTO discoveries AS d (user_id, asked) VALUES (sqlc.arg('user_id'), 1)
ON CONFLICT (user_id) DO UPDATE SET
    asked = CASE WHEN d.asked_on = current_date THEN d.asked + 1 ELSE 1 END, asked_on = current_date
WHERE d.asked_on <> current_date OR d.asked < sqlc.arg('daily')::int;

-- name: SaveDiscovery :exec
UPDATE discoveries SET result = $2, updated_at = now() WHERE user_id = $1;

-- name: ReadingCatalogue :many
-- One line per work of the given libraries, with the caller's status and grade. This is what a
-- language model may be told, plus the identifiers that stay here. The libraries must already be
-- checked as readable.
WITH shelved AS (
    SELECT DISTINCT ON (e.work_id) e.work_id, e.title, e.authors, e.cover_id, e.series_name, e.series_position,
           i.id AS instance_id, i.library_id
    FROM instances i JOIN editions e ON e.id = i.edition_id
    WHERE i.library_id = ANY(sqlc.arg('libraries')::uuid[]) AND i.deleted_at IS NULL
    ORDER BY e.work_id, i.created_at DESC, i.id
)
SELECT s.work_id, s.instance_id, s.library_id, s.title, s.authors, s.cover_id, s.series_name, s.series_position,
       coalesce(r.status, '')::text AS status, coalesce(g.grade, 0)::int AS grade
FROM shelved s
LEFT JOIN reading_states r ON r.user_id = sqlc.arg('user_id') AND r.work_id = s.work_id
LEFT JOIN grades g ON g.user_id = sqlc.arg('user_id') AND g.work_id = s.work_id
ORDER BY g.grade DESC NULLS LAST, (r.status IS NULL), r.updated_at DESC, s.title, s.work_id
LIMIT sqlc.arg('max')::int;

-- name: LikedAuthors :many
-- The authors the user grades highest.
SELECT a.name
FROM grades g JOIN editions e ON e.work_id = g.work_id
JOIN edition_authors ea ON ea.edition_id = e.id JOIN authors a ON a.id = ea.author_id
WHERE g.user_id = sqlc.arg('user_id') AND g.grade >= sqlc.arg('liked_grade')::int
GROUP BY a.id, a.name
ORDER BY max(g.grade) DESC, count(DISTINCT g.work_id) DESC, a.name
LIMIT sqlc.arg('max')::int;

-- name: KnownBooks :many
-- Which candidates (positions from 0) the user already has: on a shelf of the libraries, or on
-- one of their lists. An empty ISBN matches nothing.
SELECT (x.i - 1)::int AS index
FROM unnest(sqlc.arg('titles')::text[]) WITH ORDINALITY x(title, i)
CROSS JOIN LATERAL (SELECT nullif((sqlc.arg('isbns')::text[])[x.i], '') AS isbn) n
WHERE EXISTS (SELECT 1 FROM instances c JOIN editions e ON e.id = c.edition_id
              WHERE c.library_id = ANY(sqlc.arg('libraries')::uuid[]) AND c.deleted_at IS NULL
                AND (name_key(e.title) = name_key(x.title) OR e.isbn13 = n.isbn))
   OR EXISTS (SELECT 1 FROM list_items it JOIN lists l ON l.id = it.list_id
              WHERE (l.owner_id = sqlc.arg('user_id') OR l.library_id = ANY(sqlc.arg('libraries')::uuid[]))
                AND (name_key(it.title) = name_key(x.title) OR it.isbn13 = n.isbn));
