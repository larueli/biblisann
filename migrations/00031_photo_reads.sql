-- +goose Up
-- How many shelf photos each user had a language model read today, which bounds its cost
-- (ADR 0036). Photos and what was read in them are not stored.
CREATE TABLE photo_reads (
    user_id  uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    asked_on date NOT NULL DEFAULT current_date,
    asked    int  NOT NULL DEFAULT 0
);

-- +goose Down
DROP TABLE photo_reads;
