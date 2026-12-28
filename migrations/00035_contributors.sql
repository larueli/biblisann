-- +goose Up
-- Who else took part in a book (ADR 0040). People are the author records, so renaming or merging
-- one applies to every role.
CREATE TABLE edition_contributors (
    edition_id uuid NOT NULL REFERENCES editions (id) ON DELETE CASCADE,
    position   int  NOT NULL,
    author_id  uuid NOT NULL REFERENCES authors (id),
    role       text NOT NULL CHECK (role IN ('translator', 'illustrator', 'colorist', 'cover_artist', 'preface', 'editor', 'other')),
    label      text NOT NULL DEFAULT '' CHECK (length(label) <= 100),
    PRIMARY KEY (edition_id, author_id, role, label)
);
CREATE INDEX edition_contributors_author_idx ON edition_contributors (author_id);

-- Everybody a book names, whatever they did.
CREATE VIEW edition_people AS
    SELECT edition_id, author_id FROM edition_authors
    UNION
    SELECT edition_id, author_id FROM edition_contributors;

-- +goose Down
DROP VIEW edition_people;
DROP TABLE edition_contributors;
