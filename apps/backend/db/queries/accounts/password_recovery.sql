-- name: LockPasswordRecoveryAccount :one
SELECT id, email, role, status, password_hash
FROM accounts
WHERE email = $1
FOR UPDATE;

-- name: LockPasswordRecoveryAccountByID :one
SELECT id, role, status, password_hash
FROM accounts
WHERE id = $1
FOR UPDATE;

-- name: FindPasswordRecoveryCompletion :one
SELECT a.id, a.email, a.role, a.status, a.password_hash,
       c.created_at, c.expires_at, c.consumed_at, c.revoked_at
FROM member_password_recovery_challenges c
JOIN accounts a ON a.id = c.account_id
WHERE c.token_digest = $1;

-- name: LockPasswordRecoveryChallenge :one
SELECT token_digest, account_id, created_at, expires_at, consumed_at, revoked_at
FROM member_password_recovery_challenges
WHERE token_digest = $1
FOR UPDATE;

-- name: ConsumePasswordRecoveryChallenge :execrows
UPDATE member_password_recovery_challenges
SET consumed_at = $2
WHERE token_digest = $1 AND consumed_at IS NULL AND revoked_at IS NULL AND created_at <= $2 AND expires_at > $2;

-- name: SetPasswordAndAdvanceAuthVersion :execrows
UPDATE accounts
SET password_hash = $2, auth_version = auth_version + 1
WHERE id = $1 AND role IN ('member', 'business') AND status = 'active' AND password_hash IS NOT NULL;

-- name: RevokeOtherPasswordRecoveryChallenges :execrows
UPDATE member_password_recovery_challenges
SET revoked_at = $3
WHERE account_id = $1 AND token_digest <> $2 AND consumed_at IS NULL AND revoked_at IS NULL;

-- name: RevokeAllAccountRefreshGrants :execrows
UPDATE refresh_grants
SET revoked_at = $2
WHERE account_id = $1 AND revoked_at IS NULL;

-- name: RevokeOpenPasswordRecoveryChallenges :execrows
UPDATE member_password_recovery_challenges
SET revoked_at = $2
WHERE account_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL;

-- name: LockExpiredPasswordRecoveryAccount :one
SELECT id
FROM accounts AS a
WHERE EXISTS (
    SELECT 1
    FROM member_password_recovery_challenges AS c
    WHERE c.account_id = a.id AND c.expires_at <= $1
)
ORDER BY a.id
LIMIT 1
FOR UPDATE SKIP LOCKED;

-- name: DeleteExpiredPasswordRecoveryChallengesForAccount :execrows
WITH expired AS (
    SELECT c.token_digest
    FROM member_password_recovery_challenges AS c
    WHERE c.account_id = $1 AND c.expires_at <= $2
    ORDER BY c.expires_at, c.token_digest
    LIMIT $3
    FOR UPDATE OF c SKIP LOCKED
)
DELETE FROM member_password_recovery_challenges AS challenge
USING expired
WHERE challenge.token_digest = expired.token_digest;

-- name: InsertPasswordRecoveryChallenge :exec
INSERT INTO member_password_recovery_challenges (token_digest, account_id, created_at, expires_at)
VALUES ($1, $2, $3, $4);
