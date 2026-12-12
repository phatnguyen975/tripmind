-- name: ReadAgentStageInputs :one
-- Access is already fenced by the current claim in the caller's transaction.
SELECT input_snapshot, checked_release_id, checkpoint FROM agent_runs
WHERE id = sqlc.arg(run_id);

-- name: ListAgentStageCalendarPins :many
SELECT calendar_release_id, calendar_year FROM planning_calendar_uses
WHERE run_id = sqlc.arg(run_id)
ORDER BY calendar_year;
