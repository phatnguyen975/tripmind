-- name: FindPlaceFacts :one
-- Reads the checked facts of one place of one release. Both keys come from the
-- caller: the release it resolved for the request and the requested place.
SELECT cp.place_id AS id, cp.name_vi, cp.name AS name_en,
    cp.category AS type_code, cp.category_vi AS type_label_vi,
    cp.district, cp.address, cp.description,
    cp.latitude, cp.longitude, cp.coord_precision,
    cp.opening_hours_note, cp.listed_visit_price_vnd, cp.price_level, cp.typical_duration_min,
    cp.sources, cp.checked_at
FROM checked_places cp
WHERE cp.release_id = sqlc.arg(release_id) AND cp.place_id = sqlc.arg(place_id)::text;

-- name: ListPlaceOpeningPeriods :many
-- Regular opening periods of one place of one release. The caller groups and
-- orders them; both keys come from the caller.
SELECT weekday, opens_at_minute, closes_at_minute
FROM place_opening_periods
WHERE release_id = sqlc.arg(release_id) AND place_id = sqlc.arg(place_id)::text;

-- name: ListPlaceImages :many
-- Approved images of one place of one release in recorded order, by numeric
-- position. Both keys come from the caller.
SELECT object_key, author, license, license_url, source_page_url
FROM place_images
WHERE release_id = sqlc.arg(release_id) AND place_id = sqlc.arg(place_id)::text
ORDER BY position;

-- name: ListPlacePricedOptions :many
-- Priced options of one place of one release, by option id in byte order.
-- Both keys come from the caller, so no option of another place is listed.
SELECT option_id, name, kind, price_vnd, visit_price_effect
FROM priced_options
WHERE release_id = sqlc.arg(release_id) AND place_id = sqlc.arg(place_id)::text
ORDER BY option_id COLLATE "C";
