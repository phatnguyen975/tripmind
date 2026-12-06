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

-- name: UpdateGroupBudget :exec
-- The caller holds the group-row lock and has validated the amount; the
-- table's range check is the last line of defence.
UPDATE travel_groups SET budget_vnd = $2 WHERE id = $1;

-- name: UpdateMemberCap :exec
-- Sets or clears one member's personal cap. The caller holds the group-row
-- lock and passes the signed-in account, so the owner is never a request
-- value; the column's range check is the last line of defence.
UPDATE group_memberships SET personal_cap_vnd = $3 WHERE group_id = $1 AND account_id = $2;
