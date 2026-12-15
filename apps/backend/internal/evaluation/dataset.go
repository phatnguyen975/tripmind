package evaluation

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	placesFile = "places.json"
	itemsFile  = "menu_items.json"
	travelFile = "travel_time_matrix.json"
)

// sharedFiles are the files of the shared checked dataset.
var sharedFiles = []string{placesFile, itemsFile, travelFile}

// weekdays pairs the keys of opening_hours with their weekday.
var weekdays = []struct {
	key string
	day time.Weekday
}{
	{"mon", time.Monday}, {"tue", time.Tuesday}, {"wed", time.Wednesday}, {"thu", time.Thursday},
	{"fri", time.Friday}, {"sat", time.Saturday}, {"sun", time.Sunday},
}

var itemKinds = []string{"ticket", "food", "drink", "service"}

// loadDataset reads the shared dataset into batch.
func loadDataset(dir string, batch *Batch, r *report) {
	if rejectFixtureFormat(dir, r) {
		return
	}
	places := loadPlaces(filepath.Join(dir, placesFile), batch, r)
	loadItems(filepath.Join(dir, itemsFile), places, batch, r)
	loadTravel(filepath.Join(dir, travelFile), places, batch, r)
	checkDescription(filepath.Join(dir, "dataset.json"), r)
}

