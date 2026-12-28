-- name: CreateInstance :one
INSERT INTO instances (library_id, edition_id, place_id, kind, condition, notes, acquired_on, created_by, to_check, format, price_cents, currency)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING *;

-- name: GetInstance :one
SELECT * FROM instances WHERE id = $1 AND deleted_at IS NULL;

-- name: UpdateInstance :one
UPDATE instances SET place_id = $2, kind = $3, condition = $4, notes = $5, acquired_on = $6, to_check = $7,
    format = $8, price_cents = $9, currency = $10, updated_at = now()
WHERE id = $1 AND deleted_at IS NULL RETURNING *;

-- name: SoftDeleteInstance :execrows
UPDATE instances SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL;

-- name: RestoreInstance :execrows
UPDATE instances SET deleted_at = NULL, updated_at = now() WHERE id = $1 AND deleted_at IS NOT NULL;

-- name: FindInstances :many
-- The copies of one library, filtered and sorted. Every filter is optional. The default order
-- pages by (created_at, id); the other orders page by offset.
SELECT i.id, i.library_id, i.edition_id, i.place_id, i.kind, i.condition, i.notes, i.acquired_on,
       i.created_at, i.updated_at, i.to_check,
       e.title, e.authors, e.isbn13, e.work_id, e.cover_id, e.pages, spine.id AS spine_id
FROM instances i JOIN editions e ON e.id = i.edition_id
-- at most one: attachments_one_cover_idx
LEFT JOIN attachments spine ON spine.instance_id = i.id AND spine.role = 'spine'
WHERE i.library_id = sqlc.arg('library_id') AND i.deleted_at IS NULL
  AND (i.created_at, i.id) < (sqlc.arg('before')::timestamptz, sqlc.arg('before_id')::uuid)
  AND (sqlc.arg('text')::text = ''
       OR to_tsvector('simple', e.search_text) @@ websearch_to_tsquery('simple', lower(immutable_unaccent(sqlc.arg('text')::text)))
       OR e.search_text ILIKE '%' || lower(immutable_unaccent(sqlc.arg('text')::text)) || '%'
       OR word_similarity(lower(immutable_unaccent(sqlc.arg('text')::text)), e.search_text) >= 0.4)
  AND (sqlc.narg('place_id')::uuid IS NULL OR i.place_id = sqlc.narg('place_id')::uuid)
  AND (NOT sqlc.arg('unplaced')::boolean OR i.place_id IS NULL)
  AND (NOT sqlc.arg('to_check')::boolean OR i.to_check)
  -- A label covers the book's work, and also the books of an author or series that carries it.
  AND (sqlc.narg('label_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM label_links k
       WHERE k.label_id = sqlc.narg('label_id')::uuid
         AND (k.work_id = e.work_id OR k.series_id = e.series_id
              OR k.author_id IN (SELECT ea.author_id FROM edition_authors ea WHERE ea.edition_id = e.id))))
  AND (sqlc.narg('author_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM edition_authors ea
       WHERE ea.edition_id = e.id AND ea.author_id = sqlc.narg('author_id')::uuid))
  -- The reading status is the caller's own; 'none' means they never set one.
  AND (sqlc.arg('status')::text = ''
       OR coalesce((SELECT r.status FROM reading_states r
                    WHERE r.user_id = sqlc.arg('user_id') AND r.work_id = e.work_id), 'none') = sqlc.arg('status')::text)
ORDER BY
  CASE WHEN sqlc.arg('sort')::text = 'relevance'
       THEN similarity(e.search_text, lower(immutable_unaccent(sqlc.arg('text')::text))) END DESC,
  CASE sqlc.arg('sort')::text WHEN 'author' THEN lower(immutable_unaccent(coalesce(e.authors[1], '')))
                              WHEN 'series' THEN e.series_name END,
  CASE WHEN sqlc.arg('sort')::text = 'series' THEN e.series_position END NULLS LAST,
  CASE WHEN sqlc.arg('sort')::text <> 'added' THEN lower(immutable_unaccent(e.title)) END,
  i.created_at DESC, i.id DESC
LIMIT sqlc.arg('max_rows') OFFSET sqlc.arg('skip');

-- name: OwnedByWorkOrISBN :many
-- "Do I own this?" across every library the user can read: same ISBN, or another edition of the work.
SELECT i.id AS instance_id, i.library_id, l.name AS library_name, e.id AS edition_id, e.isbn13, e.title,
       COALESCE(e.isbn13 = $2::text, false)::boolean AS same_edition
FROM instances i
JOIN editions e ON e.id = i.edition_id
JOIN libraries l ON l.id = i.library_id
JOIN user_library_access m ON m.library_id = i.library_id AND m.user_id = $1
WHERE i.deleted_at IS NULL AND (e.isbn13 = $2::text OR e.work_id = $3::uuid)
ORDER BY same_edition DESC, l.name;

-- name: AddChange :exec
INSERT INTO changes (library_id, entity, entity_id, op) VALUES ($1, $2, $3, $4);

-- name: ListChanges :many
SELECT seq, library_id, entity, entity_id, op FROM changes
WHERE library_id = $1 AND seq > $2 ORDER BY seq LIMIT $3;

-- name: LatestChangeSeq :one
SELECT coalesce(max(seq), 0)::bigint FROM changes WHERE library_id = $1;

-- name: SyncInstanceRows :many
SELECT i.id, i.edition_id, i.place_id, (i.deleted_at IS NOT NULL)::boolean AS deleted,
       e.title, e.authors, e.isbn13, e.work_id
FROM instances i JOIN editions e ON e.id = i.edition_id
WHERE i.id = ANY($1::uuid[]);

-- name: GetIdempotency :one
SELECT request_hash, response_status, response_body FROM idempotency_keys WHERE user_id = $1 AND key = $2;

-- name: PutIdempotency :exec
INSERT INTO idempotency_keys (user_id, key, request_hash, response_status, response_body)
VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING;

-- name: DeleteOldIdempotency :execrows
DELETE FROM idempotency_keys WHERE created_at < now() - interval '7 days';

-- name: CountInstancesOfEdition :one
SELECT count(*) FROM instances WHERE library_id = $1 AND edition_id = $2 AND deleted_at IS NULL;

-- name: ExportInstances :many
SELECT i.id, i.edition_id, i.place_id, i.kind, i.condition, i.notes, i.acquired_on, i.to_check,
       i.format, i.price_cents, i.currency
FROM instances i WHERE i.library_id = $1 AND i.deleted_at IS NULL ORDER BY i.created_at, i.id;

-- name: CopiesOfWorks :many
-- One copy of each work among the given libraries, which the caller must already be allowed to read.
SELECT DISTINCT ON (e.work_id) e.work_id, i.id AS instance_id, e.cover_id
FROM instances i JOIN editions e ON e.id = i.edition_id
WHERE i.library_id = ANY(sqlc.arg('library_ids')::uuid[]) AND e.work_id = ANY(sqlc.arg('work_ids')::uuid[])
  AND i.deleted_at IS NULL
ORDER BY e.work_id, i.created_at DESC, i.id;
