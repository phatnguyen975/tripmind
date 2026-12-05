-- +goose Up
CREATE TABLE account_identities (
    provider_key text NOT NULL CHECK (provider_key <> '' AND provider_key = lower(btrim(provider_key))),
    provider_subject text NOT NULL CHECK (provider_subject <> ''),
    account_id uuid NOT NULL REFERENCES accounts (id),
    linked_at timestamptz NOT NULL,
    PRIMARY KEY (provider_key, provider_subject)
);

CREATE UNIQUE INDEX account_identities_account_idx
    ON account_identities (account_id, provider_key);

CREATE TABLE google_sign_in_attempts (
    attempt_digest bytea PRIMARY KEY CHECK (octet_length(attempt_digest) = 32),
    nonce_digest bytea NOT NULL CHECK (octet_length(nonce_digest) = 32),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    consumed_at timestamptz
);

CREATE INDEX google_sign_in_attempts_expiry_idx
    ON google_sign_in_attempts (expires_at);

-- +goose Down
LOCK TABLE account_identities, google_sign_in_attempts IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM account_identities)
        OR EXISTS (SELECT 1 FROM google_sign_in_attempts) THEN
        RAISE EXCEPTION 'Google identity data exists; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE google_sign_in_attempts;
DROP TABLE account_identities;
