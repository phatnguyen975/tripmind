-- +goose Up
CREATE TABLE travel_groups (
    id uuid PRIMARY KEY,
    name text NOT NULL CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 60),
    organizer_account_id uuid NOT NULL,
    budget_vnd bigint CHECK (budget_vnd BETWEEN 1000 AND 1000000000),
    created_at timestamptz NOT NULL
);

CREATE TABLE group_memberships (
    group_id uuid NOT NULL REFERENCES travel_groups (id),
    account_id uuid NOT NULL REFERENCES accounts (id),
    joined_at timestamptz NOT NULL,
    personal_cap_vnd bigint CHECK (personal_cap_vnd BETWEEN 1000 AND 1000000000),
    PRIMARY KEY (group_id, account_id)
);

-- A group and its organizer membership commit together: the organizer check
-- is deferred until commit so the two rows can be inserted in either order.
ALTER TABLE travel_groups
    ADD CONSTRAINT travel_groups_organizer_membership_fkey
    FOREIGN KEY (id, organizer_account_id) REFERENCES group_memberships (group_id, account_id)
    DEFERRABLE INITIALLY DEFERRED;

-- Serves one account's groups in join order with a keyset cursor.
CREATE INDEX group_memberships_account_joined_idx
    ON group_memberships (account_id, joined_at DESC, group_id);

CREATE TABLE group_invitations (
    id uuid PRIMARY KEY,
    group_id uuid NOT NULL REFERENCES travel_groups (id),
    created_by uuid NOT NULL REFERENCES accounts (id),
    token_digest bytea NOT NULL UNIQUE CHECK (octet_length(token_digest) = 32),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    revoked_at timestamptz
);

-- One open link per group, including an expired link that was never revoked.
CREATE UNIQUE INDEX group_invitations_open_group_idx
    ON group_invitations (group_id) WHERE revoked_at IS NULL;

CREATE TABLE group_invitation_attempt_windows (
    account_id uuid NOT NULL REFERENCES accounts (id),
    action text NOT NULL CHECK (action IN ('preview', 'join')),
    window_started_at timestamptz NOT NULL,
    attempt_count integer NOT NULL CHECK (attempt_count > 0),
    PRIMARY KEY (account_id, action, window_started_at)
);

-- Supports bounded cleanup of windows that have ended.
CREATE INDEX group_invitation_attempt_windows_started_idx
    ON group_invitation_attempt_windows (window_started_at);

-- +goose Down
LOCK TABLE travel_groups, group_memberships, group_invitations, group_invitation_attempt_windows IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM travel_groups)
        OR EXISTS (SELECT 1 FROM group_memberships)
        OR EXISTS (SELECT 1 FROM group_invitations)
        OR EXISTS (SELECT 1 FROM group_invitation_attempt_windows) THEN
        RAISE EXCEPTION 'travel group data exists; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE group_invitation_attempt_windows;
DROP TABLE group_invitations;
ALTER TABLE travel_groups DROP CONSTRAINT travel_groups_organizer_membership_fkey;
DROP TABLE group_memberships;
DROP TABLE travel_groups;
