-- name: FindPlanningAgentRun :one
-- Scope the persisted run to both the workspace and its creator. The
-- application separately checks the creator's current access.
SELECT r.id, r.state, r.stage, r.stage_revision, r.progress_revision, r.progress_code,
    r.outcome_code, r.input_revision, r.selection_revision,
    r.tool_attempt_count, r.repair_rounds_used, r.processing_ms,
    -- A complete proposal has a selection; any other is kept in the checkpoint.
    COALESCE(r.checkpoint->'data' ? 'proposal', false)::boolean AS checkpoint_proposal,
    -- The result the checkpoint holds and what published it.
    (r.checkpoint->'data'->'result')::jsonb AS checkpoint_result,
    (r.checkpoint->'data'->'published')::jsonb AS checkpoint_published,
    COALESCE(s.state = 'open' AND s.current_run_id = r.id AND s.input_revision = r.input_revision, false)::boolean AS current_workspace
FROM agent_runs r
JOIN planning_sessions s ON s.id = r.session_id
WHERE r.id = sqlc.arg(run_id)
    AND r.session_id = sqlc.arg(session_id)
    AND r.actor_id = sqlc.arg(actor_id)
    AND s.mode = 'agent';

-- name: LockAgentPendingCapacity :exec
-- Every transition that adds queued work takes this lock before the workspace.
SELECT pg_advisory_xact_lock(hashtextextended('planning-agent-pending', 0));

-- name: CountPendingAgentRuns :one
SELECT count(*)::bigint
FROM (SELECT 1 FROM agent_runs WHERE state = 'queued' LIMIT sqlc.arg(pending_limit)::bigint) AS pending;

-- name: FindAgentStartReceipt :one
SELECT id, start_digest FROM agent_runs
WHERE actor_id = sqlc.arg(actor_id) AND start_key = sqlc.arg(start_key);

-- name: InsertQueuedAgentRun :one
INSERT INTO agent_runs (
    id, session_id, actor_id, start_key, start_digest, usage_counter_id, input_revision, input_snapshot, checked_release_id,
    model_profile_version, stage, state, stage_revision, progress_revision, progress_code, queued_at, admitted_at
)
VALUES (
    gen_random_uuid(), sqlc.arg(session_id), sqlc.arg(actor_id), sqlc.arg(start_key), sqlc.arg(start_digest), sqlc.narg(usage_counter_id)::uuid,
    sqlc.arg(input_revision), sqlc.arg(input_snapshot), sqlc.arg(checked_release_id), sqlc.arg(model_profile_version),
    'proposal', 'queued', 1, 1, 'queued', sqlc.arg(admitted_at), sqlc.arg(admitted_at)
)
ON CONFLICT (actor_id, start_key) DO NOTHING
RETURNING id;

-- name: LockAgentQuotaSetting :one
SELECT scope, daily_limit
FROM agent_quota_settings
WHERE scope = sqlc.arg(scope)
FOR SHARE;

-- name: EnsureIndividualDailyUsageCounter :exec
INSERT INTO agent_daily_usage_counters (id, account_id, local_date, admitted_count)
VALUES (gen_random_uuid(), sqlc.arg(account_id), sqlc.arg(local_date), 0)
ON CONFLICT (account_id, local_date) WHERE account_id IS NOT NULL DO NOTHING;

-- name: EnsureGroupDailyUsageCounter :exec
INSERT INTO agent_daily_usage_counters (id, group_id, local_date, admitted_count)
VALUES (gen_random_uuid(), sqlc.arg(group_id), sqlc.arg(local_date), 0)
ON CONFLICT (group_id, local_date) WHERE group_id IS NOT NULL DO NOTHING;

-- name: LockIndividualDailyUsageCounter :one
SELECT id, admitted_count
FROM agent_daily_usage_counters
WHERE account_id = sqlc.arg(account_id) AND local_date = sqlc.arg(local_date)
FOR UPDATE;

-- name: LockGroupDailyUsageCounter :one
SELECT id, admitted_count
FROM agent_daily_usage_counters
WHERE group_id = sqlc.arg(group_id) AND local_date = sqlc.arg(local_date)
FOR UPDATE;

