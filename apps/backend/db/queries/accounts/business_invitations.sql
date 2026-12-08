-- name: InsertBusinessAccount :one
INSERT INTO accounts (id, email, display_name, role, status, auth_version, created_at)
VALUES ($1, $2, $3, 'business', 'pending_activation', 1, $4)
RETURNING id, email, display_name, status, created_at, activated_at;

-- name: InsertBusinessInvitation :one
INSERT INTO business_invitations (
    id,
    account_id,
    admin_id,
    token_digest,
    created_at,
    expires_at,
    delivery_state
)
VALUES ($1, $2, $3, $4, $5, $6, 'pending')
RETURNING id, account_id, admin_id, created_at, expires_at, consumed_at, revoked_at, delivery_state, delivery_error_code;

-- name: UpdateBusinessInvitationDelivery :one
UPDATE business_invitations
SET delivery_state = $2,
    delivery_error_code = $3
WHERE id = $1
RETURNING id, account_id, admin_id, created_at, expires_at, consumed_at, revoked_at, delivery_state, delivery_error_code;

-- name: ListBusinessInvitations :many
WITH latest_invitations AS (
    SELECT DISTINCT ON (bi.account_id)
        bi.id,
        bi.account_id,
        bi.admin_id,
        bi.created_at,
        bi.expires_at,
        bi.consumed_at,
        bi.revoked_at,
        bi.delivery_state,
        bi.delivery_error_code
    FROM business_invitations bi
    ORDER BY bi.account_id, bi.created_at DESC, bi.id DESC
)
SELECT
    a.id AS account_id,
    a.display_name,
    a.email,
    a.status AS account_status,
    a.created_at AS account_created_at,
    a.activated_at,
    li.id AS invitation_id,
    li.created_at AS invitation_issued_at,
    li.expires_at AS invitation_expires_at,
    li.consumed_at AS invitation_consumed_at,
    li.revoked_at AS invitation_revoked_at,
    li.delivery_state,
    li.delivery_error_code,
    li.admin_id AS issued_by_admin_id,
    (
        SELECT count(*)::integer
        FROM business_invitations bi24
        WHERE bi24.account_id = a.id
          AND bi24.created_at > sqlc.arg(window_start)::timestamptz
    ) AS trailing_24h_count,
    (
        SELECT min(bi24.created_at)
        FROM business_invitations bi24
        WHERE bi24.account_id = a.id
          AND bi24.created_at > sqlc.arg(window_start)::timestamptz
    ) AS oldest_24h_issued_at
FROM accounts a
JOIN latest_invitations li ON li.account_id = a.id
WHERE a.role = 'business'
  AND (sqlc.narg(account_status)::text IS NULL OR a.status = sqlc.narg(account_status))
  AND (sqlc.narg(delivery_state)::text IS NULL OR li.delivery_state = sqlc.narg(delivery_state))
  AND (
      sqlc.narg(invitation_status)::text IS NULL
      OR (sqlc.narg(invitation_status) = 'consumed' AND li.consumed_at IS NOT NULL)
      OR (sqlc.narg(invitation_status) = 'revoked' AND li.revoked_at IS NOT NULL)
      OR (sqlc.narg(invitation_status) = 'open' AND li.consumed_at IS NULL AND li.revoked_at IS NULL AND li.expires_at > sqlc.arg(now)::timestamptz)
      OR (sqlc.narg(invitation_status) = 'expired' AND li.consumed_at IS NULL AND li.revoked_at IS NULL AND li.expires_at <= sqlc.arg(now)::timestamptz)
  )
  AND (
      sqlc.narg(cursor_created_at)::timestamptz IS NULL
      OR (a.created_at, a.id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_account_id)::uuid)
  )
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg(page_limit);

-- name: LockBusinessAccountForInvitation :one
SELECT id, email, display_name, role, status, created_at, activated_at
FROM accounts
WHERE id = $1
FOR UPDATE;

-- name: GetBusinessInvitationIssuanceStats :one
SELECT
    count(*)::integer AS trailing_24h_count,
    min(created_at) AS oldest_24h_issued_at,
    max(created_at) AS latest_issued_at
FROM business_invitations
WHERE account_id = $1
  AND created_at > $2;

-- name: RevokeOpenBusinessInvitationsForAccount :exec
UPDATE business_invitations
SET revoked_at = $2
WHERE account_id = $1
  AND consumed_at IS NULL
  AND revoked_at IS NULL;

-- name: RevokeOpenBusinessInvitation :one
UPDATE business_invitations
SET revoked_at = $2
WHERE account_id = $1
  AND consumed_at IS NULL
  AND revoked_at IS NULL
  AND expires_at > $2
RETURNING id, account_id, admin_id, created_at, expires_at, consumed_at, revoked_at, delivery_state, delivery_error_code;

-- name: GetBusinessInvitationByTokenDigest :one
SELECT
    bi.id,
    bi.account_id,
    bi.expires_at,
    bi.consumed_at,
    bi.revoked_at,
    a.display_name,
    a.email,
    a.role AS account_role,
    a.status AS account_status
FROM business_invitations bi
JOIN accounts a ON a.id = bi.account_id
WHERE bi.token_digest = $1;

-- name: GetBusinessInvitationAccountIDByTokenDigest :one
SELECT account_id
FROM business_invitations
WHERE token_digest = $1;

-- name: LockBusinessInvitationByTokenDigest :one
SELECT id, account_id, expires_at, consumed_at, revoked_at
FROM business_invitations
WHERE token_digest = $1
FOR UPDATE;

-- name: ActivateBusinessAccount :one
UPDATE accounts
SET password_hash = $2,
    avatar_url = $3,
    status = 'active',
    activated_at = $4
WHERE id = $1
RETURNING id, role, display_name, email, avatar_url;

-- name: ConsumeBusinessInvitation :exec
UPDATE business_invitations
SET consumed_at = $2
WHERE id = $1;
