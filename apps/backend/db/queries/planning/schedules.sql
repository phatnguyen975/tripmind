-- name: LockPublicationShared :exec
-- Takes the shared publication lock of a scope until the transaction ends. A
-- publication takes the same lock exclusively, so an import waits for every
-- Save in progress and a Save waits for an import, while two Saves do not wait
-- for each other. Scope 0 guards the checked data and a year guards that
-- year's holiday calendar.
SELECT pg_advisory_xact_lock_shared(1414547780, sqlc.arg(scope)::integer);

-- name: LockPlanningAccounts :many
-- Locks the creator and selected accounts against a concurrent suspension
-- until the transaction ends, in ascending ID order. A participant
-- who is not an active member is returned and not filtered out: the rules turn
-- that into a violation, and only the creator's row decides access. A missing
-- account returns no row.
SELECT id, COALESCE(role = 'member' AND status = 'active', false)::boolean AS eligible
FROM accounts
WHERE id = ANY(sqlc.arg(account_ids)::uuid[])
ORDER BY id
FOR SHARE;

-- name: LockPlanningSession :one
-- Locks the creator's session row until the transaction ends and returns its
-- state. Both keys come from the caller, so another creator's session and a
-- missing session are the same absence.
SELECT state
FROM planning_sessions
WHERE id = sqlc.arg(session_id) AND creator_id = sqlc.arg(creator_id)
FOR UPDATE;

-- name: InsertSchedule :exec
-- A schedule starts at revision 1. The deferred key to its current revision is
-- checked at commit, so the revision follows in the same transaction.
INSERT INTO schedules (id, session_id, creator_id, group_id, mode, current_revision_no, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(session_id), sqlc.arg(creator_id), sqlc.narg(group_id), sqlc.arg(mode), 1,
        sqlc.arg(at), sqlc.arg(at));

-- name: InsertScheduleRevision :exec
INSERT INTO schedule_revisions
    (schedule_id, revision_no, accepted_by, accepted_at, checked_release_id, origin_place_id,
     start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence, originating_run_id)
VALUES (sqlc.arg(schedule_id), sqlc.arg(revision_no), sqlc.arg(accepted_by), sqlc.arg(at), sqlc.arg(checked_release_id), sqlc.arg(origin_place_id),
        sqlc.arg(start_date), sqlc.arg(end_date), sqlc.arg(day_windows)::jsonb, sqlc.arg(budget_vnd),
        sqlc.arg(warnings)::jsonb, sqlc.arg(weather_evidence)::jsonb, sqlc.narg(originating_run_id));

-- name: InsertScheduleParticipant :exec
-- One traveler of an accepted revision with the accepted estimate and the
-- traveler's own cap at acceptance, null for none. This is the schedule's own
-- snapshot: the caps themselves are read only through the Travel Groups locked read.
INSERT INTO schedule_participants (schedule_id, revision_no, account_id, personal_cap_vnd, estimated_spend_vnd)
VALUES (sqlc.arg(schedule_id), sqlc.arg(revision_no), sqlc.arg(account_id), sqlc.narg(cap_at_acceptance), sqlc.arg(estimated_spend_vnd));

-- name: InsertScheduleStop :exec
INSERT INTO schedule_stops
    (schedule_id, revision_no, stop_id, day_date, position, starts_at, ends_at, checked_release_id, place_id)
VALUES (sqlc.arg(schedule_id), sqlc.arg(revision_no), sqlc.arg(stop_id), sqlc.arg(day_date), sqlc.arg(position), sqlc.arg(starts_at),
        sqlc.arg(ends_at), sqlc.arg(checked_release_id), sqlc.arg(place_id));

-- name: InsertScheduleStopOption :exec
INSERT INTO schedule_stop_options
    (schedule_id, revision_no, stop_id, account_id, option_id, checked_release_id, place_id, quantity)
VALUES (sqlc.arg(schedule_id), sqlc.arg(revision_no), sqlc.arg(stop_id), sqlc.arg(account_id), sqlc.arg(option_id),
        sqlc.arg(checked_release_id), sqlc.arg(place_id), sqlc.arg(quantity));

-- name: InsertPlanningCalendarUses :exec
-- Records the holiday calendar releases the revision relied on, one per covered
-- year that has a release. The year comes from the release itself.
INSERT INTO planning_calendar_uses (id, schedule_id, revision_no, calendar_release_id, calendar_year)
SELECT gen_random_uuid(), sqlc.arg(schedule_id), sqlc.arg(revision_no), r.id, r.calendar_year
FROM holiday_calendar_releases r
WHERE r.version = ANY(sqlc.arg(versions)::text[]);

