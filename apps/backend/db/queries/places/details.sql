-- name: FindPlaceFacts :one
-- Reads the checked facts of one place of one release. Both keys come from the
-- caller: the release it resolved for the request and the requested place.
SELECT cp.place_id AS id, cp.name_vi, cp.name AS name_en,
    cp.category AS type_code, cp.category_vi AS type_label_vi,
    cp.district, cp.address, cp.description,
    cp.latitude, cp.longitude, cp.coord_precision,
    cp.opening_hours_note, cp.listed_visit_price_vnd, cp.price_level,
    cp.sources, cp.checked_at
FROM checked_places cp
WHERE cp.release_id = sqlc.arg(release_id) AND cp.place_id = sqlc.arg(place_id)::text;
