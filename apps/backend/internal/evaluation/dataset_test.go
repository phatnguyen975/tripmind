package evaluation_test

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
)

const sharedOnly = "only the shared format"

var datasetFiles = []string{"places.json", "menu_items.json", "travel_time_matrix.json"}

func record(document any, index int) map[string]any {
	return document.([]any)[index].(map[string]any)
}

func TestLoadBatchReadsTheSharedDataset(t *testing.T) {
	batch := newWorkspace(t).accepted()
	if len(batch.Places) != 3 || len(batch.Items) != 4 {
		t.Fatalf("got %d places and %d items", len(batch.Places), len(batch.Items))
	}
	museum, market, cafe := batch.Places[0], batch.Places[1], batch.Places[2]
	if museum.ID != "p001" || museum.Outdoor || museum.Lat != 10.7769 || museum.Lon != 106.7009 || museum.DurationMinutes != 60 {
		t.Errorf("museum = %+v", museum)
	}
	if len(museum.Opening[time.Monday]) != 0 {
		t.Errorf("museum is open on Monday: %v", museum.Opening[time.Monday])
	}
	if museum.NameEN == nil || *museum.NameEN != "Synthetic History Museum" || market.NameEN != nil || cafe.NameEN != nil {
		t.Errorf("english names = %v, %v, %v", museum.NameEN, market.NameEN, cafe.NameEN)
	}
	want := []evaluation.Period{{OpensAt: 8 * 60, ClosesAt: 11*60 + 30}, {OpensAt: 13 * 60, ClosesAt: 17 * 60}}
	if !reflect.DeepEqual(museum.Opening[time.Sunday], want) {
		t.Errorf("museum Sunday = %v", museum.Opening[time.Sunday])
	}
	if !market.Outdoor || !reflect.DeepEqual(market.Opening[time.Friday], []evaluation.Period{{OpensAt: 18 * 60, ClosesAt: 26 * 60}}) {
		t.Errorf("market = %+v", market)
	}
	if !reflect.DeepEqual(cafe.Opening[time.Monday], []evaluation.Period{{OpensAt: 0, ClosesAt: 48 * 60}}) {
		t.Errorf("cafe Monday = %v", cafe.Opening[time.Monday])
	}
	ticket := batch.Items[0]
	if ticket.ID != "p001-ticket" || ticket.PlaceID != "p001" || ticket.Kind != "ticket" || ticket.PriceVnd != 40000 {
		t.Errorf("ticket = %+v", ticket)
	}
	if len(batch.Travel.PlaceIDs) != 3 || *batch.Travel.Minutes[0][1] != 10 || *batch.Travel.Minutes[1][0] != 14 {
		t.Errorf("travel = %+v", batch.Travel)
	}
}

func TestLoadBatchAcceptsAnUnknownRoute(t *testing.T) {
	w := newWorkspace(t)
	w.edit("data/travel_time_matrix.json", func(d any) {
		d.(map[string]any)["minutes"].([]any)[0].([]any)[1] = nil
	})
	table := w.accepted().Travel.Minutes
	if len(table) != 3 || table[0][1] != nil {
		t.Errorf("minutes = %v, want no route from the first to the second place", table)
	}
}

func TestLoadBatchRejectsAnUnusableDatasetFile(t *testing.T) {
	for _, name := range datasetFiles {
		for problem, damage := range map[string]func(w *workspace){
			"missing":    func(w *workspace) { w.remove("data/" + name) },
			"unreadable": func(w *workspace) { w.remove("data/" + name); w.write("data/"+name+"/child", "") },
			"malformed":  func(w *workspace) { w.write("data/"+name, `[{"id": `) },
			"two documents": func(w *workspace) {
				w.write("data/"+name, string(w.read("data/"+name))+"{}")
			},
			"wrong shape": func(w *workspace) { w.write("data/"+name, `"text"`) },
		} {
			t.Run(name+" "+problem, func(t *testing.T) {
				w := newWorkspace(t)
				damage(w)
				find(t, w.rejected(), name, 0, sharedOnly)
			})
		}
	}
}

func TestLoadBatchRejectsAnInvalidPlace(t *testing.T) {
	for name, change := range map[string]struct {
		field string
		value any
	}{
		"blank id":            {"id", ""},
		"missing name":        {"name", nil},
		"blank category":      {"category", " "},
		"missing category_vi": {"category_vi", nil},
		"missing district":    {"district", nil},
		"missing address":     {"address", nil},
		"latitude":            {"lat", 91},
		"longitude":           {"lon", "106"},
		"environment":         {"indoor_outdoor", "covered"},
		"price level":         {"price_level", 5},
		"duration":            {"typical_duration_min", 0},
		"interests":           {"interests", []any{1}},
		"check date":          {"checked_at", "2026-02-30"},
		"hours":               {"opening_hours", nil},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			w.edit("data/places.json", func(d any) { record(d, 1)[change.field] = change.value })
			find(t, w.rejected(), "places.json", 0, "record 2", `"`+change.field+`"`, sharedOnly)
		})
	}
}

