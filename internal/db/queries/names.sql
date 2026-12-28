-- Duplicates, merge and rename of authors and series (ADR 0034). The two kinds are separate tables,
-- so each query exists twice.

-- name: AuthorCandidates :many
-- The pairs of the most used records first: only those are shown.
SELECT c.low::uuid AS low, c.high::uuid AS high FROM author_candidates(NULL) c
ORDER BY (SELECT count(*) FROM edition_authors ea WHERE ea.author_id IN (c.low, c.high)) DESC, c.low, c.high
LIMIT sqlc.arg('max_pairs')::int;

-- name: SeriesCandidates :many
SELECT c.low::uuid AS low, c.high::uuid AS high FROM series_candidates(NULL) c
ORDER BY (SELECT count(*) FROM editions e WHERE e.series_id IN (c.low, c.high)) DESC, c.low, c.high
LIMIT sqlc.arg('max_pairs')::int;

-- name: LimitStatementTime :exec
SELECT set_config('statement_timeout', '15s', true);

-- name: LimitLockWait :exec
-- Shorter than the deadlock check: the administrator's change gives way, not the writer.
SELECT set_config('lock_timeout', '500ms', true);

-- name: AuthorRefs :many
SELECT a.id, a.name, count(e.id)::int AS books,
       coalesce((array_agg(e.title ORDER BY e.title) FILTER (WHERE e.id IS NOT NULL))[1:5], '{}')::text[] AS titles
FROM authors a
LEFT JOIN edition_people ea ON ea.author_id = a.id
LEFT JOIN editions e ON e.id = ea.edition_id
WHERE a.id = ANY(sqlc.arg('ids')::uuid[])
GROUP BY a.id;

-- name: SeriesRefs :many
SELECT s.id, s.name, count(e.id)::int AS books,
       coalesce((array_agg(e.title ORDER BY e.title) FILTER (WHERE e.id IS NOT NULL))[1:5], '{}')::text[] AS titles
FROM series s
LEFT JOIN editions e ON e.series_id = s.id
WHERE s.id = ANY(sqlc.arg('ids')::uuid[])
GROUP BY s.id;

-- name: AuthorSpellings :many
SELECT name FROM author_names WHERE author_id = $1 ORDER BY name;

-- name: SeriesSpellings :many
SELECT name FROM series_names WHERE series_id = $1 ORDER BY name;

-- name: SearchAuthors :many
-- Records whose name contains the text. With every_record, spellings are searched too; without it,
-- only the records of a book with a copy in one of the libraries are returned.
SELECT a.id, a.name FROM authors a
WHERE (name_key(a.name) LIKE '%' || name_key(sqlc.arg('query')::text) || '%'
       -- Other spellings may come from books the caller cannot see.
       OR (sqlc.arg('every_record')::boolean AND EXISTS (SELECT 1 FROM author_names n WHERE n.author_id = a.id
              AND n.key LIKE '%' || name_key(sqlc.arg('query')::text) || '%')))
  AND (sqlc.arg('every_record')::boolean OR EXISTS (
        SELECT 1 FROM edition_people ea JOIN instances i ON i.edition_id = ea.edition_id
        WHERE ea.author_id = a.id AND i.deleted_at IS NULL AND i.library_id = ANY(sqlc.arg('libraries')::uuid[])))
ORDER BY a.name, a.id LIMIT 20;

-- name: SearchSeries :many
SELECT s.id, s.name FROM series s
WHERE (name_key(s.name) LIKE '%' || name_key(sqlc.arg('query')::text) || '%'
       -- Other spellings may come from books the caller cannot see.
       OR (sqlc.arg('every_record')::boolean AND EXISTS (SELECT 1 FROM series_names n WHERE n.series_id = s.id
              AND n.key LIKE '%' || name_key(sqlc.arg('query')::text) || '%')))
  AND (sqlc.arg('every_record')::boolean OR EXISTS (
        SELECT 1 FROM editions e JOIN instances i ON i.edition_id = e.id
        WHERE e.series_id = s.id AND i.deleted_at IS NULL AND i.library_id = ANY(sqlc.arg('libraries')::uuid[])))
