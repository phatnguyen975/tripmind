-- name: SearchPlaces :many
-- Searches one release. With a keyword, matches must contain every token of
-- the keyword, normalized and tokenized as the search document is, and are
-- ordered by relevance, then by place id in byte order. Without one, results
-- are in browse order: the display name for the language under the
-- Vietnamese ICU collation, then the place id in byte order. Every collation
-- is named here; none relies on the database default.
WITH keyword AS (
    SELECT btrim(sqlc.arg(keyword)::text) <> '' AS given,
        plainto_tsquery('public.tripmind_search', normalize(btrim(sqlc.arg(keyword)::text), NFC)) AS query
)
SELECT cp.place_id AS id, cp.name_vi, cp.name AS name_en,
    cp.category AS type_code, cp.category_vi AS type_label_vi,
    cp.district, cp.price_level,
    img.object_key AS image_object_key, img.author AS image_author, img.license AS image_license,
    img.license_url AS image_license_url, img.source_page_url AS image_source_page_url
FROM checked_places cp
CROSS JOIN keyword
LEFT JOIN place_images img
    ON img.release_id = cp.release_id AND img.place_id = cp.place_id
    AND img.position = (
        SELECT min(first.position) FROM place_images first
        WHERE first.release_id = cp.release_id AND first.place_id = cp.place_id)
WHERE cp.release_id = sqlc.arg(release_id)
    -- A keyword without searchable tokens yields an empty query that matches
    -- no document, so it never falls back to browsing.
    AND (NOT keyword.given OR cp.search_document @@ keyword.query)
    AND (coalesce(cardinality(sqlc.arg(types)::text[]), 0) = 0 OR cp.category = ANY(sqlc.arg(types)::text[]))
    AND (coalesce(cardinality(sqlc.arg(districts)::text[]), 0) = 0 OR cp.district = ANY(sqlc.arg(districts)::text[]))
    AND (coalesce(cardinality(sqlc.arg(price_levels)::smallint[]), 0) = 0 OR cp.price_level = ANY(sqlc.arg(price_levels)::smallint[]))
    AND (
        -- No weekday and no time: every place matches.
        (sqlc.arg(weekday)::int = 0 AND sqlc.arg(minute)::int < 0)
        OR EXISTS (
            SELECT 1 FROM place_opening_periods o
            WHERE o.release_id = cp.release_id AND o.place_id = cp.place_id
            AND (
                -- A period on the selected weekday, or on any weekday without one,
                -- includes its opening minute and excludes its closing minute.
                ((sqlc.arg(weekday)::int = 0 OR o.weekday = sqlc.arg(weekday)::int)
                    AND (sqlc.arg(minute)::int < 0
                        OR (o.opens_at_minute <= sqlc.arg(minute)::int AND sqlc.arg(minute)::int < o.closes_at_minute)))
                -- A period of the previous weekday that closes after 24:00 reaches
                -- into this one. Sunday precedes Monday. A period closing at exactly
                -- 24:00 does not.
                OR ((sqlc.arg(weekday)::int = 0
                        OR o.weekday = CASE WHEN sqlc.arg(weekday)::int = 1 THEN 7 ELSE sqlc.arg(weekday)::int - 1 END)
                    AND (CASE WHEN sqlc.arg(minute)::int < 0
                        THEN o.closes_at_minute > 1440
                        ELSE sqlc.arg(minute)::int + 1440 < o.closes_at_minute END))
            )))
ORDER BY (CASE WHEN keyword.given THEN ts_rank(cp.search_document, keyword.query) END) DESC NULLS LAST,
    (CASE WHEN keyword.given THEN NULL
        WHEN sqlc.arg(lang)::text = 'en' THEN coalesce(cp.name, cp.name_vi)
        ELSE cp.name_vi END) COLLATE "vi-x-icu",
    cp.place_id COLLATE "C"
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;
