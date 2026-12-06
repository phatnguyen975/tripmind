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

-- name: GetLiveInvitationExpiry :one
-- The expiry of the group's open link while it is still usable at the given
-- instant, and nothing otherwise. The instant is a parameter, not the database
-- clock, so callers and tests control it. The caller holds the group-row lock.
SELECT expires_at
FROM group_invitations
WHERE group_id = $1 AND revoked_at IS NULL AND expires_at > $2;

-- name: GetUsableInvitationGroup :one
-- Resolves a token digest to its group while the link is usable at the given
-- instant: not revoked, before its expiry, and its group's organizer an active
-- member account. The account predicate is the one LockEligibleMember and
-- ListGroupMembers' available_for_trips use, so a suspended organizer
-- suspends the link and reactivation restores it. The instant is a parameter,
-- not the database clock. Every miss is the same empty result.
SELECT i.group_id
FROM group_invitations AS i
JOIN travel_groups AS g ON g.id = i.group_id
JOIN accounts AS a ON a.id = g.organizer_account_id
WHERE i.token_digest = $1
  AND i.revoked_at IS NULL
  AND i.expires_at > $2
  AND a.role = 'member' AND a.status = 'active';

-- name: LockGroup :one
-- Locks the group row for a join by an account that is not yet a member, so
-- LockGroupForMember, which admits only members, cannot be used. It waits for
-- any other holder, so joins and changes to one group apply one at a time. The
-- caller holds the joiner's account lock first, the order every group write uses.
SELECT g.id
FROM travel_groups AS g
WHERE g.id = $1
FOR UPDATE;

-- name: IsGroupMember :one
-- Whether the account already belongs to the group. The caller holds the
-- group-row lock, so no concurrent join can add the membership afterwards.
SELECT EXISTS (SELECT 1 FROM group_memberships WHERE group_id = $1 AND account_id = $2) AS is_member;

-- name: CountGroupMembers :one
-- Every membership of the group, the organizer and members who are not
-- currently eligible included, so the 20-member limit counts them all. The
-- caller holds the group-row lock, so no concurrent join changes the count.
SELECT count(*)::int AS member_count FROM group_memberships WHERE group_id = $1;
