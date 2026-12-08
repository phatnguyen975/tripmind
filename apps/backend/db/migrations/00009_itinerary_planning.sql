-- +goose Up
-- FEAT-004 planning schema: private sessions and drafts, accepted schedules,
-- the evidence and replay records of a Save, and planning events. It leaves
-- out the Agent Mode columns (planning_sessions.current_run_id and
-- draft_run_id, schedule_revisions.originating_run_id, and the run owner of
-- planning_calendar_uses); the feature that adds agent_runs adds them with
-- their scoped foreign keys. The previous application version ignores these
-- tables.

-- A creator's private workspace. The request and draft documents are
-- versioned application shapes, so the database checks only their type.
CREATE TABLE planning_sessions (
    id uuid PRIMARY KEY,
    creator_id uuid NOT NULL REFERENCES accounts (id),
    group_id uuid REFERENCES travel_groups (id),
    mode text NOT NULL CHECK (mode IN ('manual', 'agent')),
    state text NOT NULL CHECK (state IN ('open', 'saved', 'cancelled')),
    input_revision bigint NOT NULL CHECK (input_revision > 0),
    draft_revision bigint NOT NULL CHECK (draft_revision > 0),
    request jsonb NOT NULL CHECK (jsonb_typeof(request) = 'object'),
    draft jsonb CHECK (jsonb_typeof(draft) = 'object'),
    -- The planning start that time-to-save is measured from.
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL CHECK (updated_at >= created_at),
    -- Lets a later run reference its session and the session's creator.
    CONSTRAINT planning_sessions_creator_key UNIQUE (id, creator_id)
);

-- Serves a creator's open sessions, most recently updated first, with a
-- keyset cursor, and counts them for the open-session limit.
CREATE INDEX planning_sessions_open_idx
    ON planning_sessions (creator_id, updated_at DESC, id) WHERE state = 'open';

