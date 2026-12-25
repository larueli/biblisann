# UX review and redesign plan

Reviewed on a demo instance with invented data, in English, light theme, at 390 px and 1440 px wide.
Not reviewed: French, dark theme, camera scanning, password reset, invitation and OAuth consent
screens. No accessibility audit was run.

## Findings

High: blocks or hides a common task.

1. A book cannot be opened. There is no book page: reading status, grade, lending and catalog
   editing are stacked inside a collapsed line under each book.
2. That panel mixes personal data (status, grade), lending and administrator catalog editing.
3. Nothing lists what I want to read, am reading or have read, although the API already offers it
   (`/v1/me/reading`, `/v1/me/stats`).
4. The library has search only: no filter, sort or grid of covers.

Medium: slows people down.

5. The header spends a full row on language, email and sign out on every screen. At 390 px the
   navigation wraps to two lines and "Sign out" wraps.
6. Shelves and Places are two entries for one idea. Shelves is empty until places are created on
   the other screen, and explains this in a paragraph.
7. Settings is one very long page (about seven phone screens) mixing my account, sharing,
   administration and backup, with account deletion in the middle.
8. Empty screens say there is nothing, without offering the next step.
9. On a wide screen the content stays in a narrow column.
10. The wishlist only accepts a typed title.

Low.

11. On the account creation form, the passkey sign-in button looks as important as the main button.
12. The ISBN is as prominent as the author in the list.

## Direction

An original design. The dashboard layout common to self-hosted tools is the reference: persistent
navigation with icons, cards, cover grids, a few figures on the home screen, one accent colour, and
light and dark themes.

- Navigation: bottom bar on phones, side bar on wide screens. Five entries: Home, Library, Scan,
  Reading, More. Lists, loans, places and settings move under More on phones.
- Home: currently reading, recently added, overdue loans, reading figures.
- Library: cover grid or list, filters (status, label, author, place), sort. Covers that are missing
  get a generated one with the title.
- Book page: cover, details, one-tap reading status, then lending, grade and labels. Catalog editing
  behind a separate "Edit" action.
- Shelves: the existing spine view becomes the way to see places, with cover-coloured spines and
  place management on the same screen.
- Settings: split into Account, Sharing, Data and Administration.

## Delivery, one pull request each

1. Theme and application shell (navigation, header, empty states).
2. Library grid and book page.
3. Shelves and places.
4. Home screen and settings split.
5. Reading history: several readings per book with their own dates (migration that only adds).
6. Labels on books, authors, series, places and lists, both shared per library and private per
   user. Authors become records; today they are names on a book.

Labels and reading history need their own ADR before code.
