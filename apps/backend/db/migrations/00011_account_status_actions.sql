-- +goose Up
CREATE TABLE account_status_actions (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL REFERENCES accounts (id),
    admin_id uuid NOT NULL REFERENCES accounts (id),
    action text NOT NULL CHECK (action IN ('suspend', 'reactivate')),
    reason text,
    acted_at timestamptz NOT NULL DEFAULT now(),
    delivery_state text NOT NULL CHECK (delivery_state IN ('pending', 'sent', 'failed')),
    delivery_error_code text,
    CHECK (
        (action = 'suspend' AND reason IS NOT NULL AND btrim(reason) <> '' AND char_length(reason) <= 500)
        OR (action = 'reactivate' AND (reason IS NULL OR (btrim(reason) <> '' AND char_length(reason) <= 500)))
    ),
    CHECK (
        (delivery_state = 'failed' AND delivery_error_code IS NOT NULL AND btrim(delivery_error_code) <> '' AND char_length(delivery_error_code) <= 64)
        OR (delivery_state <> 'failed' AND delivery_error_code IS NULL)
    )
);

CREATE INDEX accounts_managed_created_idx
    ON accounts (created_at DESC, id DESC)
    WHERE role IN ('member', 'business');

CREATE INDEX account_status_actions_account_acted_idx
    ON account_status_actions (account_id, acted_at DESC, id DESC);

-- +goose Down
LOCK TABLE account_status_actions IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM account_status_actions) THEN
        RAISE EXCEPTION 'account status action data exists; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP INDEX account_status_actions_account_acted_idx;
DROP INDEX accounts_managed_created_idx;
DROP TABLE account_status_actions;
