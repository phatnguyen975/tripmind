package dataimport

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckedSnapshotValidation(t *testing.T) {
	for _, tt := range []struct {
		name    string
		change  func(*Checked)
		message string
	}{
		{name: "valid", change: func(*Checked) {}},
		{name: "wrong review version", change: func(r *Checked) { r.Prices.Version = "test-r2" }, message: "matching snapshots"},
		{name: "missing review", change: func(r *Checked) { r.Prices.Options = r.Prices.Options[:0] }, message: "cover all"},
		{name: "mismatched default", change: func(r *Checked) { r.Prices.Defaults[0].Price = new(int64(2)) }, message: "invalid default"},
		{name: "bad source reference", change: func(r *Checked) { r.Prices.Options[0].Evidence.SourceID = "other" }, message: "invalid price review"},
		{name: "missing route value", change: func(r *Checked) { r.Travel.Minutes[0][0] = nil }, message: "invalid travel"},
		{name: "wrong units", change: func(r *Checked) { r.Travel.Unit.Distance = "km" }, message: "invalid travel matrix"},
		{name: "duplicate place", change: func(r *Checked) { r.Places = append(r.Places, r.Places[0]) }, message: "duplicate place"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := loadFixture(t)
			tt.change(&r)
			err := r.validate()
			if tt.message == "" {
				if err != nil {
					t.Fatal(err)
				}
				if len(r.Opening["p001"]) != 7 {
					t.Fatal("expected one weekly period per day")
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.message) {
				t.Fatalf("expected %q, got %v", tt.message, err)
			}
		})
	}
}

func loadFixture(t *testing.T) Checked {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "data", "checked-data", "hcm-r1")
	var r Checked
	r.Version = "hcm-r1"
	var prices PriceReview
	const review = `{"version":"hcm-r1","default_visits":[{"place_id":"p001","price_vnd":60000,"evidence":{"source_file":"menu_items.json","source_id":"p001-m1","reason":"Admission"}}],"options":[{"item_id":"p001-m1","visit_price_effect":"covers_visit","evidence":{"source_file":"menu_items.json","source_id":"p001-m1","reason":"Admission"}}]}`
	for _, input := range []struct {
		file string
		dest any
	}{{"places.json", &r.Places}, {"menu_items.json", &r.Options}} {
		if err := ReadJSON(filepath.Join(root, input.file), input.dest); err != nil {
			t.Fatal(err)
		}
	}
	if err := json.Unmarshal([]byte(review), &prices); err != nil {
		t.Fatal(err)
	}
	r.Places, r.Options = r.Places[:1], r.Options[:1]
	r.Prices = prices
	r.Holidays = HolidayReview{Version: r.Version, Overrides: []HolidayHours{}}
	r.Travel = Matrix{Mode: "motorbike", Method: "test", Source: "test", ComputedOn: "2026-11-29", IDs: []string{"p001"}, Minutes: [][]*int32{{new(int32)}}, Metres: [][]*int32{{new(int32)}}}
	r.Travel.Unit.Minutes, r.Travel.Unit.Distance = "min", "m"
	return r
}

func TestHolidayReviewsRequireSelectedCalendar(t *testing.T) {
	var r Checked
	r.Holidays.Overrides = []HolidayHours{{PlaceID: "p001", Date: "2026-01-01"}}
	if err := r.CheckHolidayDates(nil); err == nil {
		t.Fatal("accepted a day absent from selected calendars")
	}
	c := Calendar{Year: 2026, Holidays: []Holiday{{Date: "2026-01-01"}}}
	if err := r.CheckHolidayDates([]Calendar{c}); err != nil {
		t.Fatal(err)
	}
	if err := r.CheckHolidayDates([]Calendar{c, c}); err == nil {
		t.Fatal("accepted two releases for one year")
	}
}
