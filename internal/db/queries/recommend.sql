-- name: UnreadWorks :many
-- One copy of each work, in the given libraries, that the user has not started, finished or given
-- up, with what speaks for reading it. The libraries must already be checked as readable.
WITH shelved AS (
    SELECT DISTINCT ON (e.work_id) e.work_id, e.id AS edition_id, e.isbn13, e.title, e.authors, e.cover_id,
           e.series_id, e.series_position, i.id AS instance_id, i.library_id,
           min(coalesce(i.acquired_on::timestamptz, i.created_at)) OVER (PARTITION BY e.work_id) AS since
    FROM instances i JOIN editions e ON e.id = i.edition_id
    WHERE i.library_id = ANY(sqlc.arg('libraries')::uuid[]) AND i.deleted_at IS NULL
    ORDER BY e.work_id, i.created_at DESC, i.id
), liked AS (
    SELECT work_id FROM grades WHERE user_id = sqlc.arg('user_id') AND grade >= sqlc.arg('liked_grade')::int
), visible AS (
    SELECT id, name FROM labels
    WHERE owner_id = sqlc.arg('user_id') OR library_id = ANY(sqlc.arg('libraries')::uuid[])
), tagged AS (
    -- The labels of each work, its own or through its authors and series.
    SELECT DISTINCT e.work_id, k.label_id
    FROM editions e JOIN label_links k ON k.work_id = e.work_id OR k.series_id = e.series_id
         OR k.author_id IN (SELECT ea.author_id FROM edition_authors ea WHERE ea.edition_id = e.id)
    WHERE k.label_id IN (SELECT id FROM visible)
      AND (e.work_id IN (SELECT work_id FROM shelved) OR e.work_id IN (SELECT work_id FROM liked))
)
SELECT s.work_id, s.instance_id, s.library_id, s.title, s.authors, s.cover_id, s.since::timestamptz AS since,
       s.series_id, s.series_position,
       coalesce(sr.name, '')::text AS series_name,
       coalesce(r.status, '')::text AS status,
       -- The furthest volume of the series the user has read or is reading.
       coalesce((SELECT max(e2.series_position) FROM reading_states r2 JOIN editions e2 ON e2.work_id = r2.work_id
                 WHERE r2.user_id = sqlc.arg('user_id') AND r2.status IN ('reading', 'read')
                   AND e2.series_id = s.series_id), -1)::float8 AS reached,
       coalesce((SELECT a.name FROM edition_authors ea
                 JOIN edition_authors other ON other.author_id = ea.author_id
                 JOIN editions e2 ON e2.id = other.edition_id AND e2.work_id <> s.work_id
                 JOIN liked l ON l.work_id = e2.work_id
                 JOIN authors a ON a.id = ea.author_id
                 WHERE ea.edition_id = s.edition_id ORDER BY ea.position LIMIT 1), '')::text AS liked_author,
       coalesce((SELECT v.name FROM tagged t JOIN tagged o ON o.label_id = t.label_id AND o.work_id <> t.work_id
                 JOIN liked l ON l.work_id = o.work_id JOIN visible v ON v.id = t.label_id
                 WHERE t.work_id = s.work_id ORDER BY v.name, v.id LIMIT 1), '')::text AS liked_label,
       coalesce((SELECT li.name FROM list_items it JOIN lists li ON li.id = it.list_id
                 LEFT JOIN editions le ON le.id = it.edition_id
                 WHERE (li.owner_id = sqlc.arg('user_id') OR li.library_id = ANY(sqlc.arg('libraries')::uuid[]))
                   AND (le.work_id = s.work_id OR it.isbn13 = s.isbn13)
                 ORDER BY li.name, li.id LIMIT 1), '')::text AS list_name
FROM shelved s
LEFT JOIN series sr ON sr.id = s.series_id
LEFT JOIN reading_states r ON r.user_id = sqlc.arg('user_id') AND r.work_id = s.work_id
WHERE coalesce(r.status, '') NOT IN ('reading', 'read', 'abandoned')
ORDER BY s.title, s.work_id;
