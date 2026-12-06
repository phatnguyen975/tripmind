-- name: LockGroupForMember :one
-- The shared group-row lock. It waits for any other transaction that holds the
-- row, so changes to one group apply one at a time, and it finds nothing unless
-- the account belongs to the group.
SELECT (g.organizer_account_id = m.account_id) AS is_organizer
FROM travel_groups AS g
JOIN group_memberships AS m ON m.group_id = g.id AND m.account_id = $2
WHERE g.id = $1
FOR UPDATE OF g;

-- name: UpdateGroupName :exec
UPDATE travel_groups SET name = $2 WHERE id = $1;
