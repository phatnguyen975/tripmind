-- +goose Up
CREATE TABLE business_invitations (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL REFERENCES accounts (id),
    admin_id uuid NOT NULL REFERENCES accounts (id),
    token_digest bytea NOT NULL UNIQUE CHECK (octet_length(token_digest) = 32),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    consumed_at timestamptz,
    revoked_at timestamptz,
    delivery_state text NOT NULL CHECK (delivery_state IN ('pending', 'sent', 'failed')),
    delivery_error_code text,
    CHECK (consumed_at IS NULL OR revoked_at IS NULL),
    CHECK (
        (delivery_state = 'failed' AND delivery_error_code IS NOT NULL AND btrim(delivery_error_code) <> '')
        OR (delivery_state <> 'failed' AND delivery_error_code IS NULL)
    )
);

CREATE UNIQUE INDEX business_invitations_open_account_idx
    ON business_invitations (account_id)
    WHERE consumed_at IS NULL AND revoked_at IS NULL;

CREATE INDEX business_invitations_account_created_idx
    ON business_invitations (account_id, created_at DESC, id DESC);

CREATE INDEX accounts_business_created_idx
    ON accounts (created_at DESC, id DESC)
    WHERE role = 'business';

-- +goose Down
LOCK TABLE business_invitations IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM business_invitations) THEN
        RAISE EXCEPTION 'business invitation data exists; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP INDEX accounts_business_created_idx;
DROP INDEX business_invitations_account_created_idx;
DROP INDEX business_invitations_open_account_idx;
DROP TABLE business_invitations;
