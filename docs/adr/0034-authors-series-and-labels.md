# 0034. Authors and series as records, and labels

Date: 2026-12-26
Status: Proposed

## Context

The owner wants labels on books, authors, series, places and lists, both shared within a library
and private to a user. Authors and series are only names typed on each edition (`authors text[]`,
`series_name text`), so there is nothing to attach a label to, and two spellings of one name are two
different things. The owner also wants similar names matched when a book is added, and duplicates
found.

Not goals: biographies or author portraits, external author identifiers, labels in the offline index
or over MCP, telling apart two people with the same name.

## Approaches

- **A. Records created on demand, linked to books by name.** Nothing that writes books changes, but
  a corrected spelling leaves the record behind, and there is nothing to merge.
- **B. Authors and series are records linked to every edition (chosen by the owner).** Renaming and
  merging work. Existing books are converted and every writer of books keeps the links.

## Decision

### Authors and series

New tables `authors` and `series` (display name), `author_names` and `series_names` (every known
spelling, by comparison key, each pointing at one record), `edition_authors` (with order) and
`editions.series_id`.

The catalog service is already the only writer of editions, so scanning, imports, provider refresh,
Hardcover sync and manual edits all link through it.

`editions.authors` and `editions.series_name` stay, holding the records' display names. Search,
offline sync, export and the current API keep working unchanged.

The migration converts existing books, keeping the most frequent spelling as the display name. A
periodic job links editions written by a replica still on the old version.

### Matching names

**Same name, linked automatically.** The comparison key ignores case, accents, punctuation and
spacing, and reads "Doe, Jane" as "Jane Doe" (not before a suffix such as "Jr."). It is one SQL
function, used by the migration and by every write.

**Similar name, suggested only.** A new record is created and the pair is listed as a possible
duplicate. Names are similar when:

- their trigrams are close (`pg_trgm`, already installed), which catches typos;
- they have the same words in another order;
- one abbreviates the other: "J. Doe" and "Jane Doe".

A similar name is never merged without a person, because a wrong merge mixes two authors in every
library and cannot be undone automatically.

Where suggestions appear:

- **Duplicates** screen: each pair with its books, "Merge" or "Not the same". A dismissed pair does
  not come back.
- Editing a book: the author and series fields propose existing names while typing.
- Scanning: when a book brings a new name close to an existing one, the result says so without
  blocking the scan, with a link to Duplicates.

### Merge and rename

The catalog is shared by every library, so **only instance administrators** merge, rename, remove a
spelling or see the Duplicates screen.

A merge asks for confirmation. It moves books, spellings and labels to the record kept, so a later
scan with the old spelling lands on it. It rewrites the names on editions, works and list entries,
and records a change for the offline index of each library concerned. Removing a spelling only
affects books added afterwards.

Everyone else lists only the authors and series of books they can see.

### Labels

A label has a name, a colour from a fixed palette, and exactly one owner: a library (shared) or a
user (private). Names are unique per owner, ignoring case. One link table points at exactly one of:
work, author, series, place, list.

| | Who | On what |
|---|---|---|
| Shared label, create or delete | `instance.write` in that library | |
| Apply to a book, author or series | `instance.write` | one with a book in that library |
| Apply to a place | `place.write` | a place of that library |
| Apply to a list | `list.write` | a list of that library |
| Private label | its owner | anything they can see |

Shared labels are visible to members of their library only. Private labels are visible to their
owner only, and are not reachable by library administrators.

A label on a book covers the work: every edition and copy. Filtering the library by a label also
returns books whose author or series carries it. Labels on places and lists do not spread to books.

### Retention and portability

Authors and series with no book and no label are collected. A labelled work is kept, like a work
with history. Account export includes private labels and the shared labels of administered
libraries. Backup includes the new tables; restoring an older backup rebuilds authors and series
from the books.

## Delivery

1. Author and series records, linking and conversion. Security review (visibility).
2. Similar names, Duplicates screen, merge and rename. Security review (catalog-wide writes).
3. Labels: data, permissions, API, export and backup. Security review.
4. Labels in the interface and the library filter.

## Consequences

Labels survive renames, and author pages become possible. Edition names now exist twice (text and
link), which the single writer and tests must keep in step. Two people with the same name are one
record. Trigram similarity is approximate: the threshold is set by tests on invented names and may
need tuning; very short names will be missed.
