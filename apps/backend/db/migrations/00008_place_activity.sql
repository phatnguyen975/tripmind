-- +goose Up
-- A member's personal place activity: the want-to-go list, check-ins and
-- ratings. Rows reference the stable place identity, not a release, so they
-- stay stored when a later release no longer publishes the place.
CREATE TABLE saved_places (
    account_id uuid NOT NULL REFERENCES accounts (id),
    place_id text NOT NULL REFERENCES places (id),
    saved_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, place_id)
);

-- Serves one account's want-to-go list, newest first then by place ID, with a
-- keyset cursor.
CREATE INDEX saved_places_account_saved_idx
    ON saved_places (account_id, saved_at DESC, place_id);

CREATE TABLE place_check_ins (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL REFERENCES accounts (id),
    place_id text NOT NULL REFERENCES places (id),
    checked_in_at timestamptz NOT NULL,
    -- The Ho Chi Minh City calendar day of the visit. Generated, so no code
    -- path can store a day that disagrees with the visit time.
    local_date date GENERATED ALWAYS AS ((checked_in_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date) STORED NOT NULL,
    -- One visit per member, place and local day.
    CONSTRAINT place_check_ins_daily_key UNIQUE (account_id, place_id, local_date),
    -- Lets a review reference a visit by the same member at the same place.
    CONSTRAINT place_check_ins_rating_key UNIQUE (account_id, place_id, id)
);

CREATE TABLE place_reviews (
    account_id uuid NOT NULL REFERENCES accounts (id),
    place_id text NOT NULL REFERENCES places (id),
    check_in_id uuid NOT NULL,
    stars smallint NOT NULL CHECK (stars BETWEEN 1 AND 5),
    rated_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, place_id),
    CONSTRAINT place_reviews_check_in_fkey
        FOREIGN KEY (account_id, place_id, check_in_id) REFERENCES place_check_ins (account_id, place_id, id)
);

-- +goose Down
LOCK TABLE saved_places, place_check_ins, place_reviews IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM saved_places)
        OR EXISTS (SELECT 1 FROM place_check_ins)
        OR EXISTS (SELECT 1 FROM place_reviews) THEN
        RAISE EXCEPTION 'place activity data exists; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE place_reviews;
DROP TABLE place_check_ins;
DROP TABLE saved_places;
