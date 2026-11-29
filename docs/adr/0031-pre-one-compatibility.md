# 0031. Pre-1.0 breaking changes and file-data configuration

Date: 2026-11-29
Status: Accepted

## Decision

During `0.x`, breaking changes do not require compatibility layers. Keep Conventional Commit
breaking markers and an explanatory `BREAKING CHANGE:` footer in the resulting squash commit, so
Release Please generates operator-facing release notes. Its existing pre-major setting bumps the
minor version rather than releasing `1.0.0`. Existing data-safety and migration approval rules
continue to apply.

Remove the `BIBLISANN_DATA_DIR` fallback introduced in ADR 0028. Startup rejects that old variable
and `BIBLISANN_COVERS_DIR` so the app cannot silently point at a different file store. Use
`BIBLISANN_FILE_DATA_DIR` for the parent of `covers`. Container and chart defaults use that name.

## Consequences

Operators using an old setting must rename it and verify the file-data directory. Historical ADRs
remain as written. A future release note must also describe the `migrate-covers` removal and S3
cover-key namespace change from ADRs 0029 and 0030.