ORDER BY s.name, s.id LIMIT 20;

-- name: DisplayAuthorName :one
SELECT author_display(sqlc.arg('name')::text)::text AS name;

-- name: DisplaySeriesName :one
SELECT clean_name(sqlc.arg('name')::text)::text AS name;

-- name: LockAuthorEditions :many
SELECT e.id FROM editions e
WHERE EXISTS (SELECT 1 FROM edition_people ea WHERE ea.edition_id = e.id AND ea.author_id = ANY(sqlc.arg('ids')::uuid[]))
ORDER BY e.id FOR NO KEY UPDATE;

-- name: LockSeriesEditions :many
SELECT id FROM editions WHERE series_id = ANY(sqlc.arg('ids')::uuid[]) ORDER BY id FOR NO KEY UPDATE;

-- name: LockAuthors :many
SELECT id, name FROM authors WHERE id = ANY(sqlc.arg('ids')::uuid[]) ORDER BY id FOR UPDATE;

-- name: LockSeries :many
SELECT id, name FROM series WHERE id = ANY(sqlc.arg('ids')::uuid[]) ORDER BY id FOR UPDATE;

-- name: HoldAuthors :many
-- Against a rename or a merge only: books naming these records can still be added.
SELECT id FROM authors WHERE id = ANY(sqlc.arg('ids')::uuid[]) ORDER BY id FOR NO KEY UPDATE;

-- name: HoldSeries :many
SELECT id FROM series WHERE id = ANY(sqlc.arg('ids')::uuid[]) ORDER BY id FOR NO KEY UPDATE;

-- name: LinkEditions :exec
SELECT link_editions(sqlc.arg('ids')::uuid[]);

-- name: MoveAuthorNames :exec
UPDATE author_names SET author_id = sqlc.arg('keep') WHERE author_id = sqlc.arg('other');

-- name: MoveAuthorContributions :exec
INSERT INTO edition_contributors (edition_id, position, author_id, role, label)
SELECT edition_id, position, sqlc.arg('keep')::uuid, role, label FROM edition_contributors
WHERE author_id = sqlc.arg('other')::uuid
ON CONFLICT DO NOTHING;

-- name: DropAuthorContributions :exec
DELETE FROM edition_contributors WHERE author_id = $1;

-- name: MoveSeriesNames :exec
UPDATE series_names SET series_id = sqlc.arg('keep') WHERE series_id = sqlc.arg('other');

-- name: MoveAuthorDismissals :exec
-- "Not the same" said of the record that goes holds for the one that stays.
INSERT INTO author_dismissals (low, high)
SELECT least(sqlc.arg('keep')::uuid, x.id), greatest(sqlc.arg('keep')::uuid, x.id)
FROM (SELECT CASE WHEN low = sqlc.arg('other')::uuid THEN high ELSE low END AS id FROM author_dismissals
      WHERE sqlc.arg('other')::uuid IN (low, high)) x
WHERE x.id <> sqlc.arg('keep')::uuid
ON CONFLICT DO NOTHING;

-- name: MoveSeriesDismissals :exec
INSERT INTO series_dismissals (low, high)
SELECT least(sqlc.arg('keep')::uuid, x.id), greatest(sqlc.arg('keep')::uuid, x.id)
FROM (SELECT CASE WHEN low = sqlc.arg('other')::uuid THEN high ELSE low END AS id FROM series_dismissals
      WHERE sqlc.arg('other')::uuid IN (low, high)) x
WHERE x.id <> sqlc.arg('keep')::uuid
ON CONFLICT DO NOTHING;

-- name: DeleteAuthor :exec
DELETE FROM authors WHERE id = $1;

-- name: DeleteSeries :exec
DELETE FROM series WHERE id = $1;

-- name: DismissAuthors :exec
INSERT INTO author_dismissals (low, high)
VALUES (least(sqlc.arg('a')::uuid, sqlc.arg('b')::uuid), greatest(sqlc.arg('a')::uuid, sqlc.arg('b')::uuid))
ON CONFLICT DO NOTHING;

