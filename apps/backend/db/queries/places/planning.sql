-- name: ListPlanningPlaces :many
-- Checked facts of the requested places of one release. Both keys come from
-- the caller: the release it resolved and the identifiers a draft refers to.
SELECT cp.place_id AS id, cp.name_vi, cp.name AS name_en, cp.latitude, cp.longitude,
    cp.indoor_outdoor, cp.has_default_visit_price, cp.listed_visit_price_vnd,
    cp.typical_duration_min
FROM checked_places cp
WHERE cp.release_id = sqlc.arg(release_id) AND cp.place_id = ANY(sqlc.arg(place_ids)::text[])
ORDER BY cp.place_id COLLATE "C";

-- name: ListPlanningOpeningPeriods :many
-- Regular opening periods of the requested places of one release.
SELECT place_id, weekday, opens_at_minute, closes_at_minute
FROM place_opening_periods
WHERE release_id = sqlc.arg(release_id) AND place_id = ANY(sqlc.arg(place_ids)::text[]);

-- name: ListPlanningHolidayHours :many
-- Verified holiday hours of the requested places of one release. An empty
-- list of periods is a verified closure.
SELECT place_id, local_date, periods
FROM place_holiday_hours
WHERE release_id = sqlc.arg(release_id) AND place_id = ANY(sqlc.arg(place_ids)::text[]);

-- name: ListPlanningOptions :many
-- Priced options of one release by option ID, whatever place they belong to.
SELECT option_id, place_id, name, price_vnd, visit_price_effect
FROM priced_options
WHERE release_id = sqlc.arg(release_id) AND option_id = ANY(sqlc.arg(option_ids)::text[])
ORDER BY option_id COLLATE "C";

-- name: ListPlanningTravelLegs :many
-- Directed travel legs of one release between the listed places.
SELECT origin_place_id, destination_place_id, duration_minutes
FROM travel_legs
WHERE release_id = sqlc.arg(release_id)
    AND origin_place_id = ANY(sqlc.arg(place_ids)::text[])
    AND destination_place_id = ANY(sqlc.arg(place_ids)::text[]);

-- name: ListRetiredPlaces :many
-- Display facts of each listed place from the most recently published release
-- other than the active one that contains it.
SELECT DISTINCT ON (cp.place_id) cp.place_id AS id, cp.name_vi, cp.name AS name_en, cp.indoor_outdoor
FROM checked_places cp
JOIN checked_releases r ON r.id = cp.release_id
WHERE cp.place_id = ANY(sqlc.arg(place_ids)::text[]) AND cp.release_id <> sqlc.arg(active_release_id)
ORDER BY cp.place_id, r.published_at DESC, r.version DESC;

-- name: ListRetiredOptions :many
-- Display facts of each listed option from the most recently published release
-- other than the active one that contains it.
SELECT DISTINCT ON (po.option_id) po.option_id, po.place_id, po.name
FROM priced_options po
JOIN checked_releases r ON r.id = po.release_id
WHERE po.option_id = ANY(sqlc.arg(option_ids)::text[]) AND po.release_id <> sqlc.arg(active_release_id)
ORDER BY po.option_id, r.published_at DESC, r.version DESC;

-- name: ListCatalogPlaces :many
-- Every place of one release with what it is searched by.
SELECT place_id, category, district, description, price_level
FROM checked_places
WHERE release_id = sqlc.arg(release_id)
ORDER BY place_id COLLATE "C";

-- name: ListReleaseOptions :many
-- Every priced option of one release.
SELECT option_id, place_id, name, price_vnd, visit_price_effect
FROM priced_options
WHERE release_id = sqlc.arg(release_id)
ORDER BY option_id COLLATE "C";
