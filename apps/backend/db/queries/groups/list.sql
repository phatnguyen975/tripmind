-- name: ListMemberGroupsFirstPage :many
-- One account's groups in list order: most recently joined first, then by group
-- identifier, the order of group_memberships_account_joined_idx. The member
-- count includes members whose accounts are not currently active.
SELECT g.id,
       g.name,
       (g.organizer_account_id = m.account_id) AS is_organizer,
       (SELECT count(*) FROM group_memberships AS c WHERE c.group_id = g.id)::integer AS member_count,
       m.joined_at
FROM group_memberships AS m
JOIN travel_groups AS g ON g.id = m.group_id
WHERE m.account_id = $1
ORDER BY m.joined_at DESC, m.group_id
LIMIT $2;

-- name: ListMemberGroupsAfter :many
-- The groups after a keyset position in the same order: joined earlier than the
-- position, or at the same instant with a later group identifier.
SELECT g.id,
       g.name,
       (g.organizer_account_id = m.account_id) AS is_organizer,
       (SELECT count(*) FROM group_memberships AS c WHERE c.group_id = g.id)::integer AS member_count,
       m.joined_at
FROM group_memberships AS m
JOIN travel_groups AS g ON g.id = m.group_id
WHERE m.account_id = $1
  AND (m.joined_at < $2 OR (m.joined_at = $2 AND m.group_id > $3))
ORDER BY m.joined_at DESC, m.group_id
LIMIT $4;
