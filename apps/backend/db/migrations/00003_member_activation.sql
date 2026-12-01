-- +goose Up
ALTER TABLE accounts ADD COLUMN registration_started_at timestamptz;

CREATE TABLE member_activation_challenges (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL REFERENCES accounts (id),
    email text NOT NULL CHECK (email <> '' AND email = lower(btrim(email))),
    code_digest bytea NOT NULL CHECK (octet_length(code_digest) = 32),
    failed_attempts integer NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    consumed_at timestamptz,
    revoked_at timestamptz,
    CHECK (consumed_at IS NULL OR revoked_at IS NULL)
);

CREATE UNIQUE INDEX member_activation_challenges_current_idx
    ON member_activation_challenges (account_id)
    WHERE consumed_at IS NULL AND revoked_at IS NULL;
CREATE INDEX member_activation_challenges_history_idx
    ON member_activation_challenges (account_id, created_at);

-- +goose Down
LOCK TABLE accounts, member_activation_challenges IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM member_activation_challenges)
        OR EXISTS (SELECT 1 FROM accounts WHERE registration_started_at IS NOT NULL) THEN
        RAISE EXCEPTION 'registration data exists; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE member_activation_challenges;
ALTER TABLE accounts DROP COLUMN registration_started_at;
