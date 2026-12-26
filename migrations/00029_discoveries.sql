-- +goose Up
-- One row per user: the last search for books to read or get, its daily count, and the model host
-- the user agreed to send their reading to (ADR 0036). llm_host is empty when they have not.
CREATE TABLE discoveries (
    user_id    uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    llm_host   text        NOT NULL DEFAULT '',
    asked_on   date        NOT NULL DEFAULT current_date,
    asked      int         NOT NULL DEFAULT 0,
    result     jsonb       NOT NULL DEFAULT '{}',
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE discoveries;
