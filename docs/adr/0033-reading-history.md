# 0033. Reading history

Date: 2026-12-25
Status: Accepted when this record is merged

## Context

`reading_states` holds one row per user and work: a status and one pair of dates. Reading a book
again overwrites the earlier dates. The owner wants to track what they want to read, are reading
and have read, keep re-reads with their own dates, and see it on one screen with figures.

Not goals: page or percentage progress, anything social, sending history to Hardcover.

## Approaches

- **A. Add a history table beside `reading_states` (chosen).** Only adds to the schema. Sync,
  garbage collection, export and statistics keep a current status to read. The cost is keeping two
  tables in step.
- **B. Replace `reading_states` with the history.** One source of truth, but it changes sync,
  export, backup and statistics at once, and dropping the table needs a second release.
- **C. Keep finish dates only.** Smallest, but a re-read gets no start date.

## Decision

### Data

A `readings` table: `id`, `user_id`, `work_id`, `status` (`reading`, `read`, `abandoned`),
`started_on`, `finished_on` (both optional), `created_at`, `updated_at`. At most one `reading`
entry per user and work (partial unique index). Wanting to read a book is not a reading and stays
a status only. Both foreign keys cascade, so deleting an account deletes its history.

The migration creates one entry for every existing `reading`, `read` or `abandoned` state. Earlier
re-reads cannot be recovered.

### Rules

`reading_states` stays the current status. The reading service is the only writer of both tables
and updates them in one transaction, so the web, MCP, imports and Hardcover sync follow the same
rules.

| Action | Effect on the history |
|---|---|
| Set **Reading** | Keeps the open entry, or starts one. After a finished entry this is a re-read. |
| Set **Read** or **Abandoned** | Closes the open entry. With none, adds a finished entry. |
| Repeat a status already set | Adds nothing. An entry with the same status and finish date is never added twice, so re-imports and sync replays are harmless. |
| Set **To read**, or clear the status | Discards the open entry only. Finished entries stay. |

A past reading can be added, re-dated or deleted by hand. The current dates follow the most recent
entry. Deleting the last `read` (or `abandoned`) entry of a book whose status is `read` (or
`abandoned`) clears the status.

Garbage collection must treat a work with history as used. Without this, clearing a status would
let the collector remove the book and the cascade would delete its history.

### API

Own data only; another user's entry answers 404. Same token scopes as reading status today.

- `GET /v1/me/readings`: entries, newest first, paginated, filtered by status and year.
- `POST /v1/works/{id}/readings`, `PATCH` and `DELETE /v1/me/readings/{id}`.
- Statistics: `read_per_year` counts entries, so a re-read counts again; a new `works_read` counts
  distinct books. `by_status` is unchanged.
- Reading lists and entries gain an optional `instance_id` and `cover_id` of a copy the caller may
  see, under the same access rules as the library. A book no longer in any such library shows a
  drawn cover and no link.

### Screens

- **Reading** (`/reading`): In progress, Want to read, Finished (grouped by year, with dates),
  Abandoned, and the yearly figures.
- The book page lists that book's readings, each editable and removable.
- Phone bar: Home, Library, Scan, Reading, More. Shelves moves under More.

### Portability

- Account export adds the history entries; importing an older export still works.
- Backup includes the table. Restoring a backup made before it existed rebuilds the entries from
  the restored statuses, as the migration does.

## Delivery

1. Migration, service rules, API, export and backup. Needs a security review (access rules on the
   copy lookup).
2. Reading screen, book page and navigation.

## Consequences

Statistics and dates become truthful for re-reads. Two tables must agree, which the single writer
and tests on the rules above are there to guarantee. During a rolling upgrade, a status changed by
a replica still on the old version is not recorded in the history. Hardcover keeps syncing only the
current status, so a re-read done there appears here as one status change.