-- name: LockScheduleForUpdate :one
-- Locks the saved schedule header row until the transaction ends so concurrent
-- shared updates serialize on the pointer check and successor insert.
SELECT id, creator_id, group_id, mode, current_revision_no
FROM schedules
WHERE id = sqlc.arg(schedule_id)
FOR UPDATE;

-- name: AdvanceScheduleRevision :execrows
-- Moves the current revision pointer and updated_at to the newly inserted
-- successor revision when the expected revision still matches.
UPDATE schedules
SET current_revision_no = sqlc.arg(next_revision_no),
    updated_at = sqlc.arg(at)
WHERE id = sqlc.arg(schedule_id) AND current_revision_no = sqlc.arg(expected_revision_no);

-- name: GetScheduleSaveRequest :one
-- The accepted Save an idempotency key of the creator is bound to.
SELECT schedule_id, revision_no, request_digest
FROM schedule_save_requests
WHERE actor_id = sqlc.arg(actor_id) AND save_key = sqlc.arg(save_key);

-- name: InsertScheduleSaveRequest :execrows
-- Binds the creator's idempotency key to the accepted Save and its digest. It
-- writes no row, and reports zero, when a concurrent Save bound the key first.
INSERT INTO schedule_save_requests (actor_id, save_key, request_digest, schedule_id, revision_no)
VALUES (sqlc.arg(actor_id), sqlc.arg(save_key), sqlc.arg(request_digest), sqlc.arg(schedule_id), 1)
ON CONFLICT (actor_id, save_key) DO NOTHING;

-- name: MarkPlanningSessionSaved :one
-- Closes the creator's open session as saved. The update time stays the time of
-- the last change to its inputs or draft.
UPDATE planning_sessions
SET state = 'saved'
WHERE id = sqlc.arg(session_id) AND creator_id = sqlc.arg(creator_id) AND state = 'open'
RETURNING input_revision, draft_revision;

-- name: GetSchedule :one
-- A schedule with its current revision, its creator's display name and the
-- version of the release it was accepted with. The originating run is private
-- to the server: no response carries it.
SELECT s.id, r.revision_no, s.creator_id, a.display_name AS creator_display_name, s.group_id, s.mode, s.created_at,
       r.checked_release_id, c.version AS release_version, r.origin_place_id, r.day_windows, r.budget_vnd, r.warnings,
       r.originating_run_id
FROM schedules s
JOIN schedule_revisions r ON r.schedule_id = s.id AND r.revision_no = s.current_revision_no
JOIN checked_releases c ON c.id = r.checked_release_id
JOIN accounts a ON a.id = s.creator_id
WHERE s.id = sqlc.arg(schedule_id);

-- name: GetScheduleRevision :one
-- A schedule at an explicit accepted revision, used by initial Save replay so
-- a saved key always returns the revision it accepted.
SELECT s.id, r.revision_no, s.creator_id, a.display_name AS creator_display_name, s.group_id, s.mode, s.created_at,
       r.checked_release_id, c.version AS release_version, r.origin_place_id, r.day_windows, r.budget_vnd, r.warnings,
       r.originating_run_id
FROM schedules s
JOIN schedule_revisions r ON r.schedule_id = s.id AND r.revision_no = sqlc.arg(revision_no)
JOIN checked_releases c ON c.id = r.checked_release_id
JOIN accounts a ON a.id = s.creator_id
WHERE s.id = sqlc.arg(schedule_id);

-- name: ListScheduleParticipants :many
-- The travelers of an explicit revision with their display names. The cap is
-- not selected: no read of a schedule returns it.
SELECT p.account_id, a.display_name, p.estimated_spend_vnd
FROM schedule_participants p
JOIN accounts a ON a.id = p.account_id
WHERE p.schedule_id = sqlc.arg(schedule_id) AND p.revision_no = sqlc.arg(revision_no)
ORDER BY p.account_id;

-- name: ListScheduleStops :many
SELECT st.stop_id, st.day_date, st.position, st.starts_at, st.ends_at, st.place_id
FROM schedule_stops st
WHERE st.schedule_id = sqlc.arg(schedule_id) AND st.revision_no = sqlc.arg(revision_no)
ORDER BY st.day_date, st.position;

-- name: ListScheduleStopOptions :many
SELECT o.stop_id, o.account_id, o.option_id, o.quantity
FROM schedule_stop_options o
WHERE o.schedule_id = sqlc.arg(schedule_id) AND o.revision_no = sqlc.arg(revision_no)
ORDER BY o.stop_id, o.account_id, o.option_id;

