# Biblisann

Self-hosted management of a physical book library.

- Where are my books? What do I own? Do I already have this one (offline, in a shop)?
- Have I read it? Have I lent it, or must I give it back?

![The home screen: overdue loans, books being read, recent additions](docs/assets/screenshots/home.png)

## What it does

- Scan barcodes with your phone, even offline, and know at once whether you own the book.
- Browse your library as covers or a list, and see your places as bookshelves.
- Track what you want to read, are reading and have read (re-reads included), with grades.
- Keep lists, series and loans with reminders.
- Share libraries with other people, sign in with passkeys or single sign-on.
- REST API (OpenAPI 3.1) and an MCP server for AI tools.

The interface is in English and French, installs on a phone, and follows your light or dark theme.

| Library | Shelves |
|---|---|
| ![Library shown as a grid of covers](docs/assets/screenshots/library.png) | ![A place drawn as a bookcase with book spines](docs/assets/screenshots/shelves.png) |

| Home on a phone | Shelves in the dark theme |
|---|---|
| <img src="docs/assets/screenshots/phone-home.png" alt="Home screen on a phone" width="260"> | <img src="docs/assets/screenshots/phone-shelves-dark.png" alt="Shelves on a phone, dark theme" width="260"> |

![The reading screen: books in progress, waiting and finished year by year](docs/assets/screenshots/reading.png)

All books, authors and people in these screenshots are invented.

**Status:** `0.x`. Expect breaking changes between releases; see `CHANGELOG.md` and `docs/roadmap.md`.

## Quick start

```bash
make dev   # PostgreSQL + Biblisann with Docker Compose, http://localhost:8080
make check # every gate, same as CI
```

Install and configuration: `docs/user/`. Architecture: `docs/dev/architecture.md`.

## For humans

- Product requirements: `docs/spec.md`
- Plan: `docs/roadmap.md`
- Decisions: `docs/adr/`

## For AI agents

Start with `AGENTS.md`. Launch prompts are in `docs/prompts/`.

## Container images

Releases follow SemVer and Conventional Commits; a release PR is maintained automatically (`docs/dev/versioning.md`). When it is merged, images are published to GitHub Container Registry as `ghcr.io/<owner>/biblisann`, signed with cosign and shipped with SBOM and provenance attestations (`.github/workflows/publish.yml`).

## License

GNU AGPL-3.0-or-later, see `LICENSE`.
