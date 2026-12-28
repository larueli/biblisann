-- Pictures and files of copies and places. Authorization is decided in the files service.

-- name: UpsertBlob :exec
-- Locks the row until commit, so the garbage collection cannot remove the file being written.
INSERT INTO blobs (sha256, size) VALUES ($1, $2)
ON CONFLICT (sha256) DO UPDATE SET created_at = now();

-- name: LockLibraryFiles :exec
SELECT pg_advisory_xact_lock(hashtextextended('files:' || sqlc.arg('library_id')::uuid::text, 0));

-- name: LibraryFileBytes :one
SELECT coalesce(sum(b.size), 0)::bigint FROM attachments a JOIN blobs b ON b.sha256 = a.sha256
WHERE a.library_id = $1;

-- name: CreateAttachment :one
INSERT INTO attachments (library_id, instance_id, place_id, role, name, picture, sha256, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING *;

-- name: ReplaceCover :exec
DELETE FROM attachments WHERE instance_id = $1 AND role = $2 AND role <> 'file';

-- name: CountAttachments :one
SELECT count(*) FROM attachments WHERE instance_id = sqlc.narg('instance_id') OR place_id = sqlc.narg('place_id');

-- name: ListAttachments :many
SELECT a.id, a.role, a.name, a.picture, b.size, a.created_at
FROM attachments a JOIN blobs b ON b.sha256 = a.sha256
WHERE a.instance_id = sqlc.narg('instance_id') OR a.place_id = sqlc.narg('place_id')
ORDER BY a.created_at, a.id;

-- name: ListLibraryAttachments :many
SELECT a.instance_id, a.place_id, a.role, a.name, a.sha256, b.size
FROM attachments a JOIN blobs b ON b.sha256 = a.sha256
LEFT JOIN instances i ON i.id = a.instance_id
WHERE a.library_id = $1 AND i.deleted_at IS NULL
ORDER BY a.created_at, a.id;

-- name: GetAttachment :one
-- A file of a removed copy does not exist until the copy is restored.
SELECT a.id, a.library_id, a.instance_id, a.role, a.name, a.picture, a.sha256, b.size, a.created_at
FROM attachments a JOIN blobs b ON b.sha256 = a.sha256
LEFT JOIN instances i ON i.id = a.instance_id
WHERE a.id = $1 AND i.deleted_at IS NULL;

-- name: DeleteAttachment :exec
DELETE FROM attachments WHERE id = $1;

-- name: UnheldBlobs :many
SELECT b.sha256 FROM blobs b
WHERE b.created_at <= now() - make_interval(hours => sqlc.arg('grace_hours')::int)
  AND NOT EXISTS (SELECT 1 FROM attachments a WHERE a.sha256 = b.sha256);

-- name: DeleteUnheldBlob :execrows
DELETE FROM blobs b WHERE b.sha256 = $1
  AND b.created_at <= now() - make_interval(hours => sqlc.arg('grace_hours')::int)
  AND NOT EXISTS (SELECT 1 FROM attachments a WHERE a.sha256 = b.sha256);
