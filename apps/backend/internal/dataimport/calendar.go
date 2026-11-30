package dataimport

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

type Calendar struct {
	SchemaVersion                     int `json:"schema_version"`
	Dataset, Country, Status, Version string
	Year                              int32
	Revision                          int
	Coverage                          struct {
		Start string `json:"start_date"`
		End   string `json:"end_date"`
	}
	Sources  []CalendarSource
	Holidays []Holiday
}

type CalendarSource struct {
	Kind, URL   string
	RetrievedOn string `json:"retrieved_on,omitempty"`
}

type Holiday struct {
	Date  string
	Names []string
}

func LoadCalendar(file string) (Calendar, error) {
	var c Calendar
	if err := ReadJSON(file, &c); err != nil {
		return c, err
	}
	year := strconv.Itoa(int(c.Year))
	if c.SchemaVersion != 1 || c.Dataset != "public-holidays" || c.Country != "VN" || c.Status != "verified" || len(year) != 4 || c.Year < 1000 || c.Revision < 1 ||
		c.Version != fmt.Sprintf("VN-%d-r%d", c.Year, c.Revision) || filepath.Base(file) != "holidays-"+c.Version+".json" || filepath.Base(filepath.Dir(file)) != year {
		return c, fmt.Errorf("invalid calendar identity or path: %s", file)
	}
	if !date(c.Coverage.Start) || !date(c.Coverage.End) || c.Coverage.Start > c.Coverage.End ||
		!strings.HasPrefix(c.Coverage.Start, year+"-") || !strings.HasPrefix(c.Coverage.End, year+"-") || len(c.Sources) == 0 || c.Holidays == nil {
		return c, fmt.Errorf("invalid calendar coverage or sources")
	}
	for _, s := range c.Sources {
		if s.Kind != "official-announcement" || !strings.HasPrefix(s.URL, "https://") || !webURL(s.URL) || (s.RetrievedOn != "" && !date(s.RetrievedOn)) {
			return c, fmt.Errorf("invalid official calendar source")
		}
	}
	seen := map[string]bool{}
	for _, h := range c.Holidays {
		if !date(h.Date) || h.Date < c.Coverage.Start || h.Date > c.Coverage.End || seen[h.Date] || len(h.Names) == 0 {
			return c, fmt.Errorf("invalid or duplicate holiday %q", h.Date)
		}
		seen[h.Date] = true
		names := map[string]bool{}
		for _, name := range h.Names {
			key := strings.TrimSpace(name)
			if !nonblank(name) || names[key] {
				return c, fmt.Errorf("invalid or duplicate holiday name on %s", h.Date)
			}
			names[key] = true
		}
	}
	return c, nil
}
