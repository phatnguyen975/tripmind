package dataimport

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The published files of hcm-r1, which no later release may change.
var hcmR1Digests = map[string]string{
	"places.json":             "2ea215bb8519b2310f181822de7e9f96ea373f28f9c5661b10819ac49c114673",
	"menu_items.json":         "39614f40b9ee016cd1ba3cf79878c4f6db7780c322bb644f7c0c4f0db355a26c",
	"travel_time_matrix.json": "df1dfff7f53da6fa9fdf2a518a5eed720b3634f3ce1d2bf484d15bfa5024f42b",
}

// The free places, other than eateries and nightlife venues, whose free entry
// or mandatory cost no checked source establishes.
var unverifiedEntry = []string{"p019", "p033", "p034", "p036", "p045", "p072", "p073", "p074", "p076", "p077",
	"p078", "p080", "p086", "p088", "p089", "p090"}

// Words that mark a ticket only some visitors can buy.
var concessionWords = []string{"trẻ em", "giảm", "sinh viên", "học sinh", "hssv", "cao tuổi", "u22"}

type release struct {
	places  []Place
	options []Option
	travel  Matrix
}

func readRelease(t *testing.T, dir string) release {
	t.Helper()
	var r release
	for file, dest := range map[string]any{
		"places.json": &r.places, "menu_items.json": &r.options, "travel_time_matrix.json": &r.travel,
	} {
		if err := ReadJSON(filepath.Join(dir, file), dest); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func TestHCMR9Release(t *testing.T) {
	data := filepath.Join("..", "..", "..", "..", "data")
	inputs := filepath.Join(data, "release-inputs", "hcm-r9")
	r, err := LoadChecked(filepath.Join(data, "checked-data"), "hcm-r9",
		filepath.Join(inputs, "price-evidence.json"), filepath.Join(inputs, "holiday-hours.json"))
	if err != nil {
		t.Fatal(err)
	}
	baseDir := filepath.Join(data, "checked-data", "hcm-r1")
	base := readRelease(t, baseDir)

	places := map[string]Place{}
	for _, p := range r.Places {
		places[p.ID] = p
	}
	options := map[string]Option{}
	for _, o := range r.Options {
		options[o.ID] = o
	}
	effects, evidence := map[string]string{}, map[string]Evidence{}
	for _, review := range r.Prices.Options {
		effects[review.ItemID], evidence[review.ItemID] = review.Effect, review.Evidence
	}
	published := map[string]bool{}
	for _, o := range base.options {
		published[o.ID] = true
	}

	t.Run("hcm-r1 is unchanged", func(t *testing.T) {
		for file, want := range hcmR1Digests {
			raw, err := os.ReadFile(filepath.Join(baseDir, file))
			if err != nil {
				t.Fatal(err)
			}
			if got := sha256.Sum256(raw); hex.EncodeToString(got[:]) != want {
				t.Errorf("%s has digest %x", file, got)
			}
		}
	})

	t.Run("carries hcm-r1 forward", func(t *testing.T) {
		for _, p := range base.places {
			if !reflect.DeepEqual(places[p.ID], p) {
				t.Errorf("place %s is missing or changed", p.ID)
			}
		}
		for _, o := range base.options {
			if !reflect.DeepEqual(options[o.ID], o) {
				t.Errorf("option %s is missing or changed", o.ID)
			}
		}
		if r.Travel.Mode != base.travel.Mode || r.Travel.Unit != base.travel.Unit || r.Travel.Method != base.travel.Method ||
			r.Travel.Source != base.travel.Source || r.Travel.ComputedOn != base.travel.ComputedOn {
			t.Error("travel matrix metadata changed")
		}
		index := map[string]int{}
		for i, id := range r.Travel.IDs {
			index[id] = i
		}
		for i, from := range base.travel.IDs {
			for j, to := range base.travel.IDs {
				a, found := index[from]
				b, alsoFound := index[to]
				if !found || !alsoFound || !reflect.DeepEqual(r.Travel.Minutes[a][b], base.travel.Minutes[i][j]) ||
					!reflect.DeepEqual(r.Travel.Metres[a][b], base.travel.Metres[i][j]) {
					t.Fatalf("travel from %s to %s is missing or changed", from, to)
				}
			}
		}
	})

	t.Run("new options cite a web source under their own place", func(t *testing.T) {
		for _, o := range r.Options {
			if !published[o.ID] && (!strings.HasPrefix(o.ID, o.PlaceID+"-") || evidence[o.ID].SourceURL == "") {
				t.Errorf("new option %s", o.ID)
			}
		}
	})

	t.Run("holiday hours fall in the selected calendars", func(t *testing.T) {
		var calendars []Calendar
		for _, year := range []string{"2026", "2027"} {
			c, err := LoadCalendar(filepath.Join(data, "vn-public-holidays", year, "holidays-VN-"+year+"-r1.json"))
			if err != nil {
				t.Fatal(err)
			}
			calendars = append(calendars, c)
		}
		if err := r.CheckHolidayDates(calendars); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("reviews cite the approved evidence", func(t *testing.T) {
		// A place without a recorded price or menu source needs a web check.
		check := func(name, placeID string, e Evidence) {
			priced := slices.ContainsFunc(places[placeID].Sources, func(s Source) bool {
				return slices.Contains(s.Covers, "prices") || slices.Contains(s.Covers, "menu")
			})
			if (e.SourceFile == "") == (e.SourceURL == "") || !priced && e.SourceURL == "" {
				t.Errorf("%s cites %q and %q", name, e.SourceFile, e.SourceURL)
			}
		}
		if len(r.Prices.Defaults) != len(r.Places) {
			t.Errorf("%d default visits for %d places", len(r.Prices.Defaults), len(r.Places))
		}
		for _, d := range r.Prices.Defaults {
			check("default visit of "+d.PlaceID, d.PlaceID, d.Evidence)
		}
		for _, review := range r.Prices.Options {
			check("option "+review.ItemID, options[review.ItemID].PlaceID, review.Evidence)
		}
	})

	t.Run("covers every admission that is established", func(t *testing.T) {
		covering := map[string][]Option{}
		zeroAddOn, freeEntryItem := map[string]bool{}, map[string]bool{}
		for _, o := range r.Options {
			switch effects[o.ID] {
			case "covers_visit":
				covering[o.PlaceID] = append(covering[o.PlaceID], o)
			case "add_on":
				zeroAddOn[o.PlaceID] = zeroAddOn[o.PlaceID] || *o.Price == 0
			}
			freeEntryItem[o.PlaceID] = freeEntryItem[o.PlaceID] || o.Kind == "ticket" && *o.Price == 0
		}
		eateries := 0
		for _, p := range r.Places {
			if *p.Price > 0 {
				listed := false
				for _, o := range covering[p.ID] {
					listed = listed || *o.Price == *p.Price
					name := strings.ToLower(o.Name)
					if *o.Price == 0 || slices.ContainsFunc(concessionWords, func(w string) bool { return strings.Contains(name, w) }) {
						t.Errorf("%s: free or concession option %s covers a paid visit", p.ID, o.ID)
					}
				}
				if !listed {
					t.Errorf("%s: no covering option at the listed price %d", p.ID, *p.Price)
				}
				continue
			}
			eatery := slices.Contains([]string{"cafe", "street_food", "restaurant", "nightlife"}, p.Category) && !freeEntryItem[p.ID]
			if eatery {
				eateries++
			}
			if eatery || slices.Contains(unverifiedEntry, p.ID) {
				// The product rule must find nothing to establish the cost.
				if len(covering[p.ID]) > 0 || zeroAddOn[p.ID] {
					t.Errorf("%s: unverified free entry is eligible for Agent Mode", p.ID)
				}
				continue
			}
			if !slices.ContainsFunc(covering[p.ID], func(o Option) bool { return *o.Price == 0 }) {
				t.Errorf("%s: no zero-priced free-entry option", p.ID)
			}
		}
		if eateries != 57 {
			t.Errorf("got %d eateries and nightlife venues without free entry, want 57", eateries)
		}
	})
}
