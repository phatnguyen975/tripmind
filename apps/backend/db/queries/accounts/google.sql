-- name: InsertGoogleAttempt :exec
INSERT INTO google_sign_in_attempts (attempt_digest, nonce_digest, created_at, expires_at)
VALUES ($1, $2, $3, $4);

-- name: ConsumeGoogleAttempt :execrows
UPDATE google_sign_in_attempts
SET consumed_at = $3
WHERE attempt_digest = $1 AND nonce_digest = $2
  AND consumed_at IS NULL AND expires_at > $3;

-- name: DeleteExpiredGoogleAttempts :execrows
DELETE FROM google_sign_in_attempts AS target
WHERE target.attempt_digest IN (
    SELECT attempts.attempt_digest
    FROM google_sign_in_attempts AS attempts
    WHERE attempts.expires_at <= $1
    ORDER BY attempts.expires_at
    LIMIT $2
);

-- name: FindGoogleIdentity :one
SELECT provider_key, provider_subject, account_id, linked_at
FROM account_identities
WHERE provider_key = 'google' AND provider_subject = $1;

-- name: InsertGoogleIdentity :execrows
INSERT INTO account_identities (provider_key, provider_subject, account_id, linked_at)
VALUES ('google', $1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: FindGoogleAttempt :one
SELECT attempt_digest, nonce_digest, created_at, expires_at, consumed_at
FROM google_sign_in_attempts
WHERE attempt_digest = $1;
