-- +goose Up
-- Pictures and files kept with a copy or a place (ADR 0038). The content is in the file storage,
-- once per hash; a blob nothing points at is removed by the garbage collection.
CREATE TABLE blobs (
    sha256     bytea       PRIMARY KEY,
    size       bigint      NOT NULL CHECK (size > 0),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE attachments (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    library_id  uuid        NOT NULL REFERENCES libraries (id) ON DELETE CASCADE,
    instance_id uuid        REFERENCES instances (id) ON DELETE CASCADE,
    place_id    uuid        REFERENCES places (id) ON DELETE CASCADE,
    role        text        NOT NULL CHECK (role IN ('file', 'back', 'spine')),
    name        text        NOT NULL CHECK (length(name) BETWEEN 1 AND 255),
    picture     boolean     NOT NULL,
    sha256      bytea       NOT NULL REFERENCES blobs (sha256),
    created_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(instance_id, place_id) = 1),
    CHECK (role = 'file' OR (instance_id IS NOT NULL AND picture))
);
CREATE INDEX attachments_instance_idx ON attachments (instance_id);
CREATE INDEX attachments_place_idx ON attachments (place_id);
CREATE INDEX attachments_library_idx ON attachments (library_id);
CREATE INDEX attachments_sha_idx ON attachments (sha256);
CREATE UNIQUE INDEX attachments_one_cover_idx ON attachments (instance_id, role) WHERE role <> 'file';

-- +goose Down
DROP TABLE attachments;
DROP TABLE blobs;
