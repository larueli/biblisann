-- name: UpsertReadingState :one
INSERT INTO reading_states (user_id, work_id, status, started_on, finished_on)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id, work_id) DO UPDATE
SET status = EXCLUDED.status, started_on = EXCLUDED.started_on, finished_on = EXCLUDED.finished_on, updated_at = now()
RETURNING *;

-- name: GetReadingState :one
SELECT * FROM reading_states WHERE user_id = $1 AND work_id = $2;

-- name: DeleteReadingState :exec
DELETE FROM reading_states WHERE user_id = $1 AND work_id = $2;

-- name: ListReadingStates :many
SELECT r.work_id, r.status, r.started_on, r.finished_on, w.title, w.authors
FROM reading_states r JOIN works w ON w.id = r.work_id
WHERE r.user_id = $1 AND ($2::text = '' OR r.status = $2::text)
ORDER BY r.updated_at DESC LIMIT $3;

-- name: UpsertGrade :one
INSERT INTO grades (user_id, work_id, grade, comment) VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, work_id) DO UPDATE SET grade = EXCLUDED.grade, comment = EXCLUDED.comment, updated_at = now()
RETURNING *;

-- name: GetGrade :one
SELECT * FROM grades WHERE user_id = $1 AND work_id = $2;

-- name: DeleteGrade :exec
DELETE FROM grades WHERE user_id = $1 AND work_id = $2;

-- name: ListExternalGrades :many
SELECT * FROM external_grades WHERE work_id = $1 ORDER BY source;

-- name: UpsertExternalGrade :exec
INSERT INTO external_grades (work_id, source, grade, scale, votes, url) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (work_id, source) DO UPDATE SET grade = EXCLUDED.grade, scale = EXCLUDED.scale, votes = EXCLUDED.votes,
  url = EXCLUDED.url, fetched_at = now();

-- name: ReadingCounts :many
SELECT status, count(*)::int AS n FROM reading_states WHERE user_id = $1 GROUP BY status;

-- name: ReadPerYear :many
-- Every finished reading counts, so a re-read counts again.
SELECT extract(year FROM finished_on)::int AS year, count(*)::int AS n
FROM readings WHERE user_id = $1 AND status = 'read' AND finished_on IS NOT NULL
GROUP BY 1 ORDER BY 1 DESC;

-- name: CountWorksRead :one
SELECT count(DISTINCT work_id)::int FROM readings WHERE user_id = $1 AND status = 'read';

-- name: AverageGrade :one
SELECT coalesce(avg(grade), 0)::float8 AS average, count(grade)::int AS graded FROM grades WHERE user_id = $1 AND grade IS NOT NULL;

-- name: GetAnyISBNOfWork :one
SELECT isbn13 FROM editions WHERE work_id = $1 AND isbn13 IS NOT NULL ORDER BY created_at LIMIT 1;

-- name: ExternalGradeCandidates :many
-- Works with an ISBN that are due for a (re)check at a rating source, never-checked ones first.
SELECT w.id AS work_id,
       (SELECT e.isbn13 FROM editions e WHERE e.work_id = w.id AND e.isbn13 IS NOT NULL ORDER BY e.created_at LIMIT 1)::text AS isbn13
FROM works w
LEFT JOIN external_grade_checks c ON c.work_id = w.id AND c.source = $1
WHERE EXISTS (SELECT 1 FROM editions e WHERE e.work_id = w.id AND e.isbn13 IS NOT NULL)
  AND (c.work_id IS NULL
    OR (c.status = 'ok'    AND c.checked_at < now() - make_interval(days => $2::int))
    OR (c.status = 'none'  AND c.checked_at < now() - make_interval(days => $3::int))
    OR (c.status = 'error' AND c.checked_at < now() - make_interval(mins => LEAST(c.attempts * 30, 1440))))
ORDER BY c.checked_at NULLS FIRST, w.created_at
LIMIT $4;

