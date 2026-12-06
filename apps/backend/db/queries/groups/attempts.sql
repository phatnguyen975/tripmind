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
