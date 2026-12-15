package evaluation_test

import (
	"reflect"
	"strings"
	"testing"
)

const sentinel = "SENTINEL-PRIVATE-TEXT"

// damageEverywhere puts private text into every input, in places that are
// rejected, next to valid places that keep it.
func damageEverywhere(w *workspace) {
	lines := w.lines()
	w.changeRequest(individual, func(r map[string]any) {
		r["interests"] = map[string]any{"me": []any{sentinel, 1}}
		r["startingPoint"] = sentinel
		r["asOf"] = sentinel
	})
	w.changeRequest(group, func(r map[string]any) {
		member(r, 1)["id"] = sentinel
		member(r, 0)["id"] = sentinel
		r["interests"] = map[string]any{sentinel: sentinel}
	})
	w.write(requestsFile, string(w.read(requestsFile))+lines[0]+" "+sentinel+"\n{\""+sentinel+"\n")
	w.edit("data/places.json", func(d any) { record(d, 0)["checked_at"] = sentinel; record(d, 1)["id"] = sentinel })
	w.write("data/menu_items.json", `[{"item_id": `+sentinel)
	w.edit(weatherFile, func(d any) { days(d)[sentinel] = sentinel; rainOf(d, "2026-12-20")[0] = sentinel })
	w.write(calendarFile, strings.Replace(string(w.read(calendarFile)), `"Synthetic Holiday"`, `"`+sentinel+`", 7`, 1))
}

func TestLoadBatchDiagnosticsQuoteNoInput(t *testing.T) {
	w := newWorkspace(t)
	damageEverywhere(w)
	_, err := w.load()
	violations := w.rejected()
	// The damage must have reached the loader for the check to mean anything.
	for _, file := range []string{requestsFile, "places.json", "menu_items.json", "weather.json", "holidays-VN-2026-r1.json"} {
		if !strings.Contains(err.Error(), file) {
			t.Errorf("no diagnostic for %s", file)
		}
	}
	for _, v := range violations {
		if strings.Contains(v.String(), "SENTINEL") || v.Date == sentinel {
			t.Errorf("diagnostic quotes the input: %s", v)
		}
		if strings.Contains(v.String(), w.root) {
			t.Errorf("diagnostic holds a local path: %s", v)
		}
	}
}

func TestLoadBatchNeverWritesToItsInputs(t *testing.T) {
	for name, damage := range map[string]func(w *workspace){
		"accepted": func(*workspace) {},
		"rejected": damageEverywhere,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			damage(w)
			before := w.snapshot()
			_, err := w.load()
			if (err == nil) != (name == "accepted") {
				t.Fatalf("err = %v", err)
			}
			if !reflect.DeepEqual(w.snapshot(), before) {
				t.Error("loading changed the input folder")
			}
		})
	}
}
