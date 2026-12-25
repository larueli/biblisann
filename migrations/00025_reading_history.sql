-- +goose Up
-- Reading history (ADR 0033): one row per time a user reads a book. reading_states stays the
-- current status. Wanting to read a book is not a reading, so it has no row here.
CREATE TABLE readings (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    work_id     uuid        NOT NULL REFERENCES works (id) ON DELETE CASCADE,
    status      text        NOT NULL CHECK (status IN ('reading', 'read', 'abandoned')),
    started_on  date,
    finished_on date,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (status <> 'reading' OR finished_on IS NULL),
    CHECK (finished_on IS NULL OR started_on IS NULL OR finished_on >= started_on)
);
CREATE UNIQUE INDEX readings_open_idx ON readings (user_id, work_id) WHERE status = 'reading';
CREATE INDEX readings_user_work_idx ON readings (user_id, work_id);
CREATE INDEX readings_work_idx ON readings (work_id);

INSERT INTO readings (user_id, work_id, status, started_on, finished_on)
SELECT user_id, work_id, status, started_on,
       CASE WHEN status <> 'reading' AND (started_on IS NULL OR finished_on >= started_on) THEN finished_on END
FROM reading_states WHERE status IN ('reading', 'read', 'abandoned');

-- +goose Down
DROP TABLE readings;
