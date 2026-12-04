-- name: FindPasswordAccount :one
SELECT id, password_hash, status, auth_version
FROM accounts
WHERE email = $1;

-- name: LockSessionAccount :one
SELECT id, email, display_name, avatar_url, role, status, password_hash, auth_version
FROM accounts
WHERE id = $1
FOR UPDATE;

-- name: InsertRefreshGrant :one
INSERT INTO refresh_grants (id, account_id, expires_at)
VALUES (gen_random_uuid(), $1, $2)
RETURNING id;

-- name: InsertRefreshToken :exec
INSERT INTO refresh_tokens (token_digest, grant_id, expires_at)
VALUES ($1, $2, $3);

-- name: FindRefreshOwner :one
SELECT g.account_id
FROM refresh_tokens t
JOIN refresh_grants g ON g.id = t.grant_id
WHERE t.token_digest = $1;

-- name: FindRefreshState :one
SELECT t.grant_id, t.expires_at AS token_expires_at, t.consumed_at,
       g.expires_at AS family_expires_at, g.revoked_at
FROM refresh_tokens t
JOIN refresh_grants g ON g.id = t.grant_id
WHERE t.token_digest = $1;

-- name: ConsumeRefreshToken :exec
UPDATE refresh_tokens SET consumed_at = $2 WHERE token_digest = $1;

-- name: RevokeRefreshGrant :exec
UPDATE refresh_grants SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL;

-- name: FindCurrentAuthority :one
SELECT role, status, auth_version FROM accounts WHERE id = $1;
