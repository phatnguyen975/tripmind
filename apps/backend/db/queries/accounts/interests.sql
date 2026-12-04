-- name: FindMemberInterests :one
SELECT interest_tags
FROM accounts
WHERE id = $1 AND role = 'member' AND status = 'active';

-- name: ReplaceMemberInterests :one
UPDATE accounts
SET interest_tags = $2
WHERE id = $1 AND role = 'member' AND status = 'active'
RETURNING interest_tags;
