-- +goose Up
CREATE EXTENSION IF NOT EXISTS unaccent WITH SCHEMA public;

CREATE TEXT SEARCH CONFIGURATION public.tripmind_search (COPY = pg_catalog.simple);
ALTER TEXT SEARCH CONFIGURATION public.tripmind_search
    ALTER MAPPING FOR asciiword, asciihword, hword_asciipart, word, hword, hword_part
    WITH public.unaccent, pg_catalog.simple;

CREATE TABLE checked_releases (
    id uuid PRIMARY KEY,
    version text NOT NULL UNIQUE CHECK (btrim(version) <> ''),
    content_digest bytea NOT NULL CHECK (octet_length(content_digest) = 32),
    published_at timestamptz NOT NULL,
    is_active boolean NOT NULL,
    travel_method text NOT NULL CHECK (btrim(travel_method) <> ''),
    travel_source text NOT NULL CHECK (btrim(travel_source) <> ''),
    travel_computed_on date NOT NULL
);

CREATE UNIQUE INDEX checked_releases_active_idx ON checked_releases (is_active) WHERE is_active;

CREATE TABLE places (
    id text PRIMARY KEY CHECK (btrim(id) <> '')
);

CREATE TABLE checked_places (
    release_id uuid NOT NULL REFERENCES checked_releases,
    place_id text NOT NULL REFERENCES places,
    name text CHECK (btrim(name) <> ''),
    name_vi text NOT NULL CHECK (btrim(name_vi) <> ''),
    category text NOT NULL CHECK (btrim(category) <> ''),
    category_vi text NOT NULL CHECK (btrim(category_vi) <> ''),
    district text NOT NULL CHECK (btrim(district) <> ''),
    address text NOT NULL CHECK (btrim(address) <> ''),
    description text NOT NULL CHECK (btrim(description) <> ''),
    latitude double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    coord_precision text NOT NULL CHECK (coord_precision IN ('poi', 'street')),
    indoor_outdoor text NOT NULL CHECK (indoor_outdoor IN ('indoor', 'outdoor')),
    listed_visit_price_vnd bigint NOT NULL CHECK (listed_visit_price_vnd >= 0),
    has_default_visit_price boolean NOT NULL,
    price_level smallint NOT NULL CHECK (price_level BETWEEN 1 AND 4),
    typical_duration_min integer NOT NULL CHECK (typical_duration_min > 0),
    interests text[] NOT NULL CHECK (array_position(interests, NULL) IS NULL),
    opening_hours_note text,
    checked_at date NOT NULL,
    sources jsonb NOT NULL CHECK (jsonb_typeof(sources) = 'array'),
    search_document tsvector NOT NULL,
    PRIMARY KEY (release_id, place_id)
);

-- +goose StatementBegin
CREATE FUNCTION public.refresh_checked_place_search() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
    NEW.search_document :=
        setweight(to_tsvector('public.tripmind_search', normalize(concat_ws(' ', NEW.name_vi, NEW.name), NFC)), 'A') ||
        setweight(to_tsvector('public.tripmind_search', normalize(concat_ws(' ', NEW.category, NEW.category_vi,
            NEW.district, NEW.address, NEW.description), NFC)), 'B');
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER checked_places_search_write
BEFORE INSERT OR UPDATE ON checked_places
FOR EACH ROW EXECUTE FUNCTION public.refresh_checked_place_search();

CREATE INDEX checked_places_search_idx ON checked_places USING gin (search_document);
CREATE INDEX checked_places_place_idx ON checked_places (place_id);

CREATE TABLE place_opening_periods (
    release_id uuid NOT NULL,
    place_id text NOT NULL,
    weekday smallint NOT NULL CHECK (weekday BETWEEN 1 AND 7),
    opens_at_minute smallint NOT NULL CHECK (opens_at_minute BETWEEN 0 AND 1439),
    closes_at_minute smallint NOT NULL CHECK (closes_at_minute > opens_at_minute AND closes_at_minute <= 2880),
    PRIMARY KEY (release_id, place_id, weekday, opens_at_minute),
    FOREIGN KEY (release_id, place_id) REFERENCES checked_places
);

CREATE TABLE place_holiday_hours (
    release_id uuid NOT NULL,
    place_id text NOT NULL,
    local_date date NOT NULL,
    periods jsonb NOT NULL CHECK (jsonb_typeof(periods) = 'array'),
    source_url text NOT NULL CHECK (btrim(source_url) <> ''),
    checked_at date NOT NULL,
    PRIMARY KEY (release_id, place_id, local_date),
    FOREIGN KEY (release_id, place_id) REFERENCES checked_places
);

