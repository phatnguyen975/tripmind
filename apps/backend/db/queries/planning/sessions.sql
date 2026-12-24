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
-- A new session is open at revision 1 of its inputs and draft, and
-- its creation and update times are the start time.
INSERT INTO planning_sessions
    (id, creator_id, group_id, mode, state, input_revision, draft_revision, request, draft, created_at, updated_at)
VALUES
    (gen_random_uuid(), sqlc.arg(creator_id), sqlc.narg(group_id), sqlc.arg(mode), 'open', 1, 1,
     sqlc.arg(request)::jsonb, sqlc.arg(draft)::jsonb, sqlc.arg(at), sqlc.arg(at))
RETURNING id;

-- name: InsertPlanningEvent :exec
INSERT INTO planning_events (session_id, sequence_no, kind, occurred_at, input_revision, draft_revision, detail)
VALUES (sqlc.arg(session_id), sqlc.arg(sequence_no), sqlc.arg(kind), sqlc.arg(occurred_at),
        sqlc.arg(input_revision), sqlc.arg(draft_revision), sqlc.arg(detail)::jsonb);

-- name: FindPlanningSession :one
-- The creator's session with the creator's current display name and, for a
-- saved session, its schedule. Both keys come from the caller, so a session
-- of another creator and a missing session are the same absence.
SELECT s.id, s.creator_id, s.group_id, s.mode, s.state, s.current_run_id, s.draft_run_id,
    s.input_revision, s.draft_revision, s.request, s.draft,
    s.created_at, s.updated_at, a.display_name AS creator_display_name, sch.id AS schedule_id
FROM planning_sessions s
JOIN accounts a ON a.id = s.creator_id
LEFT JOIN schedules sch ON sch.session_id = s.id
WHERE s.id = sqlc.arg(session_id) AND s.creator_id = sqlc.arg(creator_id)
    AND (sqlc.arg(include_agent)::boolean OR s.mode = 'manual');

-- name: ListOpenPlanningSessions :many
-- A keyset page of the creator's open sessions, most recently updated first and
-- then by identifier, served by planning_sessions_open_idx. The position is
-- the last session of the previous page: a row comparison would be wrong for
-- the mixed directions, so the two keys are compared separately. A group
-- session carries its group's name.
SELECT s.id, s.mode, s.group_id, g.name AS group_name,
    COALESCE(s.request -> 'days' -> 0 ->> 'date', '')::text AS start_date,
    COALESCE(s.request -> 'days' -> -1 ->> 'date', '')::text AS end_date,
    s.updated_at
FROM planning_sessions s
LEFT JOIN travel_groups g ON g.id = s.group_id
WHERE s.creator_id = sqlc.arg(creator_id) AND s.state = 'open'
    AND (s.mode = 'manual' OR (sqlc.arg(include_agent)::boolean
        AND (s.group_id IS NULL OR s.group_id = ANY(sqlc.arg(agent_group_ids)::uuid[]))))
    AND (sqlc.narg(after_updated_at)::timestamptz IS NULL
        OR s.updated_at < sqlc.narg(after_updated_at)::timestamptz
        OR (s.updated_at = sqlc.narg(after_updated_at)::timestamptz AND s.id > sqlc.narg(after_id)::uuid))
ORDER BY s.updated_at DESC, s.id ASC
LIMIT sqlc.arg(page_size);

-- name: CancelPlanningSession :one
-- Closes the creator's open session in one conditional update and finds
-- nothing for any other session. The update time stays the time of the last
-- accepted change to the inputs or draft.
UPDATE planning_sessions
SET state = 'cancelled'
WHERE id = sqlc.arg(session_id) AND creator_id = sqlc.arg(creator_id) AND state = 'open'
RETURNING id;

-- name: EditPlanningSession :one
-- Applies one accepted change to the creator's open session when the revision
-- the client edited is still current, and finds nothing otherwise. A change
-- that was evaluated against a draft also names its revision, which must be
-- current too, so an edit of the draft that committed in between is not lost.
-- The revisions advance by the steps given, and the update time never moves
-- backwards. The row stays locked until the transaction ends, which orders the
-- events of one session. A change that writes a draft also points the session
-- at the run its provenance names, or at none, so the two never disagree.
UPDATE planning_sessions
SET request = COALESCE(sqlc.narg(request)::jsonb, request),
    draft = COALESCE(sqlc.narg(draft)::jsonb, draft),
    draft_run_id = CASE WHEN sqlc.narg(draft)::jsonb IS NULL THEN draft_run_id
        ELSE (sqlc.narg(draft)::jsonb #>> '{provenance,runId}')::uuid END,
    input_revision = input_revision + sqlc.arg(input_step)::bigint,
    draft_revision = draft_revision + sqlc.arg(draft_step)::bigint,
    updated_at = GREATEST(updated_at, sqlc.arg(at)::timestamptz)
WHERE id = sqlc.arg(session_id) AND creator_id = sqlc.arg(creator_id) AND state = 'open'
    AND CASE sqlc.arg(basis)::text WHEN 'input' THEN input_revision ELSE draft_revision END = sqlc.arg(expected)::bigint
    AND (sqlc.narg(expected_input)::bigint IS NULL OR input_revision = sqlc.narg(expected_input)::bigint)
    AND (sqlc.narg(expected_draft)::bigint IS NULL OR draft_revision = sqlc.narg(expected_draft)::bigint)
RETURNING input_revision, draft_revision;

-- name: AppendPlanningEvent :exec
-- Records an event as the next of its session. The caller holds the session
-- row, so two writers never take the same sequence number.
INSERT INTO planning_events (session_id, sequence_no, kind, occurred_at, input_revision, draft_revision, detail)
SELECT sqlc.arg(session_id), COALESCE(max(sequence_no), 0) + 1, sqlc.arg(kind), sqlc.arg(occurred_at),
    sqlc.arg(input_revision), sqlc.arg(draft_revision), sqlc.arg(detail)::jsonb
FROM planning_events
WHERE session_id = sqlc.arg(session_id);

-- name: AppendViolationsObserved :execrows
-- Records that a revision pair was observed with violations, once: a pair that
-- has the event already gets no second one.
INSERT INTO planning_events (session_id, sequence_no, kind, occurred_at, input_revision, draft_revision, detail)
SELECT sqlc.arg(session_id), COALESCE(max(sequence_no), 0) + 1, 'violations_observed', sqlc.arg(occurred_at),
    sqlc.arg(input_revision), sqlc.arg(draft_revision), sqlc.arg(detail)::jsonb
FROM planning_events
WHERE session_id = sqlc.arg(session_id)
ON CONFLICT (session_id, input_revision, draft_revision) WHERE kind = 'violations_observed' DO NOTHING;