func TestLoadBatchRejectsBadOpeningPeriods(t *testing.T) {
	for name, periods := range map[string]any{
		"not a list":      "08:00-17:00",
		"not a pair":      []any{[]any{"08:00"}},
		"not a time":      []any{[]any{"8:00", "17:00"}},
		"past 48:00":      []any{[]any{"18:00", "48:30"}},
		"opens at 24:00":  []any{[]any{"24:00", "26:00"}},
		"closes at open":  []any{[]any{"09:00", "09:00"}},
		"overlap":         []any{[]any{"09:00", "12:00"}, []any{"11:00", "13:00"}},
		"missing weekday": nil,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			w.edit("data/places.json", func(d any) {
				hours := record(d, 0)["opening_hours"].(map[string]any)
				if periods == nil {
					delete(hours, "fri")
					return
				}
				hours["fri"] = periods
			})
			find(t, w.rejected(), "places.json", 0, "record 1", "opening_hours.fri", sharedOnly)
		})
	}
}

func TestLoadBatchRejectsADuplicatePlaceID(t *testing.T) {
	w := newWorkspace(t)
	w.edit("data/places.json", func(d any) { record(d, 2)["id"] = "p001" })
	find(t, w.rejected(), "places.json", 0, "record 3", "unique")
}

func TestLoadBatchRejectsAnInvalidMenuItem(t *testing.T) {
	for name, change := range map[string]struct {
		field, rule string
		value       any
	}{
		"blank id":         {"item_id", `"item_id"`, ""},
		"duplicate id":     {"item_id", "unique", "p001-ticket"},
		"unknown place":    {"place_id", "places.json", "p999"},
		"missing name":     {"name", `"name"`, nil},
		"unknown kind":     {"kind", `"kind"`, "souvenir"},
		"fractional price": {"price_vnd", `"price_vnd"`, 1.5},
		"negative price":   {"price_vnd", `"price_vnd"`, -1},
		"price as text":    {"price_vnd", `"price_vnd"`, "15000"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			w.edit("data/menu_items.json", func(d any) { record(d, 1)[change.field] = change.value })
			find(t, w.rejected(), "menu_items.json", 0, "record 2", change.rule, sharedOnly)
		})
	}
}

func TestLoadBatchRejectsAnInvalidTravelMatrix(t *testing.T) {
	rows := func(d any) []any { return d.(map[string]any)["minutes"].([]any) }
	ids := func(d any) []any { return d.(map[string]any)["place_ids"].([]any) }
	for name, tc := range map[string]struct {
		rule   string
		change func(d any)
	}{
		"missing row":    {"square", func(d any) { d.(map[string]any)["minutes"] = rows(d)[:2] }},
		"short row":      {"square", func(d any) { rows(d)[1] = []any{1, 0} }},
		"negative":       {"whole number of minutes", func(d any) { rows(d)[0].([]any)[1] = -1 }},
		"fraction":       {"whole number of minutes", func(d any) { rows(d)[0].([]any)[1] = 1.5 }},
		"unknown place":  {"places.json", func(d any) { ids(d)[2] = "p999" }},
		"repeated place": {"unique", func(d any) { ids(d)[2] = "p001" }},
		"missing ids":    {`"place_ids"`, func(d any) { delete(d.(map[string]any), "place_ids") }},
		"missing a place": {"places.json", func(d any) {
			d.(map[string]any)["place_ids"] = ids(d)[:2]
			d.(map[string]any)["minutes"] = []any{[]any{0, 1}, []any{1, 0}}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			w.edit("data/travel_time_matrix.json", tc.change)
			find(t, w.rejected(), "travel_time_matrix.json", 0, tc.rule, sharedOnly)
		})
	}
}

func TestLoadBatchRejectsTheFixtureFormat(t *testing.T) {
	w := newWorkspace(t)
	if err := os.RemoveAll(w.path("data")); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(w.path("data"), os.DirFS("testdata/fixture-format")); err != nil {
		t.Fatal(err)
	}
	violations := w.rejected()
	v := find(t, violations, "menu.json", 0, "fixture format", sharedOnly)
	for _, name := range datasetFiles {
		if !strings.Contains(v.String(), name) {
			t.Errorf("diagnostic does not name %s: %s", name, v)
		}
	}
}

// The scorer reads dataset.json in the shared format too and rejects a bad one.
func TestLoadBatchChecksAnOptionalDatasetDescription(t *testing.T) {
	w := newWorkspace(t)
	w.write("data/dataset.json", `{"name": "Synthetic", "fictional": false}`)
	w.accepted()
	w.write("data/dataset.json", `{"name": "Synthetic"}`)
	find(t, w.rejected(), "dataset.json", 0, `"fictional"`)
}
