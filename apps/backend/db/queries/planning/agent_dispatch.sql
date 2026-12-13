-- name: ReadAgentDispatchUsage :one
-- The caller holds the run lock from the claim guard for this read and write.
SELECT tool_attempt_count, repair_rounds_used, processing_ms, processing_accounted_at,
    EXISTS (SELECT 1 FROM agent_run_events e WHERE e.run_id = r.id AND e.outcome = 'reserved') AS has_pending
FROM agent_runs r WHERE r.id = sqlc.arg(run_id);

-- name: UpdateAgentDispatchUsage :exec
UPDATE agent_runs
SET tool_attempt_count = sqlc.arg(tool_attempt_count), repair_rounds_used = sqlc.arg(repair_rounds_used),
    processing_ms = sqlc.arg(processing_ms), processing_accounted_at = sqlc.arg(accounted_at)
WHERE id = sqlc.arg(run_id);

-- name: AppendAgentDispatchReservation :one
-- The first event carries the time charge for the whole batch. Every attempt,
-- including one the gateway rejects, has its own ordered event identity.
WITH first_event AS (
    SELECT (COALESCE(max(e.event_no), 0) + 1)::bigint AS first_no
    FROM agent_run_events e WHERE e.run_id = sqlc.arg(run_id)
), inserted AS (
    INSERT INTO agent_run_events (run_id, event_no, stage_revision, event_type, recorded_at, outcome, details)
    SELECT sqlc.arg(run_id), f.first_no + attempt.position - 1, sqlc.arg(stage_revision),
        sqlc.arg(event_type), sqlc.arg(recorded_at), 'reserved',
        jsonb_build_object('v', 1, 'reservationEvent', f.first_no, 'operation', sqlc.arg(operation)::text,
            'selectionRevision', sqlc.narg(selection_revision)::bigint)
        || CASE WHEN attempt.position = 1 THEN jsonb_build_object(
            'attemptCount', sqlc.arg(attempt_count)::integer, 'reservedMs', sqlc.arg(reserved_ms)::integer,
            'deadline', sqlc.arg(deadline)::timestamptz) ELSE '{}'::jsonb END
    FROM first_event f CROSS JOIN generate_series(1, sqlc.arg(attempt_count)::integer) AS attempt(position)
    RETURNING event_no
)
SELECT min(event_no)::bigint AS first_no FROM inserted;

-- name: ReadAgentDispatchReservation :one
SELECT outcome, recorded_at, details
FROM agent_run_events
WHERE run_id = sqlc.arg(run_id) AND event_no = sqlc.arg(event_no) AND stage_revision = sqlc.arg(stage_revision);

-- name: SettleAgentDispatchReservation :execrows
UPDATE agent_run_events e
SET outcome = attempt.outcome,
    details = e.details || (sqlc.arg(evidence)::jsonb->(attempt.position::integer - 1))
    || CASE WHEN attempt.position = 1 THEN jsonb_build_object(
        'completedAt', sqlc.arg(completed_at)::timestamptz, 'durationMs', sqlc.arg(duration_ms)::bigint)
        ELSE '{}'::jsonb END
FROM unnest(sqlc.arg(outcomes)::text[]) WITH ORDINALITY AS attempt(outcome, position)
WHERE e.run_id = sqlc.arg(run_id) AND e.stage_revision = sqlc.arg(stage_revision)
    AND e.event_no = sqlc.arg(first_no)::bigint + attempt.position - 1 AND e.outcome = 'reserved'
    AND e.details->'reservationEvent' = to_jsonb(sqlc.arg(first_no)::bigint);

-- name: ListAgentDispatchOutcomes :many
SELECT outcome FROM agent_run_events
WHERE run_id = sqlc.arg(run_id) AND stage_revision = sqlc.arg(stage_revision)
    AND event_no >= sqlc.arg(first_no)::bigint AND event_no < sqlc.arg(first_no)::bigint + sqlc.arg(attempt_count)::integer
    AND details->'reservationEvent' = to_jsonb(sqlc.arg(first_no)::bigint)
ORDER BY event_no;

-- name: InterruptAgentDispatchReservations :exec
-- Recovery preserves both the counted attempts and the original time charge.
UPDATE agent_run_events
SET outcome = 'interrupted', details = details || jsonb_build_object('interruptedAt', sqlc.arg(interrupted_at)::timestamptz)
WHERE run_id = sqlc.arg(run_id) AND outcome = 'reserved';
