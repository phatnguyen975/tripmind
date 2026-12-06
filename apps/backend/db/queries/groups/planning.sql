-- name: ListGroupPlanningMembers :many
-- What Itinerary Planning reads in process: the group budget and every member
-- with eligibility, organizer first and then in join order, one statement so
-- it is one snapshot. Rows exist only when the requesting account belongs to
-- the group; otherwise nothing is returned, so a missing group and a group the
-- account is not in look the same. The cap is selected only for a member whose
-- account is an active member; a member who is not eligible carries none.
-- has_personal_cap says whether personal_cap_vnd (0 when absent) is real, as
-- sqlc cannot type a conditional cap as nullable.
-- This is the only group query that selects other members' caps. It serves no
-- HTTP route: the member-facing queries read only the requester's own cap and
-- the unattributed effective cap.
SELECT g.budget_vnd,
       m.account_id,
       a.display_name,
       (m.account_id = g.organizer_account_id) AS is_organizer,
       (a.role = 'member' AND a.status = 'active')::boolean AS eligible,
       (a.role = 'member' AND a.status = 'active' AND m.personal_cap_vnd IS NOT NULL)::boolean AS has_personal_cap,
       (CASE WHEN a.role = 'member' AND a.status = 'active' THEN COALESCE(m.personal_cap_vnd, 0) ELSE 0 END)::bigint AS personal_cap_vnd
FROM travel_groups AS g
JOIN group_memberships AS m ON m.group_id = g.id
JOIN accounts AS a ON a.id = m.account_id
WHERE g.id = $1
  AND EXISTS (SELECT 1 FROM group_memberships AS r WHERE r.group_id = g.id AND r.account_id = $2)
ORDER BY is_organizer DESC, m.joined_at, m.account_id;
