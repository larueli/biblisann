-- name: CountPhotoRead :execrows
-- Takes one of the day's photo reads. No row changes when none is left.
INSERT INTO photo_reads AS p (user_id, asked) VALUES (sqlc.arg('user_id'), 1)
ON CONFLICT (user_id) DO UPDATE SET
    asked = CASE WHEN p.asked_on = current_date THEN p.asked + 1 ELSE 1 END, asked_on = current_date
WHERE p.asked_on <> current_date OR p.asked < sqlc.arg('daily')::int;
