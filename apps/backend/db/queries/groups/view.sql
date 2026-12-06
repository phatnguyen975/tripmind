-- name: GetGroupForMember :one
-- The group as one of its members sees it. It finds nothing unless the
-- account belongs to the group. It reads only that account's own cap; the
-- effective cap is one aggregate over the members whose accounts are active
-- members, the same predicate ListGroupMembers uses for available_for_trips,
-- so no other member's cap is selected and nothing names who set it. The
-- aggregate is NULL when nobody set a cap, which sqlc cannot type as nullable,
-- so has_effective_cap says whether effective_cap_vnd (0 when absent) is real.
SELECT g.id, g.name, g.organizer_account_id, g.budget_vnd, m.personal_cap_vnd,
       (e.cap_count > 0)::boolean AS has_effective_cap,
       COALESCE(e.lowest_cap, 0)::bigint AS effective_cap_vnd
FROM travel_groups AS g
JOIN group_memberships AS m ON m.group_id = g.id AND m.account_id = $2
CROSS JOIN LATERAL (
    SELECT count(cm.personal_cap_vnd) AS cap_count, min(cm.personal_cap_vnd) AS lowest_cap
    FROM group_memberships AS cm
    JOIN accounts AS ca ON ca.id = cm.account_id
    WHERE cm.group_id = g.id AND ca.role = 'member' AND ca.status = 'active'
) AS e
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

-- name: GetGroupPreview :one
-- What a link holder may see before joining: the group name and how many
-- memberships it has, every membership counted as ListGroupMembers lists it.
-- It selects no member and no cap.
SELECT g.name, (SELECT count(*) FROM group_memberships AS m WHERE m.group_id = g.id)::int AS member_count
FROM travel_groups AS g
WHERE g.id = $1;
