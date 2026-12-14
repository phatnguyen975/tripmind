-- +goose Up
CREATE TABLE agent_quota_settings (
    scope text PRIMARY KEY CHECK (scope IN ('individual', 'group')),
    daily_limit integer NOT NULL CHECK (daily_limit BETWEEN 0 AND 100),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    last_changed_at timestamptz,
    CHECK (
        (revision = 1 AND last_changed_at IS NULL)
        OR (revision > 1 AND last_changed_at IS NOT NULL)
    )
);

INSERT INTO agent_quota_settings (scope, daily_limit, revision, last_changed_at)
VALUES
    ('individual', 5, 1, NULL),
    ('group', 10, 1, NULL);

CREATE TABLE agent_quota_setting_changes (
    id uuid PRIMARY KEY,
    scope text NOT NULL REFERENCES agent_quota_settings (scope),
    previous_limit integer NOT NULL CHECK (previous_limit BETWEEN 0 AND 100),
    new_limit integer NOT NULL CHECK (new_limit BETWEEN 0 AND 100),
    revision bigint NOT NULL CHECK (revision > 1),
    admin_id uuid NOT NULL REFERENCES accounts (id),
    changed_at timestamptz NOT NULL,
    CHECK (previous_limit <> new_limit),
    UNIQUE (scope, revision)
);

CREATE INDEX agent_quota_setting_changes_changed_idx
    ON agent_quota_setting_changes (changed_at DESC, id DESC);

CREATE INDEX agent_quota_setting_changes_scope_changed_idx
    ON agent_quota_setting_changes (scope, changed_at DESC, id DESC);

CREATE TABLE agent_daily_usage_counters (
    id uuid PRIMARY KEY,
    account_id uuid REFERENCES accounts (id),
    group_id uuid REFERENCES travel_groups (id),
    local_date date NOT NULL,
    admitted_count integer NOT NULL DEFAULT 0 CHECK (admitted_count >= 0),
    CHECK (
        (account_id IS NOT NULL AND group_id IS NULL)
        OR (account_id IS NULL AND group_id IS NOT NULL)
    )
);

CREATE UNIQUE INDEX agent_daily_usage_counters_account_date_idx
    ON agent_daily_usage_counters (account_id, local_date)
    WHERE account_id IS NOT NULL;

CREATE UNIQUE INDEX agent_daily_usage_counters_group_date_idx
    ON agent_daily_usage_counters (group_id, local_date)
    WHERE group_id IS NOT NULL;

ALTER TABLE agent_runs
    ADD COLUMN usage_counter_id uuid REFERENCES agent_daily_usage_counters (id);

-- +goose Down
LOCK TABLE agent_runs, agent_daily_usage_counters, agent_quota_setting_changes, agent_quota_settings IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM agent_daily_usage_counters)
       OR EXISTS (SELECT 1 FROM agent_quota_setting_changes) THEN
        RAISE EXCEPTION 'Agent quota usage or change history exists; retain the schema and recover forward';
    END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE agent_runs DROP COLUMN usage_counter_id;
DROP INDEX agent_daily_usage_counters_group_date_idx;
DROP INDEX agent_daily_usage_counters_account_date_idx;
DROP TABLE agent_daily_usage_counters;
DROP INDEX agent_quota_setting_changes_scope_changed_idx;
DROP INDEX agent_quota_setting_changes_changed_idx;
DROP TABLE agent_quota_setting_changes;
DROP TABLE agent_quota_settings;
