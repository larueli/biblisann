-- +goose Up
-- The rest of a publication date, when known. published_year stays: a version that only knows it
-- keeps working, and a month left behind by it is ignored once the year is empty.
ALTER TABLE editions
    ADD COLUMN published_month smallint CHECK (published_month BETWEEN 1 AND 12),
    ADD COLUMN published_day   smallint CHECK (published_day BETWEEN 1 AND 31);

-- +goose Down
ALTER TABLE editions
    DROP COLUMN published_day,
    DROP COLUMN published_month;
