-- name: ReadAgentStageInputs :one
-- Access is already fenced by the current claim in the caller's transaction.
SELECT r.input_snapshot, r.checked_release_id, r.checkpoint, r.progress_revision,
    COALESCE((SELECT greatest(0, extract(epoch FROM (r.queued_at - e.recorded_at)) * 1000)::bigint
        FROM agent_run_events e WHERE e.run_id = r.id AND e.event_type = 'progress'
            AND e.details->>'state' = 'awaiting_confirmation' AND e.recorded_at <= r.queued_at
        ORDER BY e.event_no DESC LIMIT 1), 0)::bigint AS confirmation_wait_ms
FROM agent_runs r WHERE r.id = sqlc.arg(run_id);

-- name: SaveAgentClaimedCheckpoint :exec
-- The caller holds the current claim lock. This publishes no progress.
UPDATE agent_runs SET checkpoint = sqlc.arg(checkpoint)::jsonb WHERE id = sqlc.arg(run_id);

-- name: ListAgentStageCalendarPins :many
SELECT calendar_release_id, calendar_year FROM planning_calendar_uses
WHERE run_id = sqlc.arg(run_id)
ORDER BY calendar_year;

-- name: ReadAgentMandatoryCheckOutcomes :many
-- A later cost check or repair invalidates an older successful pair.
SELECT coalesce(e.details->>'operation', '')::text AS operation, e.outcome
FROM agent_run_events e
WHERE e.run_id = sqlc.arg(run_id) AND e.stage_revision = sqlc.arg(stage_revision)
    AND e.details->'selectionRevision' = to_jsonb(sqlc.narg(selection_revision)::bigint)
    AND e.details->>'operation' IN ('costCheck', 'validationCheck', 'repair')
ORDER BY e.event_no DESC LIMIT 2;

-- name: InsertAgentProposalSelection :exec
-- The caller holds the current claim lock. Revision one starts unconfirmed
-- with nothing pinned or removed.
INSERT INTO agent_candidate_selections (run_id, selection_revision, proposal, pinned_place_ids, removed_place_ids)
VALUES (sqlc.arg(run_id), sqlc.arg(selection_revision), sqlc.arg(proposal), '{}', '{}');
