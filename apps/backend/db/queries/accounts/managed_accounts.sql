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
