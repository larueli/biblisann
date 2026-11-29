# 0029. Remove the legacy cover migration command

Date: 2026-11-29
Status: Accepted

## Decision

Supersede the compatibility-alias decision in ADR 0028: remove `migrate-covers` and use `migrate-file-data` for file-storage migration. This deliberately changes the command interface while the project is in its 0.x phase, at the owner's request.

## Consequences

Existing scripts must switch to `migrate-file-data`; storage locations and file contents do not change. Local covers remain under the file-data root's `covers` subdirectory, while S3 objects remain directly under the configured S3 prefix. A future S3 namespace change needs an explicit migration plan.
