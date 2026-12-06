-- name: RevokeOpenInvitation :exec
-- Revokes the group's open link, including one that expired without being
-- revoked, because the open-link index counts every link with no revoked_at.
-- The caller holds the group-row lock and passes the instant from its clock.
UPDATE group_invitations SET revoked_at = $2 WHERE group_id = $1 AND revoked_at IS NULL;

-- name: InsertInvitation :exec
-- Stores a link by the digest of its token; the token itself is never a
-- parameter. The caller holds the group-row lock and has revoked the open
-- link, so the open-link index cannot be violated by a concurrent issue.
INSERT INTO group_invitations (id, group_id, created_by, token_digest, created_at, expires_at)
VALUES (gen_random_uuid(), $1, $2, $3, $4, $5);
