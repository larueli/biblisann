# 0039. Library editors correct shared book details

Date: 2026-12-28. Status: accepted. Changes the manual-edit rule of ADR 0026 (item 1).

## Context

Book details are shared by every library (ADR 0008), and only an instance administrator could change them by hand. People cataloguing their own books hit wrong or missing details and could not fix them. The owner chose to let library editors do it.

## Decision

- `PATCH /v1/editions/{id}` is allowed to instance administrators and to anyone holding `instance.write` in a library with a copy of the edition: the same people who may ask for a provider refresh.
- Only from a signed-in browser session. API, OAuth and MCP tokens are refused, so a script or a language model working on untrusted text cannot rewrite what other people see.
- Edited fields are locked against provider refreshes, as before. A change is sent to the offline copy of every library holding the book.
- Excluding a book from refreshes and deleting it stay with instance administrators.
- Each edit is logged with the user and edition identifiers.

## Consequences

- One library's editor changes what every other library sees. Nothing keeps the previous value or asks the others.
- The permission is weak against a hostile account: anyone who may create a library can add a copy of a known ISBN and then edit that book. Servers open to people who do not trust each other should weigh this; restricting registration is the available control.
- An undo history, or per-library overrides, would be the next step if this causes trouble.
