-- name: CountInvitationAttempt :one
-- Adds one invitation attempt to the account's fixed window and returns the new
-- count. The upsert is one atomic statement on the window's primary key, so
-- concurrent attempts are each counted exactly once and none reads a stale
-- count. It runs outside any group transaction, so a later 404, 409 or rollback
-- never removes a counted attempt. The window start is a parameter chosen by
-- the caller's clock, not the database clock.
INSERT INTO group_invitation_attempt_windows (account_id, action, window_started_at, attempt_count)
VALUES ($1, $2, $3, 1)
ON CONFLICT (account_id, action, window_started_at)
DO UPDATE SET attempt_count = group_invitation_attempt_windows.attempt_count + 1
RETURNING attempt_count;

-- name: DeleteEndedInvitationAttemptWindows :execrows
-- Deletes at most $2 attempt windows that have ended: window_started_at plus the
-- window length is at or before the cleanup instant, so the caller passes the
-- instant minus the window length as $1 and the window_started_at index serves
-- the scan. Rows another transaction holds, such as a counter being updated,
-- are skipped rather than waited for; losing a counter only resets an
-- account's attempts, and the next cycle finds anything skipped.
DELETE FROM group_invitation_attempt_windows AS w
USING (
    SELECT a.account_id, a.action, a.window_started_at
    FROM group_invitation_attempt_windows AS a
    WHERE a.window_started_at <= $1
    ORDER BY a.window_started_at
    LIMIT $2
    FOR UPDATE SKIP LOCKED
) AS ended
WHERE w.account_id = ended.account_id
  AND w.action = ended.action
  AND w.window_started_at = ended.window_started_at;
