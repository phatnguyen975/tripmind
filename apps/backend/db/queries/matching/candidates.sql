-- name: ReadMatchingRequester :one
SELECT
    role,
    status,
    matching_opted_in_at,
    interest_tags
FROM accounts
WHERE id = $1;

-- name: ListEligibleCandidates :many
SELECT
    a.id,
    a.display_name,
    a.avatar_url,
    a.email,
    a.interest_tags,
    a.matching_opted_in_at
FROM accounts a
-- The first four conditions repeat the accounts_matching_eligible_idx predicate.
WHERE a.role = 'member'
  AND a.status = 'active'
  AND a.matching_opted_in_at IS NOT NULL
  AND cardinality(a.interest_tags) > 0
  AND a.id <> sqlc.arg(requester_id)::uuid
  AND NOT EXISTS (
      SELECT 1 FROM member_blocks mb
      WHERE mb.blocker_id = sqlc.arg(requester_id)::uuid AND mb.blocked_id = a.id
  )
  AND NOT EXISTS (
      SELECT 1 FROM member_blocks mb
      WHERE mb.blocker_id = a.id AND mb.blocked_id = sqlc.arg(requester_id)::uuid
  )
  AND (
      sqlc.narg(cursor_opted_in_at)::timestamptz IS NULL
      OR (a.matching_opted_in_at, a.id) < (sqlc.narg(cursor_opted_in_at)::timestamptz, sqlc.narg(cursor_id)::uuid)
  )
ORDER BY a.matching_opted_in_at DESC, a.id DESC
LIMIT sqlc.arg(page_limit)::integer;

-- name: RecheckEligibleCandidates :many
-- Keep these conditions in step with ListEligibleCandidates.
SELECT a.id
FROM accounts a
WHERE a.id = ANY(sqlc.arg(candidate_ids)::uuid[])
  AND a.role = 'member'
  AND a.status = 'active'
  AND a.matching_opted_in_at IS NOT NULL
  AND cardinality(a.interest_tags) > 0
  AND a.id <> sqlc.arg(requester_id)::uuid
  AND NOT EXISTS (
      SELECT 1 FROM member_blocks mb
      WHERE mb.blocker_id = sqlc.arg(requester_id)::uuid AND mb.blocked_id = a.id
  )
  AND NOT EXISTS (
      SELECT 1 FROM member_blocks mb
      WHERE mb.blocker_id = a.id AND mb.blocked_id = sqlc.arg(requester_id)::uuid
  );
