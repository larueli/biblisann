-- +goose Up
-- The publisher's price of an edition, apart from what was paid for a copy.
ALTER TABLE editions
    ADD COLUMN list_price_cents    bigint CHECK (list_price_cents >= 0),
    ADD COLUMN list_price_currency text CHECK (list_price_currency ~ '^[A-Z]{3}$'),
    ADD CONSTRAINT editions_list_price_has_currency CHECK ((list_price_cents IS NULL) = (list_price_currency IS NULL));

-- +goose Down
ALTER TABLE editions
    DROP CONSTRAINT editions_list_price_has_currency,
    DROP COLUMN list_price_currency,
    DROP COLUMN list_price_cents;