-- name: ListReadableSchedulesFirstPage :many
-- The first page of the saved schedule list: the account's own schedules that
-- have no group, when include_individual is set, and the schedules of each group
-- in group_ids, newest saved first and then by identifier. The groups are the
-- ones Travel Groups says the account belongs to, passed in, so this statement
-- never reads group membership. Each branch reads its own index in order and
-- stops at page_size rows, a group at a time, so a page never reads a whole
-- history. The caller asks for one row more than a page to know whether another
-- page follows. A schedule is read through its current revision.
SELECT c.id, c.current_revision_no, c.group_id, c.mode, c.created_at, a.display_name AS creator_display_name,
       r.start_date, r.end_date, r.budget_vnd
FROM (
    (SELECT s.id, s.group_id, s.creator_id, s.mode, s.current_revision_no, s.created_at
     FROM schedules AS s
     WHERE sqlc.arg(include_individual)::boolean AND s.group_id IS NULL AND s.creator_id = sqlc.arg(account_id)::uuid
     ORDER BY s.created_at DESC, s.id
     LIMIT sqlc.arg(page_size)::integer)
    UNION ALL
    (SELECT g.id, g.group_id, g.creator_id, g.mode, g.current_revision_no, g.created_at
     FROM unnest(sqlc.arg(group_ids)::uuid[]) AS member_group (id)
     CROSS JOIN LATERAL (
         SELECT s.id, s.group_id, s.creator_id, s.mode, s.current_revision_no, s.created_at
         FROM schedules AS s
         WHERE s.group_id = member_group.id
         ORDER BY s.created_at DESC, s.id
         LIMIT sqlc.arg(page_size)::integer) AS g)
) AS c
JOIN accounts AS a ON a.id = c.creator_id
JOIN schedule_revisions AS r ON r.schedule_id = c.id AND r.revision_no = c.current_revision_no
ORDER BY c.created_at DESC, c.id
LIMIT sqlc.arg(page_size)::integer;

-- name: ListReadableSchedulesAfter :many
-- The pages after a keyset position, in the same order: saved earlier than the
-- position, or at the same instant with a later identifier.
SELECT c.id, c.current_revision_no, c.group_id, c.mode, c.created_at, a.display_name AS creator_display_name,
       r.start_date, r.end_date, r.budget_vnd
FROM (
    (SELECT s.id, s.group_id, s.creator_id, s.mode, s.current_revision_no, s.created_at
     FROM schedules AS s
     WHERE sqlc.arg(include_individual)::boolean AND s.group_id IS NULL AND s.creator_id = sqlc.arg(account_id)::uuid
       AND (s.created_at < sqlc.arg(after_created_at)::timestamptz
            OR (s.created_at = sqlc.arg(after_created_at)::timestamptz AND s.id > sqlc.arg(after_id)::uuid))
     ORDER BY s.created_at DESC, s.id
     LIMIT sqlc.arg(page_size)::integer)
    UNION ALL
    (SELECT g.id, g.group_id, g.creator_id, g.mode, g.current_revision_no, g.created_at
     FROM unnest(sqlc.arg(group_ids)::uuid[]) AS member_group (id)
     CROSS JOIN LATERAL (
         SELECT s.id, s.group_id, s.creator_id, s.mode, s.current_revision_no, s.created_at
         FROM schedules AS s
         WHERE s.group_id = member_group.id
           AND (s.created_at < sqlc.arg(after_created_at)::timestamptz
                OR (s.created_at = sqlc.arg(after_created_at)::timestamptz AND s.id > sqlc.arg(after_id)::uuid))
         ORDER BY s.created_at DESC, s.id
         LIMIT sqlc.arg(page_size)::integer) AS g)
) AS c
JOIN accounts AS a ON a.id = c.creator_id
JOIN schedule_revisions AS r ON r.schedule_id = c.id AND r.revision_no = c.current_revision_no
ORDER BY c.created_at DESC, c.id
LIMIT sqlc.arg(page_size)::integer;

-- name: ListSchedulesParticipants :many
-- The travelers of each listed schedule at its pinned revision with their
-- accepted estimates, in account order as the single read lists them. The cap
-- is not selected: no read of a schedule returns it.
SELECT target.schedule_id::uuid AS schedule_id, p.account_id, a.display_name, p.estimated_spend_vnd
FROM ROWS FROM (unnest(sqlc.arg(schedule_ids)::uuid[]), unnest(sqlc.arg(revision_nos)::integer[])) AS target (schedule_id, revision_no)
JOIN schedule_participants AS p ON p.schedule_id = target.schedule_id::uuid AND p.revision_no = target.revision_no::integer
JOIN accounts AS a ON a.id = p.account_id
ORDER BY target.schedule_id, p.account_id;
