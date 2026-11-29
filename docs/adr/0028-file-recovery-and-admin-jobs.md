# 0028. File recovery and administrator job controls

Date: 2026-11-29
Status: Accepted

## Decision

- Replace the report-only weekly cover check in ADR 0023 with bounded, best-effort repair followed by reporting. Rebuild missing thumbnails from a verified full image; fetch a missing full image only through permitted providers and the SSRF-safe client, and restore it under its content-addressed key only when the re-encoded hash matches. Missing sources, changed images, custom uploads and unavailable providers can leave files unrecovered. The on-demand `covers-check` remains report-only. Backups are still required.
- Instance administrators can enqueue the same bounded periodic background jobs through the web UI and API. Event-specific notification deliveries originate from their triggering operation; administrators can retry existing failed deliveries rather than fabricate messages. A retry may duplicate deliveries to channels that succeeded during a partially failed attempt. Existing worker availability and authorization checks apply.
- `migrate-file-data` names the storage copy operation; `migrate-covers` remains a compatibility alias. Covers are the currently supported file data. To avoid silent omissions before future file types have migration support, unknown source files or objects cause migration to fail. PostgreSQL is separate.
- `BIBLISANN_FILE_DATA_DIR` names the local file-data root. `BIBLISANN_DATA_DIR` remains a fallback, including for existing image defaults; the new setting takes precedence when both exist.

## Consequences

- A file check can make bounded outbound provider requests and may need multiple runs. It respects provider configuration and does not guarantee recovery.
- File-data migration is not a live synchronization mechanism. Stop writes during a copy, verify the destination before switching backends and retain backups.
