-- name: GetGroupForMember :one
-- The group as one of its members sees it. It finds nothing unless the
-- account belongs to the group, and it reads only that account's own cap.
SELECT g.id, g.name, g.organizer_account_id, g.budget_vnd, m.personal_cap_vnd
FROM travel_groups AS g
JOIN group_memberships AS m ON m.group_id = g.id AND m.account_id = $2
WHERE g.id = $1;

-- name: ListGroupMembers :many
-- Members with the organizer first, then in join order. A member is available
-- for trips while the account is an active member; no cap is selected.
SELECT m.account_id,
       a.display_name,
       (m.account_id = g.organizer_account_id) AS is_organizer,
       (a.role = 'member' AND a.status = 'active')::boolean AS available_for_trips
FROM group_memberships AS m
JOIN travel_groups AS g ON g.id = m.group_id
JOIN accounts AS a ON a.id = m.account_id
WHERE m.group_id = $1
ORDER BY is_organizer DESC, m.joined_at, m.account_id;
