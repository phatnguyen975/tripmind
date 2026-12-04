-- name: LockRegistrationAccount :one
SELECT id, email, display_name, role, status, registration_started_at
FROM accounts
WHERE email = $1
FOR UPDATE;

-- name: LockPendingRegistration :one
SELECT id, email, display_name, role, status, registration_started_at, auth_version
FROM accounts
WHERE id = $1
FOR UPDATE;

-- name: LockCurrentActivationChallenge :one
SELECT id, account_id, email, code_digest, created_at, expires_at, consumed_at, revoked_at
FROM member_activation_challenges
WHERE account_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL
FOR UPDATE;

-- name: CountRecentActivationFailures :one
SELECT COALESCE(sum(failed_attempts), 0)::integer
FROM member_activation_challenges
WHERE account_id = $1 AND created_at > $2;

-- name: RecordActivationFailure :execrows
UPDATE member_activation_challenges
SET failed_attempts = failed_attempts + 1
WHERE id = $1 AND consumed_at IS NULL AND revoked_at IS NULL;

-- name: ConsumeActivationChallenge :execrows
UPDATE member_activation_challenges
SET consumed_at = $2
WHERE id = $1 AND consumed_at IS NULL AND revoked_at IS NULL;

-- name: ActivatePendingMember :one
UPDATE accounts
SET status = 'active', password_hash = COALESCE($2, password_hash), activated_at = $3,
    registration_started_at = NULL
WHERE id = $1 AND role = 'member' AND status = 'pending_activation'
RETURNING id, email, role, display_name, avatar_url, auth_version;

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
