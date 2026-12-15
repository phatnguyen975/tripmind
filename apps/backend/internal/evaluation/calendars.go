package evaluation

import "github.com/phatnguyen975/tripmind/backend/internal/dataimport"

// loadCalendars loads the verified calendar releases, at most one for a year.
func loadCalendars(files []string, batch *Batch, r *report) {
	if len(files) == 0 {
		r.file("calendar", "at least one calendar release is required")
		return
	}
	years := map[int32]bool{}
	for _, file := range files {
		calendar, err := dataimport.LoadCalendar(file)
		if err != nil {
			// The error quotes the file, so only the rule is reported.
			r.file(file, "not a readable verified calendar release at <year>/holidays-VN-<year>-r<revision>.json")
			continue
		}
		if years[calendar.Year] {
			r.file(file, "only one release of %d is allowed", calendar.Year)
			continue
		}
		years[calendar.Year] = true
		batch.Calendars = append(batch.Calendars, calendar)
	}
}
