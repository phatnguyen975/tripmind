-- +goose Up
CREATE TABLE agent_runs (
    id uuid PRIMARY KEY,
    session_id uuid NOT NULL,
    actor_id uuid NOT NULL,
    start_key text NOT NULL CHECK (char_length(start_key) BETWEEN 1 AND 128),
    start_digest bytea NOT NULL CHECK (octet_length(start_digest) = 32),
    input_revision bigint NOT NULL CHECK (input_revision > 0),
    input_snapshot jsonb NOT NULL CHECK (jsonb_typeof(input_snapshot) = 'object'),
    checked_release_id uuid NOT NULL REFERENCES checked_releases (id),
    model_profile_version text NOT NULL CHECK (model_profile_version <> ''),
    weather_evidence jsonb CHECK (jsonb_typeof(weather_evidence) = 'object'),
    stage text NOT NULL CHECK (stage IN ('proposal', 'generation', 'repair')),
    state text NOT NULL CHECK (state IN (
        'queued', 'processing', 'awaiting_confirmation', 'completed', 'limited', 'failed', 'cancelled')),
    stage_revision bigint NOT NULL CHECK (stage_revision > 0),
    progress_revision bigint NOT NULL CHECK (progress_revision > 0),
    progress_code text,
    outcome_code text,
    queued_at timestamptz NOT NULL,
    claim_token uuid,
    claim_expires_at timestamptz,
    tool_attempt_count integer NOT NULL DEFAULT 0 CHECK (tool_attempt_count >= 0),
    repair_rounds_used integer NOT NULL DEFAULT 0 CHECK (repair_rounds_used >= 0),
    processing_ms integer NOT NULL DEFAULT 0 CHECK (processing_ms >= 0),
    admitted_at timestamptz NOT NULL,
    first_processing_at timestamptz,
    finished_at timestamptz,
    checkpoint jsonb CHECK (jsonb_typeof(checkpoint) = 'object'),
    selection_revision bigint,
    UNIQUE (actor_id, start_key),
    UNIQUE (id, session_id),
    FOREIGN KEY (session_id, actor_id) REFERENCES planning_sessions (id, creator_id),
    CONSTRAINT agent_runs_lease_check CHECK (
        (claim_token IS NOT NULL) = (state = 'processing')
        AND (claim_expires_at IS NOT NULL) = (state = 'processing')),
    CONSTRAINT agent_runs_finished_check CHECK (
        (finished_at IS NOT NULL) = (state IN ('completed', 'limited', 'failed', 'cancelled')))
);

CREATE INDEX agent_runs_queued_idx ON agent_runs (queued_at, id) WHERE state = 'queued';
CREATE INDEX agent_runs_expired_idx ON agent_runs (claim_expires_at, id) WHERE state = 'processing';

CREATE TABLE agent_candidate_selections (
    run_id uuid NOT NULL REFERENCES agent_runs (id),
    selection_revision bigint NOT NULL CHECK (selection_revision > 0),
    proposal jsonb NOT NULL CHECK (jsonb_typeof(proposal) = 'object'),
    pinned_place_ids text[] NOT NULL,
    removed_place_ids text[] NOT NULL,
    confirmed_at timestamptz,
    confirmation_digest bytea CHECK (octet_length(confirmation_digest) = 32),
    PRIMARY KEY (run_id, selection_revision),
    CHECK ((confirmed_at IS NULL) = (confirmation_digest IS NULL))
);

ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_selection_fkey
    FOREIGN KEY (id, selection_revision) REFERENCES agent_candidate_selections (run_id, selection_revision);

CREATE TABLE agent_run_events (
    run_id uuid NOT NULL REFERENCES agent_runs (id),
    event_no bigint NOT NULL CHECK (event_no > 0),
    stage_revision bigint NOT NULL CHECK (stage_revision > 0),
    event_type text NOT NULL,
    recorded_at timestamptz NOT NULL,
    outcome text NOT NULL,
    details jsonb NOT NULL CHECK (jsonb_typeof(details) = 'object'),
    PRIMARY KEY (run_id, event_no)
);

ALTER TABLE planning_sessions
    ADD COLUMN current_run_id uuid,
    ADD COLUMN draft_run_id uuid,
    ADD CONSTRAINT planning_sessions_current_run_fkey
        FOREIGN KEY (current_run_id, id) REFERENCES agent_runs (id, session_id),
    ADD CONSTRAINT planning_sessions_draft_run_fkey
        FOREIGN KEY (draft_run_id, id) REFERENCES agent_runs (id, session_id),
    ADD CONSTRAINT planning_sessions_agent_pointers_check CHECK (
        mode = 'agent' OR (current_run_id IS NULL AND draft_run_id IS NULL)),
    ADD CONSTRAINT planning_sessions_draft_run_requires_draft_check CHECK (draft_run_id IS NULL OR draft IS NOT NULL);

ALTER TABLE planning_calendar_uses
    ADD COLUMN run_id uuid REFERENCES agent_runs (id),
    ALTER COLUMN schedule_id DROP NOT NULL,
    ALTER COLUMN revision_no DROP NOT NULL,
    DROP CONSTRAINT planning_calendar_uses_schedule_id_revision_no_calendar_yea_key,
    DROP CONSTRAINT planning_calendar_uses_schedule_id_revision_no_fkey,
    ADD CONSTRAINT planning_calendar_uses_schedule_revision_fkey
        FOREIGN KEY (schedule_id, revision_no) REFERENCES schedule_revisions (schedule_id, revision_no) MATCH FULL,
    ADD CONSTRAINT planning_calendar_uses_owner_check CHECK (
        (run_id IS NOT NULL AND schedule_id IS NULL AND revision_no IS NULL)
        OR (run_id IS NULL AND schedule_id IS NOT NULL AND revision_no IS NOT NULL));

CREATE UNIQUE INDEX planning_calendar_uses_schedule_year_idx
    ON planning_calendar_uses (schedule_id, revision_no, calendar_year) WHERE schedule_id IS NOT NULL;
CREATE UNIQUE INDEX planning_calendar_uses_run_year_idx
    ON planning_calendar_uses (run_id, calendar_year) WHERE run_id IS NOT NULL;

-- +goose Down
LOCK TABLE planning_sessions, agent_runs IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM agent_runs)
       OR EXISTS (SELECT 1 FROM planning_sessions WHERE mode = 'agent') THEN
        RAISE EXCEPTION 'Agent Mode data exists; retain the schema and recover forward';
    END IF;
END
$$;
-- +goose StatementEnd

DROP INDEX planning_calendar_uses_run_year_idx;
DROP INDEX planning_calendar_uses_schedule_year_idx;
ALTER TABLE planning_calendar_uses
    DROP CONSTRAINT planning_calendar_uses_owner_check,
    DROP CONSTRAINT planning_calendar_uses_schedule_revision_fkey,
    DROP COLUMN run_id,
    ALTER COLUMN schedule_id SET NOT NULL,
    ALTER COLUMN revision_no SET NOT NULL,
    ADD UNIQUE (schedule_id, revision_no, calendar_year),
    ADD FOREIGN KEY (schedule_id, revision_no) REFERENCES schedule_revisions (schedule_id, revision_no);

ALTER TABLE planning_sessions DROP COLUMN current_run_id, DROP COLUMN draft_run_id;
DROP TABLE agent_run_events;
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_selection_fkey;
DROP TABLE agent_candidate_selections;
DROP TABLE agent_runs;
