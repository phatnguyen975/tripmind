-- name: ReadAgentQuotaLimit :one
SELECT daily_limit
FROM agent_quota_settings
WHERE scope = sqlc.arg(scope);

-- name: ReadIndividualDailyUsage :one
SELECT COALESCE((
    SELECT admitted_count
    FROM agent_daily_usage_counters
    WHERE account_id = sqlc.arg(account_id) AND local_date = sqlc.arg(local_date)
), 0)::integer AS admitted_count;

-- name: ReadGroupDailyUsage :one
SELECT COALESCE((
    SELECT admitted_count
    FROM agent_daily_usage_counters
    WHERE group_id = sqlc.arg(group_id) AND local_date = sqlc.arg(local_date)
), 0)::integer AS admitted_count;
