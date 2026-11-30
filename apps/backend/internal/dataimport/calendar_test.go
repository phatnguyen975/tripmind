package dataimport

import (
	"path/filepath"
	"testing"
)

func TestReadRepositoryCalendars(t *testing.T) {
	for _, year := range []string{"2026", "2027"} {
		file := "holidays-VN-" + year + "-r1.json"
		c, err := LoadCalendar(filepath.Join("..", "..", "..", "..", "data", "vn-public-holidays", year, file))
		if err != nil || len(c.Holidays) == 0 {
			t.Fatalf("%s: %v", year, err)
		}
	}
}