-- name: DismissSeries :exec
INSERT INTO series_dismissals (low, high)
VALUES (least(sqlc.arg('a')::uuid, sqlc.arg('b')::uuid), greatest(sqlc.arg('a')::uuid, sqlc.arg('b')::uuid))
ON CONFLICT DO NOTHING;

-- name: SetAuthorName :exec
UPDATE authors SET name = $2 WHERE id = $1;

-- name: SetSeriesName :exec
UPDATE series SET name = $2 WHERE id = $1;

-- name: PutAuthorSpelling :execrows
-- No row when the spelling belongs to another record.
INSERT INTO author_names (key, author_id, name) VALUES (author_key(sqlc.arg('name')::text), sqlc.arg('id'), sqlc.arg('name')::text)
ON CONFLICT (key) DO UPDATE SET name = EXCLUDED.name WHERE author_names.author_id = EXCLUDED.author_id;

-- name: PutSeriesSpelling :execrows
INSERT INTO series_names (key, series_id, name) VALUES (name_key(sqlc.arg('name')::text), sqlc.arg('id'), sqlc.arg('name')::text)
ON CONFLICT (key) DO UPDATE SET name = EXCLUDED.name WHERE series_names.series_id = EXCLUDED.series_id;

-- name: IsCurrentAuthorSpelling :one
SELECT EXISTS (SELECT 1 FROM authors WHERE id = sqlc.arg('id') AND author_key(name) = author_key(sqlc.arg('name')::text));

-- name: IsCurrentSeriesSpelling :one
SELECT EXISTS (SELECT 1 FROM series WHERE id = sqlc.arg('id') AND name_key(name) = name_key(sqlc.arg('name')::text));

-- name: RemoveAuthorSpelling :execrows
DELETE FROM author_names WHERE author_id = sqlc.arg('id') AND key = author_key(sqlc.arg('name')::text);

-- name: RemoveSeriesSpelling :execrows
DELETE FROM series_names WHERE series_id = sqlc.arg('id') AND key = name_key(sqlc.arg('name')::text);

-- name: RespellWorksOfAuthor :exec
-- Works and list entries hold names too, matched by them.
UPDATE works SET authors = known_authors(authors)
WHERE EXISTS (SELECT 1 FROM unnest(authors) u(raw) JOIN author_names n ON n.key = author_key(u.raw)
              WHERE n.author_id = $1)
  AND authors IS DISTINCT FROM known_authors(authors);

-- name: RespellListItemsOfAuthor :exec
UPDATE list_items SET authors = known_authors(authors)
WHERE EXISTS (SELECT 1 FROM unnest(authors) u(raw) JOIN author_names n ON n.key = author_key(u.raw)
              WHERE n.author_id = $1)
  AND authors IS DISTINCT FROM known_authors(authors);

-- name: RespellListItemsOfSeries :exec
UPDATE list_items SET series_name = known_series(series_name)
WHERE name_key(series_name) IN (SELECT key FROM series_names WHERE series_id = $1)
  AND series_name IS DISTINCT FROM known_series(series_name);

-- name: SimilarNewNames :many
-- The names only this edition carries that look like another record.
SELECT a.name::text AS name FROM edition_people ea JOIN authors a ON a.id = ea.author_id
WHERE ea.edition_id = sqlc.arg('edition_id')::uuid
  AND NOT EXISTS (SELECT 1 FROM edition_people o WHERE o.author_id = a.id AND o.edition_id <> ea.edition_id)
  AND EXISTS (SELECT 1 FROM author_candidates(ARRAY[a.id]))
UNION ALL
SELECT s.name::text FROM editions e JOIN series s ON s.id = e.series_id
WHERE e.id = sqlc.arg('edition_id')::uuid
  AND NOT EXISTS (SELECT 1 FROM editions o WHERE o.series_id = s.id AND o.id <> e.id)
  AND EXISTS (SELECT 1 FROM series_candidates(ARRAY[s.id]))
ORDER BY 1;

-- name: EditionAuthorRecords :many
SELECT a.id, a.name FROM edition_authors ea JOIN authors a ON a.id = ea.author_id
WHERE ea.edition_id = $1 ORDER BY ea.position;
