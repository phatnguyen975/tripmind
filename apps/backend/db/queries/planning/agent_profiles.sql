-- name: ReadAgentRunParty :one
-- The restricted input snapshot maps the run-local references. The creator's
-- role and status are read now, for Travel Groups to judge.
SELECT r.input_snapshot, s.group_id, r.actor_id, a.role, a.status
FROM agent_runs r
JOIN planning_sessions s ON s.id = r.session_id
JOIN accounts a ON a.id = r.actor_id
WHERE r.id = sqlc.arg(run_id);
