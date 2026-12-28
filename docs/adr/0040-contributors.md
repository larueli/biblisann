# 0040. Contributors are author records with a role

Date: 2026-12-28. Status: accepted. Extends ADR 0034.

## Context

A book names more people than its authors: translators, illustrators, colorists, cover artists, preface writers, editors. Until now providers' translators and preface writers were dropped, and the others were listed as authors.

## Decision

- `edition_contributors` links an edition to an author record with a role: `translator`, `illustrator`, `colorist`, `cover_artist`, `preface`, `editor`, or `other` with a label. Names are not copied into the edition: renaming or merging a record applies to every role.
- Authors are unchanged: statistics, recommendations, sorting and search keep counting authors only.
- From providers that give relator codes (BnF, MARC 21): translators and preface writers are contributors only; illustrators are contributors and authors, since on a comic album they are one of the authors; colorists, cover artists and editors are contributors, and authors only when nobody else is.
- Editing and refreshing follow the other book details (ADR 0039): the list is replaced as a whole, and locked once edited by hand.

## Consequences

- A book cannot yet be found by searching a translator's name, and contributors are not in the offline copy or in MCP answers.
- Books already in the catalog get contributors when refreshed or edited; authors imported earlier are not moved.
