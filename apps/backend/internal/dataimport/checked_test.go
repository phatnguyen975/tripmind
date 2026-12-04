package dataimport

import (
	"encoding/json"
	"fmt"
	"os"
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

// withPlaces replaces the fixture places with clones of p001 under the
// same category code, one per Vietnamese label, and grows the travel
// matrix to match so that only the label rule can reject the release.
func withPlaces(t *testing.T, r *Checked, labels ...string) {
	t.Helper()
	base := r.Places[0]
	r.Places = r.Places[:0]
	ids := make([]string, len(labels))
	for i, label := range labels {
		p := base
		if i > 0 {
			p.ID = fmt.Sprintf("x%03d", i+1)
		}
		p.CategoryVI = label
		r.Places = append(r.Places, p)
		ids[i] = p.ID
	}
	n := len(ids)
	r.Travel.IDs = ids
	r.Travel.Minutes, r.Travel.Metres = make([][]*int32, n), make([][]*int32, n)
	for i := range n {
		r.Travel.Minutes[i], r.Travel.Metres[i] = make([]*int32, n), make([]*int32, n)
		for j := range n {
			v := int32(0)
			if i != j {
				v = 1
			}
			r.Travel.Minutes[i][j], r.Travel.Metres[i][j] = new(v), new(v)
		}
	}
}

func TestCheckedRejectsTwoVietnameseLabelsForOneTypeCode(t *testing.T) {
	// Precomposed (NFC) and decomposed (NFD) spellings of "Bảo tàng".
	const composed, decomposed = "B\u1ea3o t\u00e0ng", "Ba\u0309o ta\u0300ng"
	for _, tt := range []struct {
		name   string
		labels []string
	}{
		{"different labels", []string{composed, "Công viên"}},
		{"reversed order", []string{"Công viên", composed}},
		{"letter case", []string{composed, "BẢO TÀNG"}},
		{"surrounding whitespace", []string{composed, composed + " "}},
		{"diacritic composition", []string{composed, decomposed}},
		{"conflict after agreeing places", []string{composed, composed, "Công viên"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := loadFixture(t)
			withPlaces(t, &r, tt.labels...)
			err := r.validate()
			if err == nil {
				t.Fatal("accepted two Vietnamese labels for one type code")
			}
			first, second := tt.labels[0], tt.labels[len(tt.labels)-1]
			for _, want := range []string{fmt.Sprintf("%q", r.Places[0].Category), fmt.Sprintf("%q", first), fmt.Sprintf("%q", second)} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q does not name %s", err, want)
				}
			}
		})
	}
	t.Run("message does not depend on place order", func(t *testing.T) {
		a, b := loadFixture(t), loadFixture(t)
		withPlaces(t, &a, composed, "Công viên")
		withPlaces(t, &b, "Công viên", composed)
		errA, errB := a.validate(), b.validate()
		if errA == nil || errB == nil || errA.Error() != errB.Error() {
			t.Fatalf("expected the same error for both orders, got %v and %v", errA, errB)
		}
	})
}

func TestCheckedAcceptsOneVietnameseLabelPerTypeCode(t *testing.T) {
	r := loadFixture(t)
	label := r.Places[0].CategoryVI
	withPlaces(t, &r, label, label, label)
	if err := r.validate(); err != nil {
		t.Fatal(err)
	}
	if len(r.Opening) != 3 {
		t.Fatalf("expected opening periods for 3 places, got %d", len(r.Opening))
	}
}

func TestLoadCheckedReturnsLabelErrorWithEmptyRelease(t *testing.T) {
	r := loadFixture(t)
	withPlaces(t, &r, "Bảo tàng", "Công viên")
	root := t.TempDir()
	dir := filepath.Join(root, r.Version)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path string, value any) {
		raw, err := json.Marshal(value)
		if err == nil {
			err = os.WriteFile(path, raw, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "places.json"), r.Places)
	write(filepath.Join(dir, "menu_items.json"), r.Options)
	write(filepath.Join(dir, "travel_time_matrix.json"), r.Travel)
	pricePath, holidayPath := filepath.Join(root, "prices.json"), filepath.Join(root, "holidays.json")
	write(pricePath, r.Prices)
	write(holidayPath, r.Holidays)

	got, err := LoadChecked(root, r.Version, pricePath, holidayPath)
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%q", r.Places[0].Category)) {
		t.Fatalf("expected the type code label error, got %v", err)
	}
	if got.Version != "" || got.Places != nil || got.Options != nil || got.Opening != nil {
		t.Fatalf("expected an empty release, got %+v", got)
	}
}