-- name: IncrementDailyUsageCounter :exec
UPDATE agent_daily_usage_counters
SET admitted_count = admitted_count + 1
WHERE id = sqlc.arg(id);

-- name: InsertAgentRunCalendarPin :exec
INSERT INTO planning_calendar_uses (id, run_id, calendar_release_id, calendar_year)
VALUES (gen_random_uuid(), sqlc.arg(run_id), sqlc.arg(calendar_release_id), sqlc.arg(calendar_year));

-- name: InsertAgentRunInitialProgress :exec
INSERT INTO agent_run_events (run_id, event_no, stage_revision, event_type, recorded_at, outcome, details)
VALUES (sqlc.arg(run_id), 1, 1, 'progress', sqlc.arg(recorded_at), 'succeeded', '{"v":1,"milestone":"queued"}');

-- name: LockPendingSessionAgentRuns :many
-- The caller holds the workspace write lock before taking the ordered run locks.
SELECT id
FROM agent_runs
WHERE session_id = sqlc.arg(session_id)
    AND (sqlc.narg(keep_run_id)::uuid IS NULL OR id <> sqlc.narg(keep_run_id)::uuid)
    AND state IN ('queued', 'processing', 'awaiting_confirmation')
ORDER BY id
FOR UPDATE;

-- name: CancelPendingAgentRuns :many
-- It returns each cancelled run with its committed processing time.
WITH cancelled AS (
    UPDATE agent_runs
    SET state = 'cancelled', claim_token = NULL, claim_expires_at = NULL, processing_accounted_at = NULL,
        stage_revision = stage_revision + 1, progress_revision = progress_revision + 1,
        progress_code = 'finished', outcome_code = sqlc.arg(reason)::text, finished_at = sqlc.arg(finished_at)
    WHERE id = ANY(sqlc.arg(run_ids)::uuid[])
    RETURNING id, stage, stage_revision, processing_ms, finished_at, outcome_code
), interrupted AS (
    UPDATE agent_run_events e
    SET outcome = 'interrupted', details = e.details || jsonb_build_object('interruptedAt', c.finished_at)
    FROM cancelled c
    WHERE e.run_id = c.id AND e.outcome = 'reserved'
), finished AS (
    INSERT INTO agent_run_events (run_id, event_no, stage_revision, event_type, recorded_at, outcome, details)
    SELECT c.id, COALESCE((SELECT max(event_no) FROM agent_run_events WHERE run_id = c.id), 0) + 1,
        c.stage_revision, 'progress', c.finished_at, 'succeeded',
        jsonb_build_object('v', 1, 'milestone', 'finished', 'reason', c.outcome_code)
    FROM cancelled c
)
SELECT c.id, c.stage, c.stage_revision, c.processing_ms
FROM cancelled c
ORDER BY c.id;

-- name: SetCurrentAgentRun :execrows
UPDATE planning_sessions
SET current_run_id = sqlc.arg(run_id)
WHERE id = sqlc.arg(session_id);

-- name: ReadAgentRunProposal :one
-- One statement, so the proposal is read with the selection revision it belongs
-- to. It is scoped like the run lookup and locks nothing.
SELECT r.input_revision, r.input_snapshot, r.checked_release_id, v.version AS release_version,
    r.checkpoint, r.selection_revision, c.proposal, c.pinned_place_ids, c.removed_place_ids,
    (c.confirmed_at IS NOT NULL)::boolean AS confirmed
FROM agent_runs r
JOIN planning_sessions s ON s.id = r.session_id
JOIN checked_releases v ON v.id = r.checked_release_id
LEFT JOIN agent_candidate_selections c ON c.run_id = r.id AND c.selection_revision = r.selection_revision
WHERE r.id = sqlc.arg(run_id)
    AND r.session_id = sqlc.arg(session_id)
    AND r.actor_id = sqlc.arg(actor_id)
    AND s.mode = 'agent';

