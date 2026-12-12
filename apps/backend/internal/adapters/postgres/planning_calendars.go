package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var _ planning.HolidayCalendarSource = PlanningCalendars{}

// lockPlanningPublications takes the checked release lock followed by the
// calendar locks in the order returned by the planning civil-year calculation.
func lockPlanningPublications(ctx context.Context, q *planningsql.Queries, years []int) error {
	if err := q.LockPublicationShared(ctx, publicationScopeChecked); err != nil {
		return err
	}
	for _, year := range years {
		if err := q.LockPublicationShared(ctx, int32(year)); err != nil {
			return err
		}
	}
	return nil
}

// PlanningCalendars reads the active public holiday calendar releases for
// Itinerary Planning. Holiday calendars are published data with no reading
// capability of their own, so planning's adapter reads them.
type PlanningCalendars struct {
	Pool *pgxpool.Pool
	// tx, when set, runs every read on that transaction instead of the pool.
	tx pgx.Tx
}

// db is what the calendar queries run on.
func (c PlanningCalendars) db() planningsql.DBTX {
	if c.tx != nil {
		return c.tx
	}
	return c.Pool
}

// ActiveHolidayCalendars returns the active release of each requested year
// that has one, in year order. A year without a published calendar is omitted.
func (c PlanningCalendars) ActiveHolidayCalendars(ctx context.Context, years []int) ([]planning.HolidayCalendarRelease, error) {
	if len(years) == 0 {
		return nil, nil
	}
	requested := make([]int32, len(years))
	for i, year := range years {
		requested[i] = int32(year)
	}
	q := planningsql.New(c.db())
	rows, err := q.ListActiveHolidayCalendars(ctx, requested)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	ids := make([]pgtype.UUID, len(rows))
	index := make(map[pgtype.UUID]int, len(rows))
	releases := make([]planning.HolidayCalendarRelease, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
		index[row.ID] = i
		releases[i] = planning.HolidayCalendarRelease{
			Year: int(row.CalendarYear),
			Calendar: planning.HolidayCalendar{
				Version: row.Version, CoversFrom: localDate(row.CoverageStart), CoversTo: localDate(row.CoverageEnd), Holidays: []planning.LocalDate{},
			},
		}
	}
	holidays, err := q.ListPublicHolidayDates(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, holiday := range holidays {
		i := index[holiday.ReleaseID]
		releases[i].Calendar.Holidays = append(releases[i].Calendar.Holidays, localDate(holiday.HolidayDate))
	}
	return releases, nil
}

func localDate(date pgtype.Date) planning.LocalDate {
	return planning.NewLocalDate(date.Time.Year(), date.Time.Month(), date.Time.Day())
}
