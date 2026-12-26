-- Labels (ADR 0034). Authorization is decided in the labels service.

-- name: ListLabels :many
SELECT * FROM labels
WHERE owner_id = sqlc.arg('user_id')::uuid OR library_id = ANY(sqlc.arg('libraries')::uuid[])
ORDER BY lower(name COLLATE pg_c_utf8), id;

-- name: GetLabel :one
SELECT * FROM labels WHERE id = $1;

-- name: CleanLabelName :one
SELECT clean_name(sqlc.arg('name')::text)::text AS name;

-- name: CountLabels :one
SELECT count(*) FROM labels
WHERE library_id = sqlc.narg('library_id') OR owner_id = sqlc.narg('owner_id');

-- name: CreateLabel :one
INSERT INTO labels (library_id, owner_id, name, color)
VALUES (sqlc.narg('library_id'), sqlc.narg('owner_id'), sqlc.arg('name'), sqlc.arg('color'))
RETURNING *;

-- name: FindLabel :one
SELECT * FROM labels
WHERE (library_id = sqlc.narg('library_id') OR owner_id = sqlc.narg('owner_id'))
  AND lower(name COLLATE pg_c_utf8) = lower(sqlc.arg('name')::text COLLATE pg_c_utf8);

-- name: UpdateLabel :exec
UPDATE labels SET name = $2, color = $3 WHERE id = $1;

-- name: DeleteLabel :exec
DELETE FROM labels WHERE id = $1;

-- name: LabelTargetVisible :one
-- Whether something is one of these libraries' (a book, author or series through a copy), or the
-- user's own list.
SELECT CASE sqlc.arg('kind')::text
    WHEN 'works' THEN EXISTS (SELECT 1 FROM editions e JOIN instances i ON i.edition_id = e.id
        WHERE e.work_id = sqlc.arg('target')::uuid AND i.deleted_at IS NULL AND i.library_id = ANY(sqlc.arg('libraries')::uuid[]))
    WHEN 'authors' THEN EXISTS (SELECT 1 FROM edition_authors ea JOIN instances i ON i.edition_id = ea.edition_id
        WHERE ea.author_id = sqlc.arg('target')::uuid AND i.deleted_at IS NULL AND i.library_id = ANY(sqlc.arg('libraries')::uuid[]))
    WHEN 'series' THEN EXISTS (SELECT 1 FROM editions e JOIN instances i ON i.edition_id = e.id
        WHERE e.series_id = sqlc.arg('target')::uuid AND i.deleted_at IS NULL AND i.library_id = ANY(sqlc.arg('libraries')::uuid[]))
    WHEN 'places' THEN EXISTS (SELECT 1 FROM places p
        WHERE p.id = sqlc.arg('target')::uuid AND p.library_id = ANY(sqlc.arg('libraries')::uuid[]))
    WHEN 'lists' THEN EXISTS (SELECT 1 FROM lists l
        WHERE l.id = sqlc.arg('target')::uuid AND (l.library_id = ANY(sqlc.arg('libraries')::uuid[]) OR l.owner_id = sqlc.narg('user_id')::uuid))
    ELSE false
END::boolean AS visible;

-- name: CountLinks :one
SELECT count(*) FROM label_links k JOIN labels l ON l.id = k.label_id
WHERE l.library_id = sqlc.narg('library_id') OR l.owner_id = sqlc.narg('owner_id');

-- name: LinkExists :one
SELECT EXISTS (SELECT 1 FROM label_links
    WHERE label_id = sqlc.arg('label_id')
      AND ((sqlc.arg('kind')::text = 'works' AND work_id = sqlc.arg('target')::uuid)
        OR (sqlc.arg('kind')::text = 'authors' AND author_id = sqlc.arg('target')::uuid)
        OR (sqlc.arg('kind')::text = 'series' AND series_id = sqlc.arg('target')::uuid)
        OR (sqlc.arg('kind')::text = 'places' AND place_id = sqlc.arg('target')::uuid)
        OR (sqlc.arg('kind')::text = 'lists' AND list_id = sqlc.arg('target')::uuid)));

-- name: LinkLabel :execrows
INSERT INTO label_links (label_id, work_id, author_id, series_id, place_id, list_id)
SELECT sqlc.arg('label_id')::uuid,
    CASE WHEN sqlc.arg('kind')::text = 'works' THEN sqlc.arg('target')::uuid END,
    CASE WHEN sqlc.arg('kind')::text = 'authors' THEN sqlc.arg('target')::uuid END,
    CASE WHEN sqlc.arg('kind')::text = 'series' THEN sqlc.arg('target')::uuid END,
    CASE WHEN sqlc.arg('kind')::text = 'places' THEN sqlc.arg('target')::uuid END,
    CASE WHEN sqlc.arg('kind')::text = 'lists' THEN sqlc.arg('target')::uuid END
ON CONFLICT DO NOTHING;

-- name: UnlinkLabel :exec
-- The kind decides the permission needed, so it must also decide which link goes.
DELETE FROM label_links
WHERE label_id = sqlc.arg('label_id')
  AND ((sqlc.arg('kind')::text = 'works' AND work_id = sqlc.arg('target')::uuid)
    OR (sqlc.arg('kind')::text = 'authors' AND author_id = sqlc.arg('target')::uuid)
    OR (sqlc.arg('kind')::text = 'series' AND series_id = sqlc.arg('target')::uuid)
    OR (sqlc.arg('kind')::text = 'places' AND place_id = sqlc.arg('target')::uuid)
    OR (sqlc.arg('kind')::text = 'lists' AND list_id = sqlc.arg('target')::uuid));

