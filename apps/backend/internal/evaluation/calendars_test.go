package evaluation_test

import (
	"strings"
	"testing"
)

func TestLoadBatchLoadsVerifiedCalendarReleases(t *testing.T) {
	w := newWorkspace(t)
	second := "calendar/2027/holidays-VN-2027-r1.json"
	w.write(second, strings.NewReplacer("2026", "2027").Replace(string(w.read(calendarFile))))
	w.calendars = append(w.calendars, second)
	calendars := w.accepted().Calendars
	if len(calendars) != 2 || calendars[0].Version != "VN-2026-r1" || calendars[1].Year != 2027 {
		t.Errorf("calendars = %+v", calendars)
	}
}

func TestLoadBatchRejectsTwoReleasesOfOneYear(t *testing.T) {
	w := newWorkspace(t)
	second := "calendar/2026/holidays-VN-2026-r2.json"
	w.write(second, strings.NewReplacer("VN-2026-r1", "VN-2026-r2", `"revision": 1`, `"revision": 2`).Replace(string(w.read(calendarFile))))
	w.calendars = append(w.calendars, second)
	find(t, w.rejected(), "holidays-VN-2026-r2.json", 0, "2026", "one release")
}

func TestLoadBatchRejectsAnUnreadableCalendarRelease(t *testing.T) {
	for name, damage := range map[string]func(w *workspace){
		"missing":   func(w *workspace) { w.remove(calendarFile) },
		"malformed": func(w *workspace) { w.write(calendarFile, `{`) },
		"unverified": func(w *workspace) {
			w.write(calendarFile, strings.Replace(string(w.read(calendarFile)), `"verified"`, `"draft"`, 1))
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			damage(w)
			find(t, w.rejected(), "holidays-VN-2026-r1.json", 0, "calendar release")
		})
	}
}

func TestLoadBatchRequiresACalendarRelease(t *testing.T) {
	w := newWorkspace(t)
	w.calendars = nil
	find(t, w.rejected(), "calendar", 0, "calendar release")
}
