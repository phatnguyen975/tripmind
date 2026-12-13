-- name: ListActiveHolidayCalendars :many
-- The active public holiday calendar release of each requested calendar year.
-- A year without an active release has no row.
SELECT id, calendar_year, version, coverage_start, coverage_end
FROM holiday_calendar_releases
WHERE is_active AND calendar_year = ANY(sqlc.arg(years)::int[])
ORDER BY calendar_year;

-- name: ListPublicHolidayDates :many
-- The public holidays of the given calendar releases.
SELECT release_id, holiday_date
FROM public_holidays
WHERE release_id = ANY(sqlc.arg(release_ids)::uuid[])
ORDER BY release_id, holiday_date;

-- name: ListHolidayCalendarReleases :many
-- Calendar releases by identifier, whether or not they are active.
SELECT id, version, coverage_start, coverage_end
FROM holiday_calendar_releases
WHERE id = ANY(sqlc.arg(release_ids)::uuid[])
ORDER BY calendar_year, version;

-- name: ListPublicHolidayNames :many
-- The public holidays of the given calendar releases with their names.
SELECT release_id, holiday_date, names
FROM public_holidays
WHERE release_id = ANY(sqlc.arg(release_ids)::uuid[])
ORDER BY release_id, holiday_date;
