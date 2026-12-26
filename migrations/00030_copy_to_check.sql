-- +goose Up
-- A copy added from its title and author (read on a spine or a photo) is not yet confirmed by its
-- owner (ADR 0036).
ALTER TABLE instances ADD COLUMN to_check boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE instances DROP COLUMN to_check;
