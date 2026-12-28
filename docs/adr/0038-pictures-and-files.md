# 0038. Pictures and files of copies and places

Date: 2026-12-28. Status: accepted.

## Context

The owner wants the back cover and spine of their copies, and any file (receipt, list, scan) kept with a copy or a place. Files uploaded by one member and opened by another are a way to attack that member.

## Decision

- Any type is accepted. What decodes as JPEG, PNG or GIF is encoded again as a JPEG, without metadata, and may be shown. Everything else is stored as received and served only as `application/octet-stream` with `Content-Disposition: attachment`, `nosniff` and `Content-Security-Policy: sandbox`. The type the client declares is never used.
- The operator bounds the size of a file, the total per library and the allowed extensions (`BIBLISANN_FILE_*`). The server receives at most two uploads at a time, since each is held in memory.
- Reading needs `library.read`; adding and removing needs `instance.write` for a copy and the place permission for a place.
- Content lives beside the covers in the file storage, under its SHA-256 with a `.file` suffix, once per content. Rows in `attachments` point at `blobs`; the garbage collection removes blobs nothing points at.
- `biblisann backup` includes them. Files are not exposed over MCP or in public shares.

## Consequences

- A member can still upload something harmful that another member downloads and opens. There is no virus scanning.
- Library and account exports do not carry files yet.
- The same storage directory and `migrate-file-data` command cover both, so deployments need no new volume.
