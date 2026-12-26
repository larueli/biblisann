-- +goose Up
-- Labels (ADR 0034). A label belongs to exactly one library (shared by its members) or one user
-- (private), and a link puts it on exactly one thing.

CREATE TABLE labels (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    library_id uuid        REFERENCES libraries (id) ON DELETE CASCADE,
    owner_id   uuid        REFERENCES users (id) ON DELETE CASCADE,
    name       text        NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    color      text        NOT NULL CHECK (color IN ('gray', 'red', 'orange', 'amber', 'green', 'teal', 'blue', 'purple', 'pink')),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(library_id, owner_id) = 1)
);
-- One name per owner, ignoring case. The collation is pinned: under the C locale lower() only
-- knows ASCII.
CREATE UNIQUE INDEX labels_library_name_idx ON labels (library_id, lower(name COLLATE pg_c_utf8)) WHERE library_id IS NOT NULL;
CREATE UNIQUE INDEX labels_owner_name_idx ON labels (owner_id, lower(name COLLATE pg_c_utf8)) WHERE owner_id IS NOT NULL;

-- No cascade from authors and series: a merge moves their labels, and cleanup spares them.
CREATE TABLE label_links (
    id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    label_id  uuid NOT NULL REFERENCES labels (id) ON DELETE CASCADE,
    work_id   uuid REFERENCES works (id) ON DELETE CASCADE,
    author_id uuid REFERENCES authors (id),
    series_id uuid REFERENCES series (id),
    place_id  uuid REFERENCES places (id) ON DELETE CASCADE,
    list_id   uuid REFERENCES lists (id) ON DELETE CASCADE,
    CHECK (num_nonnulls(work_id, author_id, series_id, place_id, list_id) = 1),
    UNIQUE (label_id, work_id),
    UNIQUE (label_id, author_id),
    UNIQUE (label_id, series_id),
    UNIQUE (label_id, place_id),
    UNIQUE (label_id, list_id)
);
CREATE INDEX label_links_work_idx ON label_links (work_id) WHERE work_id IS NOT NULL;
CREATE INDEX label_links_author_idx ON label_links (author_id) WHERE author_id IS NOT NULL;
CREATE INDEX label_links_series_idx ON label_links (series_id) WHERE series_id IS NOT NULL;
CREATE INDEX label_links_place_idx ON label_links (place_id) WHERE place_id IS NOT NULL;
CREATE INDEX label_links_list_idx ON label_links (list_id) WHERE list_id IS NOT NULL;