CREATE TABLE schedules (
    id uuid PRIMARY KEY,
    session_id uuid NOT NULL UNIQUE,
    creator_id uuid NOT NULL,
    group_id uuid REFERENCES travel_groups (id),
    mode text NOT NULL CHECK (mode IN ('manual', 'agent')),
    current_revision_no bigint NOT NULL CHECK (current_revision_no > 0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL CHECK (updated_at >= created_at),
    -- The creator is the session's creator.
    CONSTRAINT schedules_session_fkey
        FOREIGN KEY (session_id, creator_id) REFERENCES planning_sessions (id, creator_id)
);

-- Serve the saved-schedule lists by Save time, for the creator's individual
-- schedules and for each group's schedules.
CREATE INDEX schedules_creator_created_idx
    ON schedules (creator_id, created_at DESC, id) WHERE group_id IS NULL;
CREATE INDEX schedules_group_created_idx
    ON schedules (group_id, created_at DESC, id) WHERE group_id IS NOT NULL;

-- Immutable accepted content.
CREATE TABLE schedule_revisions (
    schedule_id uuid NOT NULL REFERENCES schedules (id),
    revision_no bigint NOT NULL CHECK (revision_no > 0),
    accepted_by uuid NOT NULL REFERENCES accounts (id),
    accepted_at timestamptz NOT NULL,
    checked_release_id uuid NOT NULL REFERENCES checked_releases (id),
    origin_place_id text NOT NULL,
    start_date date NOT NULL,
    end_date date NOT NULL CHECK (end_date >= start_date),
    day_windows jsonb NOT NULL CHECK (jsonb_typeof(day_windows) = 'array'),
    budget_vnd bigint NOT NULL CHECK (budget_vnd > 0),
    warnings jsonb NOT NULL CHECK (jsonb_typeof(warnings) = 'array'),
    weather_evidence jsonb NOT NULL CHECK (jsonb_typeof(weather_evidence) = 'object'),
    PRIMARY KEY (schedule_id, revision_no),
    -- Lets a stop reference the release its revision was accepted against.
    CONSTRAINT schedule_revisions_release_key UNIQUE (schedule_id, revision_no, checked_release_id),
    CONSTRAINT schedule_revisions_origin_fkey
        FOREIGN KEY (checked_release_id, origin_place_id) REFERENCES checked_places (release_id, place_id)
);

-- A schedule and its first revision commit together: the current-revision key
-- is deferred until commit so the two rows can be inserted in either order.
ALTER TABLE schedules
    ADD CONSTRAINT schedules_current_revision_fkey
    FOREIGN KEY (id, current_revision_no) REFERENCES schedule_revisions (schedule_id, revision_no)
    DEFERRABLE INITIALLY DEFERRED;

-- The accepted travelers. The cap is the traveler's own at acceptance and is
-- never returned to members.
CREATE TABLE schedule_participants (
    schedule_id uuid NOT NULL,
    revision_no bigint NOT NULL,
    account_id uuid NOT NULL REFERENCES accounts (id),
    personal_cap_vnd bigint CHECK (personal_cap_vnd BETWEEN 1000 AND 1000000000),
    estimated_spend_vnd bigint NOT NULL CHECK (estimated_spend_vnd >= 0),
    PRIMARY KEY (schedule_id, revision_no, account_id),
    FOREIGN KEY (schedule_id, revision_no) REFERENCES schedule_revisions (schedule_id, revision_no)
);

CREATE TABLE schedule_stops (
    schedule_id uuid NOT NULL,
    revision_no bigint NOT NULL,
    stop_id uuid NOT NULL,
    day_date date NOT NULL,
    position integer NOT NULL CHECK (position > 0),
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL CHECK (ends_at > starts_at),
    checked_release_id uuid NOT NULL,
    place_id text NOT NULL,
    PRIMARY KEY (schedule_id, revision_no, stop_id),
    CONSTRAINT schedule_stops_order_key UNIQUE (schedule_id, revision_no, day_date, position),
    -- Lets an option reference the stop's place and release.
    CONSTRAINT schedule_stops_option_scope_key UNIQUE (schedule_id, revision_no, stop_id, checked_release_id, place_id),
    -- The stop's release is the release its revision was accepted against.
    CONSTRAINT schedule_stops_revision_fkey
        FOREIGN KEY (schedule_id, revision_no, checked_release_id)
        REFERENCES schedule_revisions (schedule_id, revision_no, checked_release_id),
    CONSTRAINT schedule_stops_place_fkey
        FOREIGN KEY (checked_release_id, place_id) REFERENCES checked_places (release_id, place_id)
);

CREATE TABLE schedule_stop_options (
    schedule_id uuid NOT NULL,
    revision_no bigint NOT NULL,
    stop_id uuid NOT NULL,
    account_id uuid NOT NULL,
    option_id text NOT NULL,
    checked_release_id uuid NOT NULL,
    place_id text NOT NULL,
    PRIMARY KEY (schedule_id, revision_no, stop_id, account_id, option_id),
    -- The option belongs to the stop's place and release, and its chooser is
    -- an accepted participant of the revision.
    CONSTRAINT schedule_stop_options_stop_fkey
        FOREIGN KEY (schedule_id, revision_no, stop_id, checked_release_id, place_id)
        REFERENCES schedule_stops (schedule_id, revision_no, stop_id, checked_release_id, place_id),
    CONSTRAINT schedule_stop_options_participant_fkey
        FOREIGN KEY (schedule_id, revision_no, account_id)
        REFERENCES schedule_participants (schedule_id, revision_no, account_id),
    CONSTRAINT schedule_stop_options_option_fkey
        FOREIGN KEY (checked_release_id, place_id, option_id)
        REFERENCES priced_options (release_id, place_id, option_id)
);

-- The holiday calendar releases an accepted revision relied on.
CREATE TABLE planning_calendar_uses (
    id uuid PRIMARY KEY,
    schedule_id uuid NOT NULL,
    revision_no bigint NOT NULL,
    calendar_release_id uuid NOT NULL,
    calendar_year integer NOT NULL,
    UNIQUE (schedule_id, revision_no, calendar_year),
    FOREIGN KEY (schedule_id, revision_no) REFERENCES schedule_revisions (schedule_id, revision_no),
    -- The year agrees with the release.
    FOREIGN KEY (calendar_release_id, calendar_year) REFERENCES holiday_calendar_releases (id, calendar_year)
);

-- Successful initial Saves, for replay under the creator's idempotency key.
CREATE TABLE schedule_save_requests (
    actor_id uuid NOT NULL REFERENCES accounts (id),
    save_key text NOT NULL CHECK (char_length(save_key) BETWEEN 1 AND 128),
    request_digest bytea NOT NULL CHECK (octet_length(request_digest) = 32),
    schedule_id uuid NOT NULL,
    revision_no bigint NOT NULL,
    PRIMARY KEY (actor_id, save_key),
    FOREIGN KEY (schedule_id, revision_no) REFERENCES schedule_revisions (schedule_id, revision_no)
);

-- Planning interactions for time-to-save measurement. Events carry no names,
-- email addresses, caps or free text.
CREATE TABLE planning_events (
    session_id uuid NOT NULL REFERENCES planning_sessions (id),
    sequence_no bigint NOT NULL CHECK (sequence_no > 0),
    kind text NOT NULL CHECK (kind IN (
        'planning_started', 'inputs_changed', 'draft_edited', 'violations_observed', 'save_rejected', 'save_accepted')),
    occurred_at timestamptz NOT NULL,
    input_revision bigint NOT NULL CHECK (input_revision > 0),
    draft_revision bigint NOT NULL CHECK (draft_revision > 0),
    detail jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(detail) = 'object'),
    PRIMARY KEY (session_id, sequence_no)
);

-- Violations are recorded once per revision pair.
CREATE UNIQUE INDEX planning_events_violations_once_idx
    ON planning_events (session_id, input_revision, draft_revision) WHERE kind = 'violations_observed';

-- +goose Down
LOCK TABLE planning_sessions IN ACCESS EXCLUSIVE MODE;
-- Every other planning row belongs to a session, so a database without
-- sessions holds no planning data.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM planning_sessions) THEN
        RAISE EXCEPTION 'planning data exists; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE planning_events;
DROP TABLE schedule_save_requests;
DROP TABLE planning_calendar_uses;
DROP TABLE schedule_stop_options;
DROP TABLE schedule_stops;
DROP TABLE schedule_participants;
ALTER TABLE schedules DROP CONSTRAINT schedules_current_revision_fkey;
DROP TABLE schedule_revisions;
DROP TABLE schedules;
DROP TABLE planning_sessions;
