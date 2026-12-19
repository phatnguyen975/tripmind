-- +goose Up
CREATE INDEX accounts_matching_eligible_idx
    ON accounts (matching_opted_in_at DESC, id DESC)
    WHERE role = 'member'
      AND status = 'active'
      AND matching_opted_in_at IS NOT NULL
      AND cardinality(interest_tags) > 0;

CREATE TABLE member_blocks (
    blocker_id uuid NOT NULL REFERENCES accounts (id),
    blocked_id uuid NOT NULL REFERENCES accounts (id),
    blocked_at timestamptz NOT NULL,
    PRIMARY KEY (blocker_id, blocked_id),
    CONSTRAINT member_blocks_distinct_accounts CHECK (blocker_id <> blocked_id)
);

CREATE INDEX member_blocks_blocked_blocker_idx
    ON member_blocks (blocked_id, blocker_id);

CREATE INDEX member_blocks_blocker_blocked_at_idx
    ON member_blocks (blocker_id, blocked_at DESC, blocked_id DESC);

CREATE TABLE member_reports (
    id uuid PRIMARY KEY,
    reporter_id uuid NOT NULL REFERENCES accounts (id),
    reported_account_id uuid NOT NULL REFERENCES accounts (id),
    reason text NOT NULL,
    reported_at timestamptz NOT NULL,
    create_key text NOT NULL,
    create_digest bytea NOT NULL,
    CONSTRAINT member_reports_distinct_accounts CHECK (reporter_id <> reported_account_id),
    CONSTRAINT member_reports_reason_length CHECK (reason = btrim(reason) AND char_length(reason) BETWEEN 1 AND 500),
    CONSTRAINT member_reports_creation_key_length CHECK (char_length(create_key) BETWEEN 16 AND 128),
    CONSTRAINT member_reports_creation_digest_length CHECK (octet_length(create_digest) = 32),
    CONSTRAINT member_reports_creation_key_key UNIQUE (reporter_id, create_key)
);

CREATE INDEX member_reports_admin_reported_idx
    ON member_reports (reported_at DESC, id DESC);

CREATE INDEX member_reports_reporter_reported_idx
    ON member_reports (reporter_id, reported_at DESC, id DESC);

CREATE INDEX member_reports_reported_account_reported_idx
    ON member_reports (reported_account_id, reported_at DESC, id DESC);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM member_reports) THEN
        RAISE EXCEPTION 'refusing to drop non-empty member_reports';
    END IF;
    IF EXISTS (SELECT 1 FROM member_blocks) THEN
        RAISE EXCEPTION 'refusing to drop non-empty member_blocks';
    END IF;
    DROP TABLE member_reports;
    DROP TABLE member_blocks;
    DROP INDEX IF EXISTS accounts_matching_eligible_idx;
END $$;
-- +goose StatementEnd
