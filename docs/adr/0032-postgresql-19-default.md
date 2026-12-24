# 0032. PostgreSQL 19 shipped, 18 still supported

Date: 2026-12-24
Status: Accepted

## Context

ADR 0023 recorded that the suite passed on PostgreSQL 18 and 19, but only by hand, and the Compose
files shipped 18. A PostgreSQL major version cannot open the data directory of an older one.

## Decision

- The Compose files, the tests and the end-to-end script use PostgreSQL 19.
- 18 stays the oldest supported version. CI runs the Go tests on it (`postgres-min` job).
- Existing Compose installs move with a documented dump and restore. The volume keeps its name, so
  an install that skips the steps fails to start instead of coming up empty.
- Dependabot does not propose PostgreSQL major versions. A new one is adopted by hand, with upgrade
  steps.

## Consequences

The change is breaking for operators of the Compose files: they must upgrade the database or keep
the 18 image.
