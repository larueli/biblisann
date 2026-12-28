# Handoff

Read at the start of every session, rewrite at the end. Keep it under 60 lines. This file is how a different tool or model continues without chat history.

## Current slice and task

Slices 0, 1, 2 and 3 are implemented on `main` (committed directly on `main` at the owner's request; nothing is pushed, the GitHub repository does not exist yet). What remains is validation on real devices and services, the web screens listed in the roadmap, and the GitHub-side setup of Slice 0.

## Done since last handoff

- Slice 1: accounts, catalog, providers, covers, libraries, search, offline index sync and outbox, scanner, e2e.
- Slice 2: sharing and profiles, reading status and grades, lists and series, loans, River jobs and notifications, ICS, tokens, MCP, backup/restore, S3 storage, Goodreads import, inventory, QR labels.
- Slice 3: OIDC, TOTP and recovery, password reset, passkeys, SCIM, OAuth server for MCP, extra providers and addons, Hardcover ratings, OPDS, Valkey rate limiting.
- Follow-up: StoryGraph and LibraryThing importers, Hardcover bulk refresh job (rate limit, retry, 3-day refresh), library/account export and import, account deletion, session and OAuth grant revocation, admin user management, S3 tested with RustFS.
- Follow-up 2: garbage collection (`biblisann gc`, daily), probe routes, Prometheus and OpenTelemetry, self-hosted API docs at `/docs/`, `/v1/about` and footer, `oasdiff` CI gate, two-way Hardcover sync per user, PostgreSQL 19 tested.
- Follow-up 3: web screens for sharing, profiles, groups and SCIM token; Web Push in the browser (custom service worker); shelf view; OAuth refresh-token family revocation.
- Security audit fixes (ADR 0025); open audit follow-ups are at the end of the roadmap.
- Follow-up 4 (ADR 0026, commits fd9836f..4e62c8e on `main`, not pushed): Helm metrics token as a file plus kubeconform/kube-linter (`make helm-check`), step-up authentication (5 minutes, single-use when the OIDC provider sends no `auth_time`), admin-set passwords and no self-service password for SSO-only accounts, loans shared by every `loan.write` member, invitations for unknown addresses (instance administrators only, confirmed in the UI), catalog administration (edit, refresh, exclude from refreshes, delete), email channel confirmation by code plus `BIBLISANN_EMAIL_DAILY_CAP`, per-user request quota with `RateLimit` headers (`BIBLISANN_API_RATE_LIMIT`) and a paced bulk ISBN list, TypeScript 7 plus shadcn/ui.
- ADRs 0011 to 0026, user docs (first run, organise, security, install, configuration), `docs/dev/addons.md`.

## In progress

- `feat/attachments` (stacked on statistics, ADR 0038): back cover and spine photos and files on copies and places.
- After the owner's Livrotheque comparison, in order: edit and remove a copy; format and price on the copy (`feat/copy-price`, stacked on it); statistics (`feat/library-stats`, stacked); back cover and spine photos, and files on copies and places (configurable size and types, download only); contributors (translator, illustrator and others), release date precision, language and publisher editing. Owner decided: anyone who can edit a library holding the book may change this shared book data (needs an ADR).
- `fix/bnf-roles`: translators and preface writers are no longer imported as authors (BnF and MARC 21), and BnF publisher and year are read from field 214. Books already imported keep their authors until refreshed. BnF also gives relator roles, list price (010$d), binding (010$b) and original language (101$c): use them in the contributors slice.
- `feat/edit-book-details` (ADR 0039, merged): editors of a library holding a book correct its details (browser session only, not tokens). Next in this stack: release date precision, contributors, list price.
- `feat/release-date`: optional month and day beside the publication year (migration 00034), filled by Open Library, Google Books and add-ons when they give them (BnF and MARC give the year only). Merged.
- `feat/contributors` (ADR 0040, migration 00035): translator, illustrator and other roles, linked to author records. Not in search, offline copy or MCP. Merged.
- `feat/list-price` (migration 00036): the publisher's price of an edition, from BnF 010$d or typed in; not used in statistics. This ends the Livrotheque list.
- `feat/export-files`: library and account exports carry attached files; imports restore them and count the refused ones; the archive import cap grows by one library's file allowance. Open as PR #78.
- `feat/spine-photos` (stacked on exports): turn and crop step for back cover and spine photos; shelves draw spine photos, with a per-device switch.
- UI redesign following `docs/dev/ux-review.md`: steps 1 to 4 merged. Filters and sorting are left for steps 5 and 6, when there is something to filter on. Step 5 (ADR 0033, reading history) merged. Step 6 (ADR 0034, four PRs): author and series records merged; similar names, the Authors and series screen (`/names`), merge and rename merged; labels data, permissions, API, export and backup merged; the labels screens and library filter on `feat/labels-ui`, which completes step 6. Known limits: a shelf shows 200 books per place (no cursor on that API path); a single sign-on step-up returns to Settings > Account whatever tab started it.
- Agents may work in the current checkout; `docs/agents.md` explains optional worktrees, all five roles and delegation for both tools. Codex defaults to low reasoning effort and selective delegation to reduce usage.

- PRs #12 and #14 merged. PR #13 incorporates their changes and awaits GitHub checks. The release PR remains open.
- Operator CLI manages existing accounts and revokes password sessions and pending credentials. OIDC provider examples remain untested against live instances.
- Cover recovery, file-data migration, storage settings and PostgreSQL connection options are documented; see ADRs 0028–0031.

- The Compose environment example lists application settings and defaults and explains the required version and secret files. The application secret key is optional outside this Compose setup, but required for TOTP.

- OIDC-created first accounts now receive administrator status under the same registration lock as local accounts. A configured OIDC administrator group remains authoritative at sign-in.

- GitHub security alerts were triaged on `fix/github-security-alerts` in the primary checkout at the owner's request. CodeQL #2 and #3 are addressed by bounding SCIM pagination offsets for Users and Groups. CodeQL #1 is a false positive because the startup logger uses `Config.LogValue`, which excludes the reported secrets.
- The eight open Dependabot alerts match installed versions, but their vulnerable paths are inapplicable here. Workbox passes fixed build-time globs to minimatch (#12). Stoplight Elements ships a prebuilt client-only HashRouter viewer of the generated OpenAPI document (#8, #9). The shipped bundle contains Lodash 4.18.1 and excludes the Postman dynamic-variable generators and Sentry SDK flagged by the lockfile (#4–#7, #10). GitHub reported no open secret-scanning alerts. Alert states were left untouched.
- Security-audit fixes were made in the primary checkout at the owner's explicit request (ADR 0027). Imports use a shared transaction, backup downloads use step-up, traces omit request details, and release verification guidance is narrowed. Independent review and `make check` passed.
- Remaining limits: imported covers are stored best-effort after the database commit; registration capacity can be unavailable for the 24-hour client grace period. The exact image-signature identity must be confirmed on the first real release and republish.
- Logical backup v1 restore is refused; v2 preserves identity factors and requires the original key for TOTP. Existing email addresses default unverified, existing shares remain and need review; old SCIM accounts may need administrator-assisted recovery. Unscoped offline queues remain on disk but are not automatically replayed.

- PR #29 (dependencies, Go 1.27.5, PostgreSQL 19 in Compose with upgrade steps, ADR 0032) is merged and 0.3.0 released. `scripts/check-helm.sh` now skips the CloudNativePG `Cluster`, whose schema lookup made CI fail on network errors.

- Sign-up is offered only when the server accepts it (`GET /v1/auth/registration`); it was shown even with closed registration.

## Next

0. Review the remaining operational limits above.

0b. Release Please now excludes the component from tags and the first-release pin is removed. The initial GitHub Release has the incorrect tag `biblisann-v0.1.0`; correct it to `v0.1.0` at the same commit before publishing artifacts and verify the next release finds it. An attempt to create the corrected tag through the GitHub API returned HTTP 422 without a reason; a subsequent read showed only the old tag. Investigate tag rules and permissions before retrying.

1. Human, in order (`docs/dev/github.md`): create the `release` and `publish` environments (branch rule `main`), store the new App key as a `release` environment secret and delete the old repository secret and key, create the tag ruleset, push `main`, check CI is green (the earlier `e2e` failures are fixed locally), protect `main`, then merge the release PR that release-please opens. Dependabot has opened 5 PRs (#1 to #5): after the push, ask Dependabot to rebase them, then merge the ones whose CI is green, one at a time.
2. Real-world validation list in `docs/roadmap.md` (open decisions): phone scanning first.
3. Decide `1.0.0` timing (roadmap, "Version policy").

## Gotchas and decisions not yet in an ADR

- **RAM**: the host has no swap. Run Go tests with `-p 1` (or 2) and `GOMEMLIMIT`; `make test`/`make lint` already do. Do not run two `make check` at once. Never `pkill -f` a pattern that matches your own shell command.
- `node` on this machine is a bun shim: use `PATH=/usr/bin:$PATH` for web tooling.
- Tests start one small PostgreSQL container per package (`internal/dbtest`); Docker must be running.
- The web app uses TypeScript 7; `openapi-typescript` runs with TypeScript 5.9 in `web/tools/openapi-gen` (separate lockfile, installed by `pnpm run generate:api`). pnpm refuses releases younger than 24 h.
- `make generate` regenerates sqlc, `api/openapi.json` and the web client; the pre-push hook fails if they are stale.
- Migrations 00002 to 00008 were edited freely before any release; from the first release they are immutable.
- Huma does not flatten embedded structs in schemas: inline fields in response types.
- Migrations 00015 to 00019 (step-up, single-use step-up, invitations, edition sync flag, channel confirmation) are new since the last handoff and still editable until the first release.
- Not verified against real services: OIDC step-up (`auth_time` handling) with a real provider, SMTP delivery of invitation and confirmation mails, the RateLimit header draft against real clients.
- Archive imports read the request as it arrives (`archiveUpload` in `internal/api`, bounded in `guardImports`); covers are spooled to disk, NDJSON entries are held in memory.
- Decisions the owner did not spell out and that are my choices: catalog edits were administrators only (now ADR 0039); email confirmation uses a code, not a link; quotas are request-based only (no storage quota).

## Latest (2026-12-27)

ADR 0036. Rules (#53), books to read or get (#54) and add by title and author (#56) are merged. Shelf photos (`internal/photo`, `web/src/features/photo`, `BIBLISANN_LLM_VISION_MODEL`, migration 00031) are merged (#57). Consent is per photo (the request names the host shown), with 20 photos per user per day. The bookcase view (`Case` in `web/src/features/shelves/Bookcase.tsx`) completes the ADR: any place holding places gets its own case, whatever its `kind`, which the web app does not set. Image resizing now bounds its working memory (`sharpBudget` in `internal/imaging`). The model adapters, image requests included, were tested against fakes only, never a live model. The Helm chart takes the `LLM_*` and `SHOP_URL` settings through `extraEnv`. Every setting is listed in `docs/user/configuration.md` and `docs/user/biblisann.env.example`, checked by `internal/config/docs_test.go`; `deploy/compose/.env.example` is older and was not updated (agents may not read it).

The PWA opens offline as the last signed-in user (`web/src/offline/remember.ts`, no token stored); scanning works, other screens need the server, and there is no offline search by title yet. Not tried on a real phone.

Two web fixes followed (branch `fix/shelves-duplicate-button`): sign-out now loads `/login`
(before, the page changed only at the next click), and the Shelves screen no longer keeps one more
labels button each time the place is changed (two siblings shared a React key). Then, on `feat/shelves-levels` and chosen by the owner: Shelves is walked level by level (cards,
breadcrumb, `?place=` in the address) instead of one drop-down; menus indent places by level.
On `feat/type-a-book` (stacked on it): a form on the Scan screen to type a book in, keeping a valid
ISBN. The owner wants cover OCR only to fill that form, never to search; the phone's own text scanning
was too clumsy for them. On `feat/cover-reading` (stacked on it): ADR 0037, PaddleOCR models run
with `onnxruntime-web` on the device, built into the binary. Not tried on real phone photos.

## Commands that matter right now

- `make check` (slow: tests with containers), `make build`, `make dev`, `make e2e`, `make generate`, `make docs`
