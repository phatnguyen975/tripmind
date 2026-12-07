-- name: LockActivityMember :one
-- Locks the account row against a concurrent suspension until the transaction
-- ends, and finds nothing unless the account is an active member. A save, on
-- every attempt, and a check-in take this lock before any activity row. Removal
-- does not take it: DeleteSavedPlace runs on its own and only deletes the
-- account's entry.
SELECT id
FROM accounts
WHERE id = sqlc.arg(account_id) AND role = 'member' AND status = 'active'
FOR SHARE;

-- name: FindReleaseSavedPlaceFacts :one
-- Display facts of one place of one release with its first approved image. No
-- row means the release does not hold the place, which is also how a check-in
-- tests it. Both keys come from the caller: the release it resolved and the
-- place.
SELECT cp.place_id AS id, cp.name_vi, cp.name AS name_en,
    cp.category AS type_code, cp.category_vi AS type_label_vi, cp.district,
    img.object_key AS image_object_key, img.author AS image_author, img.license AS image_license,
    img.license_url AS image_license_url, img.source_page_url AS image_source_page_url
FROM checked_places cp
LEFT JOIN place_images img
    ON img.release_id = cp.release_id AND img.place_id = cp.place_id
    AND img.position = (
        SELECT min(first.position) FROM place_images first
        WHERE first.release_id = cp.release_id AND first.place_id = cp.place_id)
WHERE cp.release_id = sqlc.arg(release_id) AND cp.place_id = sqlc.arg(place_id)::text;

-- name: InsertSavedPlace :one
-- Adds the place to the account's want-to-go list. It returns no row when the
-- place is already saved, including when a concurrent request saved it first.
INSERT INTO saved_places (account_id, place_id, saved_at)
VALUES (sqlc.arg(account_id), sqlc.arg(place_id)::text, sqlc.arg(saved_at))
ON CONFLICT (account_id, place_id) DO NOTHING
RETURNING saved_at;

-- name: FindSavedAt :one
-- Reads the original saved time in a statement of its own, so a concurrent
-- winner that committed after the insert began is visible.
SELECT saved_at
FROM saved_places
WHERE account_id = sqlc.arg(account_id) AND place_id = sqlc.arg(place_id)::text;

-- name: DeleteSavedPlace :exec
-- Removes the account's entry for the place. A missing row is not an error.
-- It reads no release, so removal works for a retired place and while no
-- release is active.
DELETE FROM saved_places
WHERE account_id = sqlc.arg(account_id) AND place_id = sqlc.arg(place_id)::text;

-- name: ListSavedPlaces :many
-- One page of the account's want-to-go list, most recently saved first and
-- then by place identifier, after an optional keyset position. Each entry
-- takes its facts from the active release when that holds the place and
-- otherwise from the most recently published release that does, so a retired
-- place keeps its latest facts. It reads no active release: with none active,
-- every entry is unavailable. The account comes from the caller.
SELECT sp.place_id AS id, sp.saved_at,
    facts.name_vi, facts.name_en, facts.type_code, facts.type_label_vi, facts.district,
    facts.is_active AS available,
    img.object_key AS image_object_key, img.author AS image_author, img.license AS image_license,
    img.license_url AS image_license_url, img.source_page_url AS image_source_page_url
FROM saved_places sp
CROSS JOIN LATERAL (
    SELECT cp.release_id, cp.name_vi, cp.name AS name_en, cp.category AS type_code,
        cp.category_vi AS type_label_vi, cp.district, r.is_active
    FROM checked_places cp
    JOIN checked_releases r ON r.id = cp.release_id
    WHERE cp.place_id = sp.place_id
    ORDER BY r.is_active DESC, r.published_at DESC, r.id
    LIMIT 1
) facts
LEFT JOIN place_images img
    ON img.release_id = facts.release_id AND img.place_id = sp.place_id
    AND img.position = (
        SELECT min(first.position) FROM place_images first
        WHERE first.release_id = facts.release_id AND first.place_id = sp.place_id)
WHERE sp.account_id = sqlc.arg(account_id)
    AND (
        sqlc.narg(after_saved_at)::timestamptz IS NULL
        OR sp.saved_at < sqlc.narg(after_saved_at)::timestamptz
        OR (sp.saved_at = sqlc.narg(after_saved_at)::timestamptz AND sp.place_id > sqlc.narg(after_place_id)::text))
ORDER BY sp.saved_at DESC, sp.place_id
LIMIT sqlc.arg(row_limit);

-- name: InsertCheckIn :one
-- Records a visit. The database derives its Ho Chi Minh City day, so no caller
-- can store a day that disagrees with the visit time. It returns no row when
-- the day already has a visit, including one a concurrent request committed
-- while this insert waited for it.
INSERT INTO place_check_ins (id, account_id, place_id, checked_in_at)
VALUES (gen_random_uuid(), sqlc.arg(account_id), sqlc.arg(place_id)::text, sqlc.arg(checked_in_at))
ON CONFLICT (account_id, place_id, local_date) DO NOTHING
RETURNING checked_in_at, local_date;

-- name: FindDayCheckIn :one
-- Reads the visit of the day the given time falls on, in a statement of its
-- own, so a concurrent winner that committed after the insert began is visible.
-- The day is derived as the local_date column derives it.
SELECT checked_in_at, local_date
FROM place_check_ins
WHERE account_id = sqlc.arg(account_id) AND place_id = sqlc.arg(place_id)::text
    AND local_date = (sqlc.arg(checked_in_at)::timestamptz AT TIME ZONE 'Asia/Ho_Chi_Minh')::date;

