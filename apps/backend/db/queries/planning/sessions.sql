-- name: LockEligibleCreator :one
-- Locks the account row against a concurrent suspension until the transaction
-- ends, and finds nothing unless the account is an active member. A start takes
-- this lock before the creator's advisory lock.
SELECT display_name
FROM accounts
WHERE id = $1 AND role = 'member' AND status = 'active'
FOR SHARE;

-- name: LockOpenSessions :exec
-- Serializes the starts of one creator until the transaction ends. The share
-- lock on the account row cannot do that, because two starts hold it together.
SELECT pg_advisory_xact_lock(hashtextextended('planning-open:' || sqlc.arg(creator_id)::uuid::text, 0));

-- name: CountOpenPlanningSessions :one
SELECT count(*)
FROM planning_sessions
WHERE creator_id = $1 AND state = 'open';

-- name: InsertPlanningSession :one
-- A new Manual Mode session is open at revision 1 of its inputs and draft, and
-- its creation and update times are the start time.
INSERT INTO planning_sessions
    (id, creator_id, group_id, mode, state, input_revision, draft_revision, request, draft, created_at, updated_at)
VALUES
    (gen_random_uuid(), sqlc.arg(creator_id), sqlc.narg(group_id), 'manual', 'open', 1, 1,
     sqlc.arg(request)::jsonb, sqlc.arg(draft)::jsonb, sqlc.arg(at), sqlc.arg(at))
RETURNING id;

-- name: InsertPlanningEvent :exec
INSERT INTO planning_events (session_id, sequence_no, kind, occurred_at, input_revision, draft_revision, detail)
VALUES (sqlc.arg(session_id), sqlc.arg(sequence_no), sqlc.arg(kind), sqlc.arg(occurred_at),
        sqlc.arg(input_revision), sqlc.arg(draft_revision), sqlc.arg(detail)::jsonb);
