# 0030. Namespace S3 cover files

Date: 2026-11-29
Status: Accepted

## Decision

Store covers under `covers/` beneath the configured S3 prefix, matching the separation of covers from the local file-data root. This supersedes the S3 layout described in ADR 0029. The owner will recreate the instance and explicitly requested no migration path for flat S3 objects.

## Consequences

- Existing flat S3 cover objects are not read or migrated. A deployment using them must start with a fresh store or arrange its own data recovery.
- File-storage migration handles the currently supported cover namespace and refuses unknown file types rather than silently skipping them. A future file type must add explicit support.
- This interface and storage layout change is accepted during 0.x without a major-version trigger.
