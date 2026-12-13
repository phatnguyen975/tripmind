-- name: FindMemberInterests :one
SELECT interest_tags
FROM accounts
WHERE id = $1 AND role = 'member' AND status = 'active';

-- name: ReplaceMemberInterests :one
UPDATE accounts
SET interest_tags = $2
WHERE id = $1 AND role = 'member' AND status = 'active'
RETURNING interest_tags;

-- name: ListMemberInterestsByAccounts :many
-- Only active members are returned, so a requested account without a row is
-- not one now.
SELECT id, interest_tags
FROM accounts
WHERE id = ANY(sqlc.arg(account_ids)::uuid[]) AND role = 'member' AND status = 'active';
