-- name: LockEligibleMember :one
-- Locks the account row against a concurrent suspension until the transaction
-- ends, and finds nothing unless the account is an active member. Group writes
-- take this lock before any group row lock.
SELECT display_name
FROM accounts
WHERE id = $1 AND role = 'member' AND status = 'active'
FOR SHARE;

-- name: InsertTravelGroup :one
INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
VALUES (gen_random_uuid(), $1, $2, $3)
RETURNING id;

-- name: InsertGroupMembership :exec
INSERT INTO group_memberships (group_id, account_id, joined_at)
VALUES ($1, $2, $3);
