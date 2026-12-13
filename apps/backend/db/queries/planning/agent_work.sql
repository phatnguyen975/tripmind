-- name: LockAgentProcessingCapacity :exec
-- Claimers serialize the capacity check and lease assignment. Transitions
-- that release a slot need no capacity lock because they only lower usage.
SELECT pg_advisory_xact_lock(hashtextextended('planning-agent-processing', 0));

-- name: CountLiveAgentClaims :one
SELECT count(*)::bigint
FROM (SELECT 1 FROM agent_runs
    WHERE state = 'processing' AND claim_expires_at > sqlc.arg(claimed_at)
    LIMIT sqlc.arg(processing_limit)::bigint) AS live;

-- name: LockExpiredAgentWork :one
-- Claim only locks the run row. It never waits for a workspace or authority
-- lock while holding that row. Publication rechecks both under their locks.
SELECT r.id, r.actor_id, s.group_id, r.state
FROM agent_runs r
JOIN planning_sessions s ON s.id = r.session_id AND s.current_run_id = r.id
JOIN accounts a ON a.id = r.actor_id
WHERE r.state = 'processing' AND r.claim_expires_at <= sqlc.arg(claimed_at)
    AND s.mode = 'agent' AND s.state = 'open' AND s.input_revision = r.input_revision
    AND a.role = 'member' AND a.status = 'active'
    AND NOT (r.id = ANY(sqlc.arg(skipped_run_ids)::uuid[]))
    -- A server takes only the stages it runs; NULL takes every stage. A run of
    -- another bundle is taken at any stage, to end as profileUnavailable.
    AND (sqlc.narg(stages)::text[] IS NULL OR r.stage = ANY(sqlc.narg(stages)::text[])
        OR r.model_profile_version <> sqlc.arg(profile_version))
    -- Generation and repair work from a confirmed selection only.
    AND (r.stage = 'proposal' OR EXISTS (SELECT 1 FROM agent_candidate_selections c
        WHERE c.run_id = r.id AND c.selection_revision = r.selection_revision AND c.confirmed_at IS NOT NULL))
ORDER BY r.claim_expires_at, r.id
LIMIT 1
FOR UPDATE OF r SKIP LOCKED;

-- name: LockQueuedAgentWork :one
SELECT r.id, r.actor_id, s.group_id, r.state
FROM agent_runs r
JOIN planning_sessions s ON s.id = r.session_id AND s.current_run_id = r.id
JOIN accounts a ON a.id = r.actor_id
WHERE r.state = 'queued' AND r.queued_at <= sqlc.arg(claimed_at)
    AND s.mode = 'agent' AND s.state = 'open' AND s.input_revision = r.input_revision
    AND a.role = 'member' AND a.status = 'active'
    AND NOT (r.id = ANY(sqlc.arg(skipped_run_ids)::uuid[]))
    -- A server takes only the stages it runs; NULL takes every stage. A run of
    -- another bundle is taken at any stage, to end as profileUnavailable.
    AND (sqlc.narg(stages)::text[] IS NULL OR r.stage = ANY(sqlc.narg(stages)::text[])
        OR r.model_profile_version <> sqlc.arg(profile_version))
    -- Generation and repair work from a confirmed selection only.
    AND (r.stage = 'proposal' OR EXISTS (SELECT 1 FROM agent_candidate_selections c
        WHERE c.run_id = r.id AND c.selection_revision = r.selection_revision AND c.confirmed_at IS NOT NULL))
ORDER BY r.queued_at, r.id
LIMIT 1
FOR UPDATE OF r SKIP LOCKED;

-- name: AssignAgentClaim :one
UPDATE agent_runs r
SET state = 'processing', claim_token = gen_random_uuid(), claim_expires_at = sqlc.arg(expires_at),
    first_processing_at = coalesce(r.first_processing_at, sqlc.arg(claimed_at)),
    processing_accounted_at = sqlc.arg(claimed_at),
    progress_revision = r.progress_revision + 1,
    progress_code = CASE
        WHEN r.state = 'processing' AND r.progress_code IS NOT NULL THEN r.progress_code
        WHEN r.stage = 'proposal' THEN 'findingCandidates'
        WHEN r.stage = 'repair' THEN 'repairingDraft'
        ELSE 'buildingSchedule'
    END
