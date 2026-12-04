-- +goose Up
CREATE TABLE auth_bootstrap_states (
    scope text PRIMARY KEY CHECK (scope = 'initial_administrators'),
    completed_at timestamptz NOT NULL
);

-- +goose Down
LOCK TABLE auth_bootstrap_states IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM auth_bootstrap_states) THEN
        RAISE EXCEPTION 'administrator setup completed; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE auth_bootstrap_states;