-- name: LabelsOn :many
SELECT l.* FROM labels l JOIN label_links k ON k.label_id = l.id
WHERE ((sqlc.arg('kind')::text = 'works' AND k.work_id = sqlc.arg('target')::uuid)
    OR (sqlc.arg('kind')::text = 'authors' AND k.author_id = sqlc.arg('target')::uuid)
    OR (sqlc.arg('kind')::text = 'series' AND k.series_id = sqlc.arg('target')::uuid)
    OR (sqlc.arg('kind')::text = 'places' AND k.place_id = sqlc.arg('target')::uuid)
    OR (sqlc.arg('kind')::text = 'lists' AND k.list_id = sqlc.arg('target')::uuid))
  AND (l.owner_id = sqlc.arg('user_id')::uuid OR l.library_id = ANY(sqlc.arg('libraries')::uuid[]))
ORDER BY lower(l.name COLLATE pg_c_utf8), l.id;

-- name: ExportLibraryLabels :many
SELECT * FROM labels WHERE library_id = $1 ORDER BY name, id;

-- name: ExportPrivateLabels :many
SELECT * FROM labels WHERE owner_id = $1 ORDER BY name, id;

-- name: ExportLabelLinks :many
-- Each link by ids, with the name of an author or series only while these libraries hold a book
-- of theirs. Books are described once each, by ExportLabelledBooks.
SELECT k.label_id, k.work_id, k.place_id, k.list_id,
       coalesce(a.name, '')::text AS author_name, coalesce(s.name, '')::text AS series_name
FROM label_links k
JOIN labels l ON l.id = k.label_id
LEFT JOIN authors a ON a.id = k.author_id AND EXISTS (SELECT 1 FROM edition_authors ea
    JOIN instances i ON i.edition_id = ea.edition_id
    WHERE ea.author_id = a.id AND i.deleted_at IS NULL AND i.library_id = ANY(sqlc.arg('libraries')::uuid[]))
LEFT JOIN series s ON s.id = k.series_id AND EXISTS (SELECT 1 FROM editions e
    JOIN instances i ON i.edition_id = e.id
    WHERE e.series_id = s.id AND i.deleted_at IS NULL AND i.library_id = ANY(sqlc.arg('libraries')::uuid[]))
WHERE l.library_id = sqlc.narg('library_id') OR l.owner_id = sqlc.narg('owner_id')
ORDER BY k.label_id, k.id;

-- name: ExportLabelledBooks :many
-- The labelled books these libraries hold, each named by one of the editions they have.
SELECT DISTINCT ON (e.work_id) e.work_id, e.isbn13, e.title, e.authors
FROM label_links k
JOIN labels l ON l.id = k.label_id
JOIN editions e ON e.work_id = k.work_id
JOIN instances i ON i.edition_id = e.id AND i.deleted_at IS NULL
    AND i.library_id = ANY(sqlc.arg('libraries')::uuid[])
WHERE l.library_id = sqlc.narg('library_id') OR l.owner_id = sqlc.narg('owner_id')
ORDER BY e.work_id, e.isbn13 IS NULL, e.created_at, e.id;

-- name: WorkByISBN :one
SELECT work_id FROM editions WHERE isbn13 = sqlc.arg('isbn13')::text;

-- name: WorkByTitleAuthors :one
-- The work a book added with this title and these authors would join, without adding it.
SELECT w.id FROM works w
WHERE lower(immutable_unaccent(w.title)) = lower(immutable_unaccent(sqlc.arg('title')::text))
  AND w.authors = ARRAY(
      SELECT coalesce(a.name, x.name) FROM unnest(sqlc.arg('authors')::text[]) WITH ORDINALITY x(name, position)
      LEFT JOIN author_names n ON n.key = author_key(x.name)
      LEFT JOIN authors a ON a.id = n.author_id
      ORDER BY x.position)
ORDER BY w.created_at LIMIT 1;

-- name: AuthorByName :one
SELECT author_id FROM author_names WHERE key = author_key(sqlc.arg('name')::text);

-- name: SeriesByName :one
SELECT series_id FROM series_names WHERE key = name_key(sqlc.arg('name')::text);

-- name: MoveAuthorLabels :exec
INSERT INTO label_links (label_id, author_id)
SELECT label_id, sqlc.arg('keep')::uuid FROM label_links WHERE author_id = sqlc.arg('other')::uuid
ON CONFLICT DO NOTHING;

-- name: MoveSeriesLabels :exec
INSERT INTO label_links (label_id, series_id)
SELECT label_id, sqlc.arg('keep')::uuid FROM label_links WHERE series_id = sqlc.arg('other')::uuid
ON CONFLICT DO NOTHING;

-- name: DropAuthorLabels :exec
DELETE FROM label_links WHERE author_id = sqlc.arg('id')::uuid;

-- name: DropSeriesLabels :exec
DELETE FROM label_links WHERE series_id = sqlc.arg('id')::uuid;
