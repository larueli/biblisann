-- +goose Up
-- What a copy is bound as and what was paid for it. The amount is in hundredths of its currency.
ALTER TABLE instances
    ADD COLUMN format text NOT NULL DEFAULT ''
        CHECK (format IN ('', 'hardcover', 'paperback', 'pocket', 'large', 'album', 'other')),
    ADD COLUMN price_cents bigint CHECK (price_cents >= 0),
    ADD COLUMN currency text CHECK (currency ~ '^[A-Z]{3}$'),
    ADD CONSTRAINT instances_price_has_currency CHECK ((price_cents IS NULL) = (currency IS NULL));

-- +goose Down
ALTER TABLE instances
    DROP CONSTRAINT instances_price_has_currency,
    DROP COLUMN currency,
    DROP COLUMN price_cents,
    DROP COLUMN format;