CREATE TABLE place_images (
    release_id uuid NOT NULL,
    place_id text NOT NULL,
    position smallint NOT NULL CHECK (position > 0),
    object_key text NOT NULL CHECK (btrim(object_key) <> ''),
    source_page_url text NOT NULL CHECK (btrim(source_page_url) <> ''),
    author text NOT NULL CHECK (btrim(author) <> ''),
    license text NOT NULL CHECK (btrim(license) <> ''),
    license_url text CHECK (btrim(license_url) <> ''),
    PRIMARY KEY (release_id, place_id, position),
    FOREIGN KEY (release_id, place_id) REFERENCES checked_places
);

CREATE TABLE priced_options (
    release_id uuid NOT NULL,
    place_id text NOT NULL,
    option_id text NOT NULL CHECK (btrim(option_id) <> ''),
    name text NOT NULL CHECK (btrim(name) <> ''),
    kind text NOT NULL CHECK (kind IN ('ticket', 'food', 'drink', 'service')),
    price_vnd bigint NOT NULL CHECK (price_vnd >= 0),
    visit_price_effect text NOT NULL CHECK (visit_price_effect IN ('covers_visit', 'add_on', 'unresolved')),
    PRIMARY KEY (release_id, place_id, option_id),
    UNIQUE (release_id, option_id),
    FOREIGN KEY (release_id, place_id) REFERENCES checked_places
);

CREATE INDEX priced_options_option_idx ON priced_options (option_id, place_id);

CREATE TABLE travel_legs (
    release_id uuid NOT NULL,
    origin_place_id text NOT NULL,
    destination_place_id text NOT NULL,
    duration_minutes integer NOT NULL CHECK (duration_minutes >= 0),
    distance_metres integer NOT NULL CHECK (distance_metres >= 0),
    CHECK (origin_place_id <> destination_place_id OR (duration_minutes = 0 AND distance_metres = 0)),
    PRIMARY KEY (release_id, origin_place_id, destination_place_id),
    FOREIGN KEY (release_id, origin_place_id) REFERENCES checked_places,
    FOREIGN KEY (release_id, destination_place_id) REFERENCES checked_places
);

CREATE INDEX travel_legs_destination_idx ON travel_legs (release_id, destination_place_id);

CREATE TABLE holiday_calendar_releases (
    id uuid PRIMARY KEY,
    calendar_year integer NOT NULL CHECK (calendar_year BETWEEN 1000 AND 9999),
    version text NOT NULL UNIQUE,
    coverage_start date NOT NULL,
    coverage_end date NOT NULL,
    sources jsonb NOT NULL CHECK (jsonb_typeof(sources) = 'array' AND jsonb_array_length(sources) > 0),
    content_digest bytea NOT NULL CHECK (octet_length(content_digest) = 32),
    published_at timestamptz NOT NULL,
    is_active boolean NOT NULL,
    UNIQUE (id, calendar_year),
    CHECK (split_part(version, '-', 2) = calendar_year::text AND version ~ '^VN-[0-9]{4}-r[1-9][0-9]*$'),
    CHECK (coverage_start <= coverage_end AND
        extract(year FROM coverage_start) = calendar_year AND extract(year FROM coverage_end) = calendar_year)
);

CREATE UNIQUE INDEX holiday_calendar_active_year_idx ON holiday_calendar_releases (calendar_year) WHERE is_active;

CREATE TABLE public_holidays (
    release_id uuid NOT NULL REFERENCES holiday_calendar_releases,
    holiday_date date NOT NULL,
    names text[] NOT NULL CHECK (cardinality(names) > 0 AND array_position(names, NULL) IS NULL),
    PRIMARY KEY (release_id, holiday_date)
);

-- +goose Down
DROP TABLE public_holidays;
DROP TABLE holiday_calendar_releases;
DROP TABLE travel_legs;
DROP TABLE priced_options;
DROP TABLE place_images;
DROP TABLE place_holiday_hours;
DROP TABLE place_opening_periods;
DROP TABLE checked_places;
DROP FUNCTION public.refresh_checked_place_search();
DROP TABLE places;
DROP TABLE checked_releases;
DROP TEXT SEARCH CONFIGURATION public.tripmind_search;
