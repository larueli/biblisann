-- +goose Up
-- Finding names that may be the same (ADR 0034). Nothing here merges anything: candidates are
-- computed on demand and an administrator decides.

-- Without fastupdate: every lookup would scan the entries not yet merged into the index, and the
-- search for duplicates does one lookup per name.
CREATE INDEX author_names_trgm ON author_names USING gin (key gin_trgm_ops) WITH (fastupdate = off);
CREATE INDEX series_names_trgm ON series_names USING gin (key gin_trgm_ops) WITH (fastupdate = off);

-- The words of a key in alphabetical order: "Doe Jane" and "Jane Doe" give the same.
-- +goose StatementBegin
CREATE FUNCTION name_words(key text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT coalesce(string_agg(w, ' ' ORDER BY w COLLATE "C"), '') FROM unnest(string_to_array(key, ' ')) w $$;
-- +goose StatementEnd

-- A key with every word but the last cut to its initial: "Jane Doe" and "J. Doe" give "j doe".
-- +goose StatementBegin
CREATE FUNCTION name_initials(key text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT coalesce(string_agg(CASE WHEN n < total THEN left(w, 1) ELSE w END, ' ' ORDER BY n), '')
        FROM (SELECT w, n, count(*) OVER () AS total
              FROM unnest(string_to_array(key, ' ')) WITH ORDINALITY u(w, n)) x $$;
-- +goose StatementEnd

-- Of two keys with the same initials: every word is equal, or one of the two is an initial.
-- +goose StatementBegin
CREATE FUNCTION abbreviates(a text, b text) RETURNS boolean
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT bool_and(x = y OR length(x) = 1 OR length(y) = 1)
        FROM unnest(string_to_array(a, ' '), string_to_array(b, ' ')) u(x, y) $$;
-- +goose StatementEnd

CREATE INDEX author_names_words_idx ON author_names (name_words(key));
CREATE INDEX series_names_words_idx ON series_names (name_words(key));
CREATE INDEX author_names_initials_idx ON author_names (name_initials(key));

-- The share of trigrams two keys have in common, as pg_trgm computes it, but counting every
-- character: under the C locale pg_trgm ignores all but ASCII, so that unrelated names in other
-- scripts would look identical. pg_trgm remains the indexed pre-filter.
-- +goose StatementBegin
CREATE FUNCTION key_trigrams(key text) RETURNS SETOF text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT DISTINCT substr('  ' || w || ' ', i, 3)
        FROM unnest(string_to_array(key, ' ')) w, generate_series(1, length(w) + 1) i $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION close_keys(a text, b text) RETURNS boolean
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT count(*) FILTER (WHERE n = 2) >= 0.65 * count(*)
        FROM (SELECT t, count(*) AS n FROM (SELECT key_trigrams(a) AS t UNION ALL SELECT key_trigrams(b)) u
              GROUP BY t) x $$;
-- +goose StatementEnd

-- Pairs an administrator said are not the same.
CREATE TABLE author_dismissals (
    low  uuid NOT NULL REFERENCES authors (id) ON DELETE CASCADE,
    high uuid NOT NULL REFERENCES authors (id) ON DELETE CASCADE,
    PRIMARY KEY (low, high),
    CHECK (low < high)
);
CREATE INDEX author_dismissals_high_idx ON author_dismissals (high);
CREATE TABLE series_dismissals (
    low  uuid NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    high uuid NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    PRIMARY KEY (low, high),
    CHECK (low < high)
);
CREATE INDEX series_dismissals_high_idx ON series_dismissals (high);

-- Pairs of authors with a close spelling, the same words in another order, or one abbreviating the
-- other. All of them when targets is NULL, otherwise those involving these records. Each name brings
-- at most 20 matches per way of looking alike: anyone who adds books chooses names, and the pairs
-- must not grow with the square of their number.
-- +goose StatementBegin
CREATE FUNCTION author_candidates(targets uuid[]) RETURNS TABLE (low uuid, high uuid)
    LANGUAGE plpgsql
    AS $$
BEGIN
    -- The index then returns close spellings only: at the default, 0.3, a large catalog takes minutes.
    PERFORM set_config('pg_trgm.similarity_threshold', '0.65', true);
    RETURN QUERY
    WITH found AS (
        SELECT m.author_id AS a, x.b FROM author_names m CROSS JOIN LATERAL (
            SELECT o.author_id AS b FROM author_names o
            WHERE o.key % m.key
              -- For ASCII keys pg_trgm already counted every character.
              AND (octet_length(o.key || m.key) = length(o.key || m.key) OR close_keys(o.key, m.key))
              AND o.author_id <> m.author_id
              AND NOT EXISTS (SELECT 1 FROM author_dismissals d
                              WHERE d.low = least(m.author_id, o.author_id) AND d.high = greatest(m.author_id, o.author_id))
            LIMIT 20) x
        WHERE targets IS NULL OR m.author_id = ANY(targets)
        UNION ALL
        SELECT m.author_id AS a, x.b FROM author_names m CROSS JOIN LATERAL (
            SELECT o.author_id AS b FROM author_names o
            WHERE name_words(o.key) = name_words(m.key)
              AND o.author_id <> m.author_id
              AND NOT EXISTS (SELECT 1 FROM author_dismissals d
                              WHERE d.low = least(m.author_id, o.author_id) AND d.high = greatest(m.author_id, o.author_id))
            LIMIT 20) x
        WHERE targets IS NULL OR m.author_id = ANY(targets)
        UNION ALL
        SELECT m.author_id AS a, x.b FROM author_names m CROSS JOIN LATERAL (
            SELECT o.author_id AS b FROM author_names o
            WHERE name_initials(o.key) = name_initials(m.key) AND abbreviates(o.key, m.key)
              AND o.author_id <> m.author_id
              AND NOT EXISTS (SELECT 1 FROM author_dismissals d
                              WHERE d.low = least(m.author_id, o.author_id) AND d.high = greatest(m.author_id, o.author_id))
            LIMIT 20) x
        WHERE targets IS NULL OR m.author_id = ANY(targets)
    )
    SELECT DISTINCT least(found.a, found.b), greatest(found.a, found.b) FROM found;
END $$;
-- +goose StatementEnd

-- The same for series, where an initial means nothing.
-- +goose StatementBegin
CREATE FUNCTION series_candidates(targets uuid[]) RETURNS TABLE (low uuid, high uuid)
    LANGUAGE plpgsql
    AS $$
BEGIN
    -- The index then returns close spellings only: at the default, 0.3, a large catalog takes minutes.
    PERFORM set_config('pg_trgm.similarity_threshold', '0.65', true);
    RETURN QUERY
    WITH found AS (
        SELECT m.series_id AS a, x.b FROM series_names m CROSS JOIN LATERAL (
            SELECT o.series_id AS b FROM series_names o
            WHERE o.key % m.key
              -- For ASCII keys pg_trgm already counted every character.
              AND (octet_length(o.key || m.key) = length(o.key || m.key) OR close_keys(o.key, m.key))
              AND o.series_id <> m.series_id
              AND NOT EXISTS (SELECT 1 FROM series_dismissals d
                              WHERE d.low = least(m.series_id, o.series_id) AND d.high = greatest(m.series_id, o.series_id))
            LIMIT 20) x
        WHERE targets IS NULL OR m.series_id = ANY(targets)
        UNION ALL
        SELECT m.series_id AS a, x.b FROM series_names m CROSS JOIN LATERAL (
            SELECT o.series_id AS b FROM series_names o
            WHERE name_words(o.key) = name_words(m.key)
              AND o.series_id <> m.series_id
              AND NOT EXISTS (SELECT 1 FROM series_dismissals d
                              WHERE d.low = least(m.series_id, o.series_id) AND d.high = greatest(m.series_id, o.series_id))
            LIMIT 20) x
        WHERE targets IS NULL OR m.series_id = ANY(targets)
    )
    SELECT DISTINCT least(found.a, found.b), greatest(found.a, found.b) FROM found;
END $$;
-- +goose StatementEnd
