-- name: FindActiveRelease :one
-- Resolves the one active checked release. Callers resolve it once per request
-- and scope every later read by its id.
SELECT id, version FROM checked_releases WHERE is_active;

-- name: ListReleaseTypes :many
-- Types of one release ordered by code in byte order.
SELECT category AS code, category_vi AS label_vi
FROM checked_places
WHERE release_id = $1
GROUP BY category, category_vi
ORDER BY category COLLATE "C", category_vi COLLATE "C";

-- name: ListReleaseDistricts :many
-- Districts of one release ordered by Vietnamese collation.
SELECT district
FROM checked_places
WHERE release_id = $1
GROUP BY district
ORDER BY district COLLATE "vi-x-icu";