-- name: CountPlaceCheckIns :one
-- The account's visits to one place, one per local day.
SELECT count(*)
FROM place_check_ins
WHERE account_id = sqlc.arg(account_id) AND place_id = sqlc.arg(place_id)::text;

-- name: ListVisitedPlaces :many
-- One page of the places the account has checked in at, one entry per place
-- with its visit count, latest visit and the account's current rating, ordered
-- by latest visit and then by place identifier, after an optional keyset
-- position. Visits are grouped on read, and the position applies to the grouped
-- rows. Facts are chosen as in ListSavedPlaces, so it needs no active release.
-- The account comes from the caller.
SELECT v.place_id AS id, v.visit_count, v.last_checked_in_at,
    facts.name_vi, facts.name_en, facts.latitude, facts.longitude, facts.coord_precision,
    facts.is_active AS available,
    pr.stars, pr.rated_at
FROM (
    SELECT c.place_id, count(*) AS visit_count, max(c.checked_in_at)::timestamptz AS last_checked_in_at
    FROM place_check_ins c
    WHERE c.account_id = sqlc.arg(account_id)
    GROUP BY c.place_id
) v
CROSS JOIN LATERAL (
    SELECT cp.name_vi, cp.name AS name_en, cp.latitude, cp.longitude, cp.coord_precision, r.is_active
    FROM checked_places cp
    JOIN checked_releases r ON r.id = cp.release_id
    WHERE cp.place_id = v.place_id
    ORDER BY r.is_active DESC, r.published_at DESC, r.id
    LIMIT 1
) facts
LEFT JOIN place_reviews pr ON pr.account_id = sqlc.arg(account_id) AND pr.place_id = v.place_id
WHERE sqlc.narg(after_checked_in_at)::timestamptz IS NULL
    OR v.last_checked_in_at < sqlc.narg(after_checked_in_at)::timestamptz
    OR (v.last_checked_in_at = sqlc.narg(after_checked_in_at)::timestamptz AND v.place_id > sqlc.narg(after_place_id)::text)
ORDER BY v.last_checked_in_at DESC, v.place_id
LIMIT sqlc.arg(row_limit);

-- name: FindLatestCheckInID :one
-- Returns the identifier of the account's most recent check-in at the place.
-- No row means the member has never checked in there.
SELECT id
FROM place_check_ins
WHERE account_id = sqlc.arg(account_id) AND place_id = sqlc.arg(place_id)::text
ORDER BY checked_in_at DESC, id DESC
LIMIT 1;

-- name: UpsertPlaceReview :one
-- Sets or replaces the account's rating of the place, referencing the latest
-- check-in. Concurrent ratings serialize on the primary key and leave the last
-- applied value.
INSERT INTO place_reviews (account_id, place_id, check_in_id, stars, rated_at)
VALUES (sqlc.arg(account_id), sqlc.arg(place_id)::text, sqlc.arg(check_in_id), sqlc.arg(stars), sqlc.arg(rated_at))
ON CONFLICT (account_id, place_id) DO UPDATE
SET check_in_id = EXCLUDED.check_in_id,
    stars = EXCLUDED.stars,
    rated_at = EXCLUDED.rated_at
RETURNING stars, rated_at;

-- name: ReadPlaceActivity :one
-- Reads one account's saved state, visit summary, today's check-in flag in
-- Asia/Ho_Chi_Minh, and current rating for any place published in at least
-- one release. Returns no row when no release has ever published the place.
SELECT p.id AS place_id,
    EXISTS (
        SELECT 1
        FROM checked_places cp
        JOIN checked_releases r ON r.id = cp.release_id
        WHERE cp.place_id = p.id AND r.is_active
    ) AS available,
    sp.saved_at,
    COALESCE(v.visit_count, 0)::bigint AS visit_count,
    v.last_checked_in_at::timestamptz AS last_checked_in_at,
    COALESCE(v.checked_in_today, false)::boolean AS checked_in_today,
    pr.stars,
    pr.rated_at
FROM places p
LEFT JOIN saved_places sp ON sp.account_id = sqlc.arg(account_id) AND sp.place_id = p.id
LEFT JOIN (
    SELECT c.place_id,
        count(*) AS visit_count,
        max(c.checked_in_at) AS last_checked_in_at,
        bool_or(c.local_date = (sqlc.arg(now)::timestamptz AT TIME ZONE 'Asia/Ho_Chi_Minh')::date) AS checked_in_today
    FROM place_check_ins c
    WHERE c.account_id = sqlc.arg(account_id) AND c.place_id = sqlc.arg(place_id)::text
    GROUP BY c.place_id
) v ON v.place_id = p.id
LEFT JOIN place_reviews pr ON pr.account_id = sqlc.arg(account_id) AND pr.place_id = p.id
WHERE p.id = sqlc.arg(place_id)::text
    AND EXISTS (SELECT 1 FROM checked_places cp WHERE cp.place_id = p.id);

-- name: ListVisitedPlaceIDsByAccounts :many
-- Returns the distinct place identifiers each requested account has checked in
-- at, ordered by account and place identifier. Reads only place_check_ins so
-- retired places and inactive-release states remain readable, and excludes
-- check-in times, visit counts, ratings and saved places.
SELECT DISTINCT account_id, place_id
FROM place_check_ins
WHERE account_id = ANY(sqlc.arg(account_ids)::uuid[])
ORDER BY account_id, place_id;
