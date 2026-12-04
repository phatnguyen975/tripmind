-- +goose Up
CREATE TABLE member_password_recovery_challenges (
    token_digest bytea PRIMARY KEY CHECK (octet_length(token_digest) = 32),
    account_id uuid NOT NULL REFERENCES accounts (id),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    consumed_at timestamptz,
    revoked_at timestamptz,
    CHECK (consumed_at IS NULL OR revoked_at IS NULL)
);

CREATE INDEX member_password_recovery_challenges_account_idx
    ON member_password_recovery_challenges (account_id)
    WHERE consumed_at IS NULL AND revoked_at IS NULL;
CREATE INDEX member_password_recovery_challenges_expiry_idx
    ON member_password_recovery_challenges (account_id, expires_at);

-- +goose Down
LOCK TABLE member_password_recovery_challenges IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM member_password_recovery_challenges) THEN
        RAISE EXCEPTION 'password recovery data exists; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE member_password_recovery_challenges;
