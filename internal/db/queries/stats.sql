-- Figures about the copies of one library. Authorization is decided in the library service.

-- name: StatsValues :many
-- The empty currency counts the copies without a price.
SELECT coalesce(currency, '')::text AS currency, coalesce(sum(price_cents), 0)::bigint AS cents, count(*) AS copies
FROM instances WHERE library_id = $1 AND deleted_at IS NULL GROUP BY 1 ORDER BY 1;

-- name: StatsAuthors :many
SELECT a.id, a.name, count(DISTINCT i.id) AS copies
FROM instances i JOIN edition_authors ea ON ea.edition_id = i.edition_id JOIN authors a ON a.id = ea.author_id
WHERE i.library_id = $1 AND i.deleted_at IS NULL
GROUP BY a.id, a.name ORDER BY copies DESC, lower(a.name), a.id LIMIT sqlc.arg('max_rows');

-- name: StatsSeries :many
SELECT s.id, s.name, count(*) AS copies
FROM instances i JOIN editions e ON e.id = i.edition_id JOIN series s ON s.id = e.series_id
WHERE i.library_id = $1 AND i.deleted_at IS NULL
GROUP BY s.id, s.name ORDER BY copies DESC, lower(s.name), s.id LIMIT sqlc.arg('max_rows');

-- name: StatsPublishers :many
SELECT e.publisher AS name, count(*) AS copies
FROM instances i JOIN editions e ON e.id = i.edition_id
WHERE i.library_id = $1 AND i.deleted_at IS NULL AND e.publisher <> ''
GROUP BY e.publisher ORDER BY copies DESC, lower(e.publisher) LIMIT sqlc.arg('max_rows');

-- name: StatsFormats :many
SELECT format AS name, count(*) AS copies
FROM instances WHERE library_id = $1 AND deleted_at IS NULL AND format <> ''
GROUP BY format ORDER BY copies DESC, format;

-- name: StatsLabels :many
-- The library's labels and the caller's own. A label covers a book as it does when filtering:
-- through its work, one of its authors or its series.
SELECT l.id, l.name, count(*) AS copies
FROM labels l
JOIN instances i ON i.library_id = sqlc.arg('library_id') AND i.deleted_at IS NULL
JOIN editions e ON e.id = i.edition_id
WHERE (l.library_id = sqlc.arg('library_id') OR l.owner_id = sqlc.arg('user_id')::uuid)
  AND EXISTS (SELECT 1 FROM label_links k WHERE k.label_id = l.id
      AND (k.work_id = e.work_id OR k.series_id = e.series_id
           OR k.author_id IN (SELECT ea.author_id FROM edition_authors ea WHERE ea.edition_id = e.id)))
GROUP BY l.id, l.name ORDER BY copies DESC, lower(l.name), l.id LIMIT sqlc.arg('max_rows');
