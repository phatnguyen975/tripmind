-- name: ReadAgentStageInputs :one
-- Access is already fenced by the current claim in the caller's transaction.
SELECT r.input_snapshot, r.checked_release_id, r.checkpoint,
    COALESCE((SELECT greatest(0, extract(epoch FROM (r.queued_at - e.recorded_at)) * 1000)::bigint
        FROM agent_run_events e WHERE e.run_id = r.id AND e.event_type = 'progress'
            AND e.details->>'state' = 'awaiting_confirmation' AND e.recorded_at <= r.queued_at
        ORDER BY e.event_no DESC LIMIT 1), 0)::bigint AS confirmation_wait_ms
FROM agent_runs r WHERE r.id = sqlc.arg(run_id);

-- name: ListAgentStageCalendarPins :many
SELECT calendar_release_id, calendar_year FROM planning_calendar_uses
WHERE run_id = sqlc.arg(run_id)
ORDER BY calendar_year;