// rejectFixtureFormat reports a folder in the scorer's fictional format.
func rejectFixtureFormat(dir string, r *report) bool {
	if exists(filepath.Join(dir, itemsFile)) {
		return false
	}
	for _, name := range []string{"menu.json", "travel.json"} {
		if exists(filepath.Join(dir, name)) {
			r.file(name, "the data folder is in the scorer's fictional fixture format (menu.json, travel.json, dataset.json)"+
				"; only the shared format is supported: %s, %s, %s", placesFile, itemsFile, travelFile)
			return true
		}
	}
	return false
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// records reads a file that holds a list of objects.
func records(path string, r *report) ([]object, bool) {
	document, ok := readDocument(path, r)
	if !ok {
		return nil, false
	}
	list, ok := document.([]any)
	if !ok || len(list) == 0 {
		r.file(path, "the file must hold a non-empty list")
		return nil, false
	}
	out := make([]object, len(list))
	for i, entry := range list {
		if out[i], ok = entry.(object); !ok {
			r.record(path, i, "must be an object")
		}
	}
	return out, true
}

// loadPlaces returns the place IDs, or nil when the file cannot be read.
func loadPlaces(path string, batch *Batch, r *report) map[planning.PlaceID]bool {
	entries, ok := records(path, r)
	if !ok {
		return nil
	}
	ids := map[planning.PlaceID]bool{}
	for i, entry := range entries {
		if entry == nil {
			continue
		}
		bad := func(field, rule string) { r.record(path, i, "%q %s", field, rule) }
		required := func(field string) string {
			s, ok := text(entry[field])
			if !ok {
				bad(field, "must be a non-empty string")
			}
			return s
		}
		coordinate := func(field string, limit float64) float64 {
			f, ok := number(entry[field])
			if !ok || f < -limit || f > limit {
				bad(field, "must be a WGS 84 coordinate")
			}
			return f
		}
		whole := func(field string, high int64) int {
			n, ok := integer(entry[field], 1, high)
			if !ok {
				bad(field, "must be a whole number in range")
			}
			return int(n)
		}
		place := Place{
			ID:              planning.PlaceID(required("id")),
			Name:            required("name"),
			Category:        required("category"),
			CategoryVI:      required("category_vi"),
			District:        required("district"),
			Address:         required("address"),
			Lat:             coordinate("lat", 90),
			Lon:             coordinate("lon", 180),
			PriceLevel:      whole("price_level", 4),
			DurationMinutes: whole("typical_duration_min", 24*60),
		}
		// The English name and the description are optional, as in the scorer.
		if name, ok := text(entry["name_en"]); ok {
			place.NameEN = &name
		}
		place.Description, _ = entry["description"].(string)
		switch entry["indoor_outdoor"] {
		case "outdoor":
			place.Outdoor = true
		case "indoor":
		default:
			bad("indoor_outdoor", "must be indoor or outdoor")
		}
		if place.Interests, ok = texts(entry["interests"]); !ok {
			bad("interests", "must be a list of strings")
		}
		if _, ok := civilDate(entry["checked_at"]); !ok {
			bad("checked_at", "must be a real date")
		}
		place.Opening = openingWeek(entry["opening_hours"], path, i, r)
		if place.ID != "" {
			if ids[place.ID] {
				r.record(path, i, `"id" must be unique`)
			}
			ids[place.ID] = true
		}
		batch.Places = append(batch.Places, place)
	}
	return ids
}

func openingWeek(value any, path string, index int, r *report) map[time.Weekday][]Period {
	hours, ok := value.(object)
	if !ok {
		r.record(path, index, `"opening_hours" must list the periods of every weekday`)
		return nil
	}
	week := map[time.Weekday][]Period{}
	for _, weekday := range weekdays {
		periods, ok := openingDay(hours[weekday.key])
		if !ok {
			r.record(path, index, "opening_hours.%s must be a list of separate HH:MM pairs that close by 48:00", weekday.key)
			continue
		}
		week[weekday.day] = periods
	}
	return week
}

func openingDay(value any) ([]Period, bool) {
	list, ok := value.([]any)
	if !ok {
		return nil, false
	}
	pairs := make([][]string, len(list))
	for i, entry := range list {
		if pairs[i], ok = texts(entry); !ok {
			return nil, false
		}
	}
	parsed, err := dataimport.ParsePeriods(pairs)
	if err != nil {
		return nil, false
	}
	periods := make([]Period, len(parsed))
	for i, p := range parsed {
		periods[i] = Period{OpensAt: int(p[0]), ClosesAt: int(p[1])}
	}
	return periods, true
}

func loadItems(path string, places map[planning.PlaceID]bool, batch *Batch, r *report) {
	entries, ok := records(path, r)
	if !ok {
		return
	}
	ids := map[planning.OptionID]bool{}
	for i, entry := range entries {
		if entry == nil {
			continue
		}
		bad := func(field, rule string) { r.record(path, i, "%q %s", field, rule) }
		required := func(field string) string {
			s, ok := text(entry[field])
			if !ok {
				bad(field, "must be a non-empty string")
			}
			return s
		}
		item := Item{
			ID:      planning.OptionID(required("item_id")),
			PlaceID: planning.PlaceID(required("place_id")),
			Name:    required("name"),
			Kind:    required("kind"),
		}
		if item.PriceVnd, ok = money(entry["price_vnd"]); !ok {
			bad("price_vnd", "must be a whole number of VND")
		}
		if item.Kind != "" && !slices.Contains(itemKinds, item.Kind) {
			bad("kind", "must be ticket, food, drink or service")
		}
		if places != nil && item.PlaceID != "" && !places[item.PlaceID] {
			bad("place_id", "must name a place of "+placesFile)
		}
		if item.ID != "" {
			if ids[item.ID] {
				bad("item_id", "must be unique")
			}
			ids[item.ID] = true
		}
		batch.Items = append(batch.Items, item)
	}
}

func loadTravel(path string, places map[planning.PlaceID]bool, batch *Batch, r *report) {
	document, ok := readDocument(path, r)
	if !ok {
		return
	}
	matrix, ok := document.(object)
	if !ok {
		r.file(path, "the file must hold an object")
		return
	}
	ids, ok := texts(matrix["place_ids"])
	if !ok {
		r.file(path, `"place_ids" must be a list of strings`)
		return
	}
	seen := map[planning.PlaceID]bool{}
	unknown := false
	for _, id := range ids {
		place := planning.PlaceID(id)
		if seen[place] {
			r.file(path, `"place_ids" must be unique`)
		}
		seen[place] = true
		unknown = unknown || places != nil && !places[place]
		batch.Travel.PlaceIDs = append(batch.Travel.PlaceIDs, place)
	}
	missing := false
	for place := range places {
		missing = missing || !seen[place]
	}
	if unknown || missing {
		r.file(path, `"place_ids" must match the places of %s`, placesFile)
	}

	rows, ok := matrix["minutes"].([]any)
	if !ok || len(rows) != len(ids) {
		r.file(path, `"minutes" must be a square table with one row for each place`)
		return
	}
	batch.Travel.Minutes = make([][]*int, len(rows))
	for i, value := range rows {
		row, ok := value.([]any)
		if !ok || len(row) != len(ids) {
			r.file(path, `"minutes" must be a square table, row %d differs`, i+1)
			continue
		}
		batch.Travel.Minutes[i] = make([]*int, len(row))
		for j, cell := range row {
			if cell == nil {
				continue
			}
			n, ok := integer(cell, 0, maxSafeInteger)
			if !ok {
				r.file(path, `"minutes" row %d column %d must be a whole number of minutes or null`, i+1, j+1)
				continue
			}
			minutes := int(n)
			batch.Travel.Minutes[i][j] = &minutes
		}
	}
}

// checkDescription checks dataset.json, which the scorer reads when present.
func checkDescription(path string, r *report) {
	if !exists(path) {
		return
	}
	document, ok := readDocument(path, r)
	if !ok {
		return
	}
	description, ok := document.(object)
	if !ok {
		r.file(path, "the file must hold an object")
		return
	}
	if _, ok := text(description["name"]); !ok {
		r.file(path, `"name" must be a non-empty string`)
	}
	if _, ok := description["fictional"].(bool); !ok {
		r.file(path, `"fictional" must be true or false`)
	}
}
