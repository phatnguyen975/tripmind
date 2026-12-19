-- name: ReadMemberConsent :one
SELECT
    id,
    role,
    status,
    matching_opted_in_at,
    cardinality(interest_tags) > 0 AS has_interests
FROM accounts
WHERE id = $1;

-- name: ReadMemberConsentForUpdate :one
SELECT
    id,
    role,
    status,
    matching_opted_in_at,
    cardinality(interest_tags) > 0 AS has_interests
FROM accounts
WHERE id = $1
FOR UPDATE;

-- name: SetMemberMatchingOptedIn :one
UPDATE accounts
SET matching_opted_in_at = COALESCE(matching_opted_in_at, now())
WHERE id = $1
  AND role = 'member'
  AND status = 'active'
  AND (matching_opted_in_at IS NOT NULL OR cardinality(interest_tags) > 0)
RETURNING
    matching_opted_in_at,
    cardinality(interest_tags) > 0 AS has_interests;

-- name: ClearMemberMatchingOptedIn :one
UPDATE accounts
SET matching_opted_in_at = NULL
WHERE id = $1
  AND role = 'member'
  AND status = 'active'
RETURNING
    matching_opted_in_at,
    cardinality(interest_tags) > 0 AS has_interests;
