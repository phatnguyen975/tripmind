-- name: FindPlanningAgentRun :one
-- Scope the persisted run to both the workspace and its creator. The
-- application separately checks the creator's current access.
SELECT id, state, stage, stage_revision, progress_revision, progress_code,
    outcome_code, input_revision, selection_revision
FROM agent_runs
WHERE id = sqlc.arg(run_id)
    AND session_id = sqlc.arg(session_id)
    AND actor_id = sqlc.arg(actor_id);