-- name: LockAgentSelectionRun :one
-- The caller holds the workspace lock. The run lock orders a selection write
-- against the other writers of the run.
SELECT r.state, r.input_revision, r.selection_revision,
    COALESCE(s.current_run_id = r.id, false)::boolean AS current_run, s.state AS session_state,
    s.input_revision AS session_input_revision, sch.id AS schedule_id
FROM agent_runs r
JOIN planning_sessions s ON s.id = r.session_id
LEFT JOIN schedules sch ON sch.session_id = s.id
WHERE r.id = sqlc.arg(run_id)
    AND r.session_id = sqlc.arg(session_id)
    AND r.actor_id = sqlc.arg(actor_id)
    AND s.mode = 'agent'
FOR UPDATE OF r;

-- name: ReadAgentCandidateSelection :one
SELECT proposal, pinned_place_ids, removed_place_ids, (confirmed_at IS NOT NULL)::boolean AS confirmed
FROM agent_candidate_selections
WHERE run_id = sqlc.arg(run_id) AND selection_revision = sqlc.arg(selection_revision);

-- name: InsertRevisedAgentSelection :exec
-- A revision keeps its predecessor's proposal and starts unconfirmed. Stored
-- revisions are never changed.
INSERT INTO agent_candidate_selections (run_id, selection_revision, proposal, pinned_place_ids, removed_place_ids)
SELECT previous.run_id, previous.selection_revision + 1, previous.proposal,
    sqlc.arg(pinned_place_ids)::text[], sqlc.arg(removed_place_ids)::text[]
FROM agent_candidate_selections previous
WHERE previous.run_id = sqlc.arg(run_id) AND previous.selection_revision = sqlc.arg(previous_revision);

-- name: AdvanceAgentRunSelection :one
-- Reopening returns an ended run to the proposal's wait for confirmation and
-- drops the old result projection. Charges and history stay as they are.
UPDATE agent_runs
SET selection_revision = sqlc.arg(selection_revision)::bigint,
    progress_revision = progress_revision + 1,
    state = CASE WHEN sqlc.arg(reopen)::boolean THEN 'awaiting_confirmation' ELSE state END,
    stage = CASE WHEN sqlc.arg(reopen)::boolean THEN 'proposal' ELSE stage END,
    stage_revision = stage_revision + CASE WHEN sqlc.arg(reopen)::boolean THEN 1 ELSE 0 END,
    progress_code = CASE WHEN sqlc.arg(reopen)::boolean THEN 'findingCandidates' ELSE progress_code END,
    outcome_code = CASE WHEN NOT sqlc.arg(reopen)::boolean THEN outcome_code END,
    finished_at = CASE WHEN NOT sqlc.arg(reopen)::boolean THEN finished_at END,
    checkpoint = CASE WHEN sqlc.arg(reopen)::boolean
        THEN checkpoint #- '{data,result}' #- '{data,published}' ELSE checkpoint END
WHERE id = sqlc.arg(run_id)
RETURNING stage_revision, coalesce(progress_code, '')::text AS milestone;

-- name: SealAgentSelection :exec
-- A sealed revision is never written again.
UPDATE agent_candidate_selections
SET confirmed_at = sqlc.arg(confirmed_at), confirmation_digest = sqlc.arg(confirmation_digest)
WHERE run_id = sqlc.arg(run_id) AND selection_revision = sqlc.arg(selection_revision) AND confirmed_at IS NULL;

-- name: QueueAgentGeneration :one
UPDATE agent_runs
SET state = 'queued', stage = 'generation', stage_revision = stage_revision + 1,
    progress_revision = progress_revision + 1, progress_code = 'queued', queued_at = sqlc.arg(queued_at)
WHERE id = sqlc.arg(run_id)
RETURNING stage_revision;

-- name: RecordAgentResultAdoption :one
-- The caller holds the workspace and run locks. An adoption changes the run's
-- snapshot, so it advances the progress revision.
UPDATE agent_runs
SET checkpoint = sqlc.arg(checkpoint)::jsonb, progress_revision = progress_revision + 1
WHERE id = sqlc.arg(run_id)
RETURNING stage_revision, coalesce(progress_code, '')::text AS milestone;
