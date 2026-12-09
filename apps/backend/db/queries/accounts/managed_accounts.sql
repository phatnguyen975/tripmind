-- name: ListManagedAccountsBrowse :many
SELECT
    id,
    display_name,
    email,
    avatar_url,
    role,
    status,
    created_at,
    activated_at
FROM accounts
WHERE role IN ('member', 'business')
  AND (sqlc.narg('role')::text IS NULL OR role = sqlc.narg('role')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (
    sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (created_at, id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit_rows')::int;

-- name: ListManagedAccountsSearch :many
WITH ranked AS (
    SELECT
        id,
        display_name,
        email,
        avatar_url,
        role,
        status,
        created_at,
        activated_at,
        (email = lower(sqlc.arg('q')::text)) AS is_exact_email,
        ts_rank(search_document, plainto_tsquery('pg_catalog.simple', sqlc.arg('q')::text))::float8 AS rank
    FROM accounts
    WHERE role IN ('member', 'business')
      AND (sqlc.narg('role')::text IS NULL OR role = sqlc.narg('role')::text)
      AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
      AND (
        email = lower(sqlc.arg('q')::text)
        OR search_document @@ plainto_tsquery('pg_catalog.simple', sqlc.arg('q')::text)
      )
)
SELECT
    id,
    display_name,
    email,
    avatar_url,
    role,
    status,
    created_at,
    activated_at,
    is_exact_email,
    rank
FROM ranked
WHERE
    sqlc.narg('cursor_id')::uuid IS NULL
    OR (is_exact_email, rank, id) < (
        sqlc.narg('cursor_exact')::boolean,
        sqlc.narg('cursor_rank')::float8,
        sqlc.narg('cursor_id')::uuid
    )
ORDER BY is_exact_email DESC, rank DESC, id DESC
LIMIT sqlc.arg('limit_rows')::int;

-- name: GetManagedAccountByID :one
SELECT
    id,
    display_name,
    email,
    avatar_url,
    role,
    status,
    created_at,
    activated_at,
    (password_hash IS NOT NULL) AS has_local_password
FROM accounts
WHERE id = $1
  AND role IN ('member', 'business');

-- name: ListManagedAccountProviders :many
SELECT DISTINCT provider_key
FROM account_identities
WHERE account_id = $1
ORDER BY provider_key ASC;

-- name: CountActiveRefreshGrantsByAccount :one
SELECT count(*)::bigint AS active_count
FROM refresh_grants
WHERE account_id = $1
  AND revoked_at IS NULL
  AND expires_at > now();

-- name: ListAccountStatusActions :many
SELECT
    a.id,
    a.action,
    a.reason,
    a.acted_at,
    a.delivery_state,
    a.delivery_error_code,
    adm.id AS admin_id,
    adm.display_name AS admin_display_name,
    adm.email AS admin_email
FROM account_status_actions a
JOIN accounts adm ON adm.id = a.admin_id
WHERE a.account_id = $1
ORDER BY a.acted_at DESC, a.id DESC
LIMIT 50;

-- name: LockManagedAccountForUpdate :one
SELECT
    id,
    display_name,
    email,
    avatar_url,
    role,
    status,
    created_at,
    activated_at,
    auth_version,
    (password_hash IS NOT NULL) AS has_local_password
FROM accounts
WHERE id = $1
  AND role IN ('member', 'business')
FOR UPDATE;

-- name: SuspendManagedAccount :exec
UPDATE accounts
SET status = 'suspended',
    auth_version = auth_version + 1
WHERE id = $1;

-- name: ReactivateManagedAccount :one
UPDATE accounts
SET status = CASE
    WHEN activated_at IS NOT NULL THEN 'active'
    ELSE 'pending_activation'
END
WHERE id = $1
RETURNING status;

-- name: RevokeAccountRefreshGrants :exec
UPDATE refresh_grants
SET revoked_at = now()
WHERE account_id = $1
  AND revoked_at IS NULL;

-- name: RevokeOpenBusinessInvitations :exec
UPDATE business_invitations
SET revoked_at = now()
WHERE account_id = $1
  AND revoked_at IS NULL
  AND consumed_at IS NULL;

-- name: RevokeOpenMemberActivationChallenges :exec
UPDATE member_activation_challenges
SET revoked_at = now()
WHERE account_id = $1
  AND revoked_at IS NULL
  AND consumed_at IS NULL;

-- name: InsertAccountStatusAction :exec
INSERT INTO account_status_actions (
    id,
    account_id,
    admin_id,
    action,
    reason,
    acted_at,
    delivery_state
) VALUES ($1, $2, $3, $4, $5, $6, 'pending');

-- name: UpdateAccountStatusActionDelivery :exec
UPDATE account_status_actions
SET delivery_state = $2,
    delivery_error_code = $3
WHERE id = $1;
