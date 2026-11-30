-- name: LockPublication :exec
SELECT pg_advisory_xact_lock(1414547780, sqlc.arg(scope)::integer);

-- name: CheckedDigest :one
SELECT content_digest FROM checked_releases WHERE version = $1;

-- name: CalendarDigest :one
SELECT content_digest FROM holiday_calendar_releases WHERE version = $1;

-- name: InsertCheckedRelease :one
INSERT INTO checked_releases
    (id, version, content_digest, published_at, is_active, travel_method, travel_source, travel_computed_on)
VALUES (gen_random_uuid(), $1, $2, statement_timestamp(), false, $3, $4, $5)
RETURNING id;

-- name: InsertCalendarRelease :one
INSERT INTO holiday_calendar_releases
    (id, calendar_year, version, coverage_start, coverage_end, sources, content_digest, published_at, is_active)
VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, statement_timestamp(), false)
RETURNING id;

-- name: DeactivateChecked :exec
UPDATE checked_releases SET is_active = false WHERE is_active;

-- name: ActivateChecked :exec
UPDATE checked_releases SET is_active = true WHERE id = $1;

-- name: DeactivateCalendar :exec
UPDATE holiday_calendar_releases SET is_active = false WHERE is_active AND calendar_year = $1;

-- name: ActivateCalendar :exec
UPDATE holiday_calendar_releases SET is_active = true WHERE id = $1;

-- name: EnsurePlaces :exec
INSERT INTO places (id) SELECT unnest(sqlc.arg(place_ids)::text[]) ON CONFLICT DO NOTHING;

-- name: InsertPlaces :copyfrom
INSERT INTO checked_places
    (release_id, place_id, name, name_vi, category, category_vi, district, address, description,
    latitude, longitude, coord_precision, indoor_outdoor, listed_visit_price_vnd, has_default_visit_price,
    price_level, typical_duration_min, interests, opening_hours_note, checked_at, sources)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21);

-- name: InsertOpeningPeriods :copyfrom
INSERT INTO place_opening_periods (release_id, place_id, weekday, opens_at_minute, closes_at_minute)
VALUES ($1, $2, $3, $4, $5);

-- name: InsertHolidayHours :copyfrom
INSERT INTO place_holiday_hours (release_id, place_id, local_date, periods, source_url, checked_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: InsertImages :copyfrom
INSERT INTO place_images (release_id, place_id, position, object_key, source_page_url, author, license, license_url)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ChangedOptionOwner :one
SELECT priced_options.option_id FROM priced_options
JOIN (
    SELECT unnest(sqlc.arg(option_ids)::text[]) AS option_id, unnest(sqlc.arg(place_ids)::text[]) AS place_id
) AS incoming USING (option_id)
WHERE priced_options.place_id <> incoming.place_id
LIMIT 1;

-- name: InsertOptions :copyfrom
INSERT INTO priced_options (release_id, place_id, option_id, name, kind, price_vnd, visit_price_effect)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: InsertTravelLegs :copyfrom
INSERT INTO travel_legs (release_id, origin_place_id, destination_place_id, duration_minutes, distance_metres)
VALUES ($1, $2, $3, $4, $5);

-- name: InsertPublicHolidays :copyfrom
INSERT INTO public_holidays (release_id, holiday_date, names)
VALUES ($1, $2, $3);
