-- name: LockRegistrationAccount :one
SELECT id, email, display_name, role, status, registration_started_at
FROM accounts
WHERE email = $1
FOR UPDATE;

-- name: LockPendingRegistration :one
SELECT id, email, display_name, role, status, registration_started_at
FROM accounts
WHERE id = $1
FOR UPDATE;

-- name: RevokeCurrentActivationChallenge :exec
UPDATE member_activation_challenges
SET revoked_at = $2
WHERE account_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL;

-- name: CountRecentRegistrationIssuances :one
SELECT count(*)::integer
FROM member_activation_challenges
WHERE account_id = $1 AND created_at > $2;

-- name: FindEarliestRecentRegistrationIssuance :one
SELECT created_at
FROM member_activation_challenges
WHERE account_id = $1 AND created_at > $2
ORDER BY created_at ASC
LIMIT 1;

-- name: FindLatestRecentRegistrationIssuance :one
SELECT created_at
FROM member_activation_challenges
WHERE account_id = $1 AND created_at > $2
ORDER BY created_at DESC
LIMIT 1;

-- name: CreatePendingMember :one
INSERT INTO accounts (id, email, display_name, role, status, registration_started_at)
VALUES ($1, $2, $3, 'member', 'pending_activation', $4)
RETURNING registration_started_at;

-- name: RestartPendingMember :one
UPDATE accounts
SET display_name = $2, registration_started_at = $3
WHERE id = $1 AND role = 'member' AND status = 'pending_activation'
RETURNING registration_started_at;

-- name: RevokeOpenActivationChallenges :exec
UPDATE member_activation_challenges
SET revoked_at = $2
WHERE account_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL;

-- name: InsertActivationChallenge :exec
INSERT INTO member_activation_challenges (id, account_id, email, code_digest, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);
