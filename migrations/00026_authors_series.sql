-- +goose Up
-- Authors and series as records (ADR 0034). editions.authors and editions.series_name stay and
-- hold the records' display names, so search, offline sync and exports are unchanged.

CREATE TABLE authors (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text        NOT NULL CHECK (length(name) BETWEEN 1 AND 300),
    created_at timestamptz NOT NULL DEFAULT now()
);
-- Every known spelling of a record, by comparison key.
CREATE TABLE author_names (
    key       text PRIMARY KEY,
    author_id uuid NOT NULL REFERENCES authors (id) ON DELETE CASCADE,
    name      text NOT NULL
);
CREATE INDEX author_names_author_idx ON author_names (author_id);

CREATE TABLE series (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text        NOT NULL CHECK (length(name) BETWEEN 1 AND 300),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE series_names (
    key       text PRIMARY KEY,
    series_id uuid NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    name      text NOT NULL
);
CREATE INDEX series_names_series_idx ON series_names (series_id);

-- No cascade from authors: a record in use cannot be removed.
CREATE TABLE edition_authors (
    edition_id uuid NOT NULL REFERENCES editions (id) ON DELETE CASCADE,
    position   int  NOT NULL,
    author_id  uuid NOT NULL REFERENCES authors (id),
    PRIMARY KEY (edition_id, author_id)
);
CREATE INDEX edition_authors_author_idx ON edition_authors (author_id);

ALTER TABLE editions ADD COLUMN series_id uuid REFERENCES series (id);
CREATE INDEX editions_series_idx ON editions (series_id);

-- A name as it is stored: single spaces, no control or direction characters (the first spelling of
-- a name is what every library sees). Joiners some scripts need are kept.
-- +goose StatementBegin
CREATE FUNCTION clean_name(raw text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT btrim(regexp_replace(regexp_replace(
        regexp_replace(raw, '[\t\n\r\f\v]', ' ', 'g'),
        '[\u0001-\u001F\u007F\u200B\u200E\u200F\u202A-\u202E\u2066-\u2069\uFEFF]', '', 'g'),
        ' +', ' ', 'g')) $$;
-- +goose StatementEnd

-- The comparison key: case, accents, punctuation and spacing do not distinguish two names. The
-- collation is pinned: under the C locale only ASCII letters would count, merging unrelated names.
-- +goose StatementBegin
CREATE FUNCTION name_key(raw text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT coalesce(
        nullif(btrim(regexp_replace(lower(immutable_unaccent(clean_name(raw)) COLLATE pg_c_utf8), '[[:punct:][:space:]]+', ' ', 'g')), ''),
        lower(clean_name(raw) COLLATE pg_c_utf8)) $$;
-- +goose StatementEnd

-- "Doe, Jane" is "Jane Doe". Left alone when the part after the comma is a suffix ("Jr.", "M.D."),
-- or when both parts look like whole names ("Jane Doe, John Roe"): several words and no initial.
-- +goose StatementBegin
CREATE FUNCTION author_display(raw text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT CASE
        WHEN clean_name(raw) ~ '^[^,]*[^, ][^,]*,[^,]*[^, ][^,]*$'
             AND lower(replace(replace(split_part(clean_name(raw), ',', 2), '.', ''), ' ', ''))
                 !~ '^(jr|sr|ii|iii|iv|v|md|phd|esq|inc|ltd|llc)$'
             AND NOT (btrim(split_part(clean_name(raw), ',', 1)) ~ ' '
                      AND btrim(split_part(clean_name(raw), ',', 2)) ~ ' '
                      AND btrim(split_part(clean_name(raw), ',', 2)) !~ '(^| )[^ ]([. ]|$)')
        THEN btrim(split_part(clean_name(raw), ',', 2)) || ' ' || btrim(split_part(clean_name(raw), ',', 1))
        ELSE clean_name(raw) END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION author_key(raw text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT name_key(author_display(raw)) $$;
-- +goose StatementEnd

-- The names as their records spell them, each record once, in order. Unknown names are kept.
-- +goose StatementBegin
CREATE FUNCTION known_authors(names text[]) RETURNS text[]
    LANGUAGE sql STABLE
    AS $$ SELECT coalesce(array_agg(x.name ORDER BY x.ord), '{}') FROM (
        SELECT DISTINCT ON (coalesce(a.id::text, u.raw)) coalesce(a.name, u.raw) AS name, u.ord
        FROM unnest(names) WITH ORDINALITY u(raw, ord)
        LEFT JOIN author_names n ON n.key = author_key(u.raw)
        LEFT JOIN authors a ON a.id = n.author_id
        ORDER BY coalesce(a.id::text, u.raw), u.ord) x $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION known_series(raw text) RETURNS text
    LANGUAGE sql STABLE
    AS $$ SELECT coalesce((SELECT s.name FROM series_names n JOIN series s ON s.id = n.series_id
                           WHERE n.key = name_key(raw)), raw) $$;
-- +goose StatementEnd

-- Creates the records missing for some names and returns the names as the records spell them.
-- Names are taken in key order so that concurrent writers cannot deadlock. An existing record is
-- locked so that the cleanup job cannot remove it before this transaction links it.
-- +goose StatementBegin
CREATE FUNCTION resolve_authors(names text[]) RETURNS text[]
    LANGUAGE plpgsql
    AS $$
DECLARE
    spelling record;
    fresh uuid;
BEGIN
    FOR spelling IN SELECT u.raw, author_key(u.raw) AS key FROM unnest(names) u(raw)
                    WHERE clean_name(u.raw) <> '' ORDER BY 2 LOOP
        PERFORM 1 FROM authors a JOIN author_names n ON n.author_id = a.id
            WHERE n.key = spelling.key FOR KEY SHARE OF a;
        CONTINUE WHEN FOUND;
        INSERT INTO authors (name) VALUES (author_display(spelling.raw)) RETURNING id INTO fresh;
        INSERT INTO author_names (key, author_id, name) VALUES (spelling.key, fresh, spelling.raw)
            ON CONFLICT (key) DO NOTHING;
        IF NOT FOUND THEN -- another transaction created it first
            DELETE FROM authors WHERE id = fresh;
        END IF;
    END LOOP;
    RETURN known_authors(array(SELECT u.raw FROM unnest(names) WITH ORDINALITY u(raw, ord)
                               WHERE clean_name(u.raw) <> '' ORDER BY u.ord));
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION resolve_series(raw text) RETURNS text
    LANGUAGE plpgsql
    AS $$
DECLARE
    fresh uuid;
BEGIN
    IF clean_name(raw) = '' THEN
        RETURN '';
    END IF;
    PERFORM 1 FROM series s JOIN series_names n ON n.series_id = s.id
        WHERE n.key = name_key(raw) FOR KEY SHARE OF s;
    IF NOT FOUND THEN
        INSERT INTO series (name) VALUES (clean_name(raw)) RETURNING id INTO fresh;
        INSERT INTO series_names (key, series_id, name) VALUES (name_key(raw), fresh, raw)
            ON CONFLICT (key) DO NOTHING;
        IF NOT FOUND THEN
            DELETE FROM series WHERE id = fresh;
        END IF;
    END IF;
    RETURN known_series(raw);
END $$;
-- +goose StatementEnd

-- Links editions to the records of the names they carry, and writes those names the records' way.
-- Offline clients are told about copies whose names changed. Set-based: the migration converts the
-- whole catalog through it, while the application waits to start.
-- +goose StatementBegin
CREATE FUNCTION link_editions(targets uuid[]) RETURNS void
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM 1 FROM editions WHERE id = ANY(targets) ORDER BY id FOR UPDATE;
    PERFORM resolve_authors(ARRAY(SELECT DISTINCT u.raw FROM editions e, unnest(e.authors) u(raw)
                                  WHERE e.id = ANY(targets)));
    PERFORM resolve_series(x.raw) FROM (SELECT DISTINCT series_name AS raw, name_key(series_name) AS key
                                        FROM editions WHERE id = ANY(targets) ORDER BY 2) x;

    DELETE FROM edition_authors WHERE edition_id = ANY(targets);
    INSERT INTO edition_authors (edition_id, position, author_id)
        SELECT x.edition_id, row_number() OVER (PARTITION BY x.edition_id ORDER BY x.ord), x.author_id
        FROM (SELECT e.id AS edition_id, n.author_id, min(u.ord) AS ord
              FROM editions e
              CROSS JOIN LATERAL unnest(e.authors) WITH ORDINALITY u(raw, ord)
              JOIN author_names n ON n.key = author_key(u.raw)
              WHERE e.id = ANY(targets) AND clean_name(u.raw) <> ''
              GROUP BY e.id, n.author_id) x;

    WITH wanted AS (
        SELECT w.id, w.names, w.series_id, w.series_name,
               (w.names IS DISTINCT FROM e.authors OR w.series_name IS DISTINCT FROM e.series_name) AS renamed
        FROM editions e
        JOIN (SELECT t.id,
                     ARRAY(SELECT a.name FROM edition_authors ea JOIN authors a ON a.id = ea.author_id
                           WHERE ea.edition_id = t.id ORDER BY ea.position) AS names,
                     s.id AS series_id, coalesce(s.name, '') AS series_name
              FROM editions t
              LEFT JOIN series_names sn ON clean_name(t.series_name) <> '' AND sn.key = name_key(t.series_name)
              LEFT JOIN series s ON s.id = sn.series_id
              WHERE t.id = ANY(targets)) w ON w.id = e.id
    ), updated AS (
        UPDATE editions e SET authors = w.names, series_name = w.series_name, series_id = w.series_id,
            search_text = CASE WHEN w.renamed THEN lower(immutable_unaccent(concat_ws(' ', e.title, e.subtitle,
                array_to_string(w.names, ' '), e.publisher, e.isbn13, e.language))) ELSE e.search_text END
        FROM wanted w WHERE e.id = w.id
        RETURNING e.id, w.renamed
    )
    INSERT INTO changes (library_id, entity, entity_id, op)
        SELECT i.library_id, 'instance', i.id, 'upsert'
        FROM instances i JOIN updated u ON u.id = i.edition_id AND u.renamed
        WHERE i.deleted_at IS NULL;
END $$;
-- +goose StatementEnd

-- Editions whose names and links disagree: not converted yet, or written by an older version.
-- +goose StatementBegin
CREATE FUNCTION link_drifted_editions() RETURNS int
    LANGUAGE plpgsql
    AS $$
DECLARE
    drifted uuid[];
BEGIN
    drifted := ARRAY(
        SELECT e.id FROM editions e
        WHERE e.authors IS DISTINCT FROM ARRAY(SELECT a.name FROM edition_authors ea JOIN authors a ON a.id = ea.author_id
                                               WHERE ea.edition_id = e.id ORDER BY ea.position)
           OR e.series_name IS DISTINCT FROM coalesce((SELECT s.name FROM series s WHERE s.id = e.series_id), ''));
    IF cardinality(drifted) > 0 THEN
        PERFORM link_editions(drifted);
    END IF;
    RETURN cardinality(drifted);
END $$;
-- +goose StatementEnd

-- Works and list entries hold names too, matched by them. Only for the migration and restore.
-- +goose StatementBegin
CREATE FUNCTION respell_works_and_lists() RETURNS void
    LANGUAGE sql
    AS $$
    UPDATE works SET authors = known_authors(authors) WHERE authors IS DISTINCT FROM known_authors(authors);
    UPDATE list_items SET authors = known_authors(authors), series_name = known_series(series_name)
    WHERE authors IS DISTINCT FROM known_authors(authors) OR series_name IS DISTINCT FROM known_series(series_name);
$$;
-- +goose StatementEnd

-- Existing books: each record takes its most frequent spelling.
WITH spellings AS (
    SELECT author_key(u.raw) AS key, u.raw, count(*) AS uses
    FROM editions e, unnest(e.authors) u(raw) WHERE clean_name(u.raw) <> '' GROUP BY 1, 2
), best AS (
    SELECT DISTINCT ON (key) key, raw, gen_random_uuid() AS id FROM spellings ORDER BY key, uses DESC, raw
), records AS (
    INSERT INTO authors (id, name) SELECT id, author_display(raw) FROM best
)
INSERT INTO author_names (key, author_id, name) SELECT key, id, raw FROM best;

WITH spellings AS (
    SELECT name_key(series_name) AS key, series_name AS raw, count(*) AS uses
    FROM editions WHERE clean_name(series_name) <> '' GROUP BY 1, 2
), best AS (
    SELECT DISTINCT ON (key) key, raw, gen_random_uuid() AS id FROM spellings ORDER BY key, uses DESC, raw
), records AS (
    INSERT INTO series (id, name) SELECT id, clean_name(raw) FROM best
)
INSERT INTO series_names (key, series_id, name) SELECT key, id, raw FROM best;

SELECT link_drifted_editions();
SELECT respell_works_and_lists();