FROM planning_sessions s
WHERE r.id = sqlc.arg(run_id) AND s.id = r.session_id
    AND s.current_run_id = r.id AND s.state = 'open' AND s.input_revision = r.input_revision
RETURNING r.id, r.session_id, r.actor_id, r.claim_token, r.claim_expires_at,
    r.stage, r.stage_revision, r.input_revision, r.selection_revision,
    s.draft_revision, r.model_profile_version, r.queued_at, coalesce(r.progress_code, '')::text AS milestone;

-- name: LockCurrentAgentClaim :one
-- Authority and the workspace are locked first. The caller samples its clock
-- after this lock is acquired so contended writes cannot use an old time.
SELECT r.claim_expires_at
FROM agent_runs r
JOIN planning_sessions s ON s.id = r.session_id AND s.current_run_id = r.id
WHERE r.id = sqlc.arg(run_id) AND r.session_id = sqlc.arg(session_id)
    AND r.actor_id = sqlc.arg(actor_id) AND r.claim_token = sqlc.arg(claim_token)
    AND r.state = 'processing' AND r.stage = sqlc.arg(stage)
    AND r.stage_revision = sqlc.arg(stage_revision)
    AND r.model_profile_version = sqlc.arg(model_profile_version)
    AND r.input_revision = sqlc.arg(input_revision)
    AND r.selection_revision IS NOT DISTINCT FROM sqlc.narg(selection_revision)::bigint
    AND s.mode = 'agent' AND s.state = 'open' AND s.input_revision = r.input_revision
    -- A draft edit fences the proposal stage only. Later stages go on and
    -- replace the draft only while it is the one they started from.
    AND (r.stage <> 'proposal' OR s.draft_revision = sqlc.arg(draft_revision))
FOR UPDATE OF r;

-- name: UpdateClaimedAgentProgress :one
-- The caller holds the current claim lock and has checked its expiry.
UPDATE agent_runs
SET state = sqlc.arg(next_state)::text,
    checkpoint = coalesce(sqlc.narg(checkpoint)::jsonb, checkpoint),
    selection_revision = coalesce(sqlc.narg(new_selection_revision)::bigint, selection_revision),
    progress_code = sqlc.arg(milestone),
    progress_revision = progress_revision + 1,
    stage_revision = stage_revision + CASE WHEN sqlc.arg(next_state)::text = 'processing' THEN 0 ELSE 1 END,
    claim_token = CASE WHEN sqlc.arg(next_state)::text = 'processing' THEN claim_token END,
    claim_expires_at = CASE WHEN sqlc.arg(next_state)::text = 'processing' THEN claim_expires_at END,
    processing_accounted_at = CASE WHEN sqlc.arg(next_state)::text = 'processing' THEN processing_accounted_at END,
    outcome_code = nullif(sqlc.arg(outcome_code)::text, ''),
    finished_at = CASE WHEN sqlc.arg(next_state)::text IN ('completed', 'limited', 'failed', 'cancelled')
        THEN sqlc.arg(recorded_at)::timestamptz END
WHERE id = sqlc.arg(run_id)
RETURNING stage_revision;

-- name: AppendClaimedAgentProgress :exec
-- All event writers serialize on the run row before allocating an event number.
INSERT INTO agent_run_events (run_id, event_no, stage_revision, event_type, recorded_at, outcome, details)
SELECT sqlc.arg(run_id), coalesce(max(event_no), 0) + 1, sqlc.arg(stage_revision), 'progress',
    sqlc.arg(recorded_at), 'succeeded', jsonb_strip_nulls(jsonb_build_object(
        'v', 1, 'milestone', sqlc.arg(milestone)::text, 'reason', nullif(sqlc.arg(outcome_code)::text, ''),
        'state', nullif(sqlc.arg(state)::text, '')))
FROM agent_run_events WHERE run_id = sqlc.arg(run_id);