-- name: RecordExternalGradeCheck :exec
INSERT INTO external_grade_checks (work_id, source, status, attempts) VALUES ($1, $2, $3, CASE WHEN $3 = 'error' THEN 1 ELSE 0 END)
ON CONFLICT (work_id, source) DO UPDATE
SET checked_at = now(), status = EXCLUDED.status,
    attempts = CASE WHEN EXCLUDED.status = 'error' THEN external_grade_checks.attempts + 1 ELSE 0 END;

-- name: DeleteExternalGrade :exec
DELETE FROM external_grades WHERE work_id = $1 AND source = $2;

-- name: ExportReading :many
SELECT r.status, r.started_on, r.finished_on, e.isbn13, e.title, e.authors
FROM reading_states r JOIN LATERAL (SELECT * FROM editions WHERE work_id = r.work_id ORDER BY created_at LIMIT 1) e ON true
WHERE r.user_id = $1 ORDER BY r.updated_at, r.work_id;

-- name: ExportGrades :many
SELECT g.grade, g.comment, e.isbn13, e.title, e.authors
FROM grades g JOIN LATERAL (SELECT * FROM editions WHERE work_id = g.work_id ORDER BY created_at LIMIT 1) e ON true
WHERE g.user_id = $1 ORDER BY g.updated_at, g.work_id;

-- name: LockReading :exec
-- Serialises the changes of one user to their reading status and history.
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg('key')::text, 0));

-- name: OpenReading :one
SELECT * FROM readings WHERE user_id = $1 AND work_id = $2 AND status = 'reading';

-- name: LatestReading :one
SELECT * FROM readings WHERE user_id = $1 AND work_id = $2 AND status = $3
ORDER BY coalesce(finished_on, started_on) DESC NULLS LAST, created_at DESC, id DESC LIMIT 1;

-- name: ReadingFinishedOn :one
SELECT * FROM readings WHERE user_id = $1 AND work_id = $2 AND status = $3
  AND finished_on IS NOT DISTINCT FROM sqlc.narg('finished_on')::date
ORDER BY created_at, id LIMIT 1;

-- name: GetReading :one
SELECT * FROM readings WHERE id = $1 AND user_id = $2;

-- name: InsertReading :one
INSERT INTO readings (user_id, work_id, status, started_on, finished_on) VALUES ($1, $2, $3, $4, $5) RETURNING *;

-- name: ChangeReading :one
UPDATE readings SET status = $3, started_on = $4, finished_on = $5, updated_at = now()
WHERE id = $1 AND user_id = $2 RETURNING *;

-- name: RemoveReading :exec
DELETE FROM readings WHERE id = $1 AND user_id = $2;

-- name: RemoveOpenReading :exec
DELETE FROM readings WHERE user_id = $1 AND work_id = $2 AND status = 'reading';

-- name: ListReadings :many
-- Newest first. The sort day is the finish date, else the start date, else the day of recording.
SELECT r.id, r.work_id, r.status, r.started_on, r.finished_on, w.title, w.authors,
       coalesce(r.finished_on, r.started_on, (r.created_at AT TIME ZONE 'UTC')::date)::date AS sort_day
FROM readings r JOIN works w ON w.id = r.work_id
WHERE r.user_id = sqlc.arg('user_id')
  AND (sqlc.arg('status')::text = '' OR r.status = sqlc.arg('status')::text)
  AND (sqlc.arg('year')::int = 0 OR extract(year FROM r.finished_on)::int = sqlc.arg('year')::int)
  AND (sqlc.narg('work_id')::uuid IS NULL OR r.work_id = sqlc.narg('work_id')::uuid)
  AND (coalesce(r.finished_on, r.started_on, (r.created_at AT TIME ZONE 'UTC')::date), r.id)
      < (sqlc.arg('before_day')::date, sqlc.arg('before_id')::uuid)
ORDER BY sort_day DESC, r.id DESC
LIMIT sqlc.arg('row_limit')::int;

-- name: ExportPastReadings :many
SELECT r.status, r.started_on, r.finished_on, e.isbn13, e.title, e.authors
FROM readings r JOIN LATERAL (SELECT * FROM editions WHERE work_id = r.work_id ORDER BY created_at LIMIT 1) e ON true
WHERE r.user_id = $1 AND r.status <> 'reading' ORDER BY r.created_at, r.id;
