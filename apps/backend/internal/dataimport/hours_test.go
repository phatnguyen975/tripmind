package dataimport

import "testing"

func TestPeriods(t *testing.T) {
	for _, tt := range []struct {
		name  string
		raw   [][]string
		end   int16
		fails bool
	}{
		{"closure", [][]string{}, 0, false},
		{"overnight", [][]string{{"22:00", "25:30"}}, 1530, false},
		{"midnight", [][]string{{"07:00", "24:00"}}, 1440, false},
		{"missing bound", [][]string{{"22:00"}}, 0, true},
		{"bad syntax", [][]string{{"9:00", "10:00"}}, 0, true},
		{"bad minutes", [][]string{{"09:60", "10:00"}}, 0, true},
		{"backwards", [][]string{{"10:00", "09:00"}}, 0, true},
		{"overlap", [][]string{{"10:00", "11:00"}, {"10:30", "12:00"}}, 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePeriods(tt.raw)
			if (err != nil) != tt.fails {
				t.Fatalf("periods: %v", err)
			}
			if tt.end > 0 && (len(got) != 1 || got[0][1] != tt.end) {
				t.Fatalf("end: %v", got)
			}
			if tt.name == "closure" && got == nil {
				t.Fatal("closure must be serialized as []")
			}
		})
	}
}

func TestWeekBoundary(t *testing.T) {
	week := map[string][][]string{}
	for _, day := range []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"} {
		week[day] = [][]string{}
	}
	week["sun"] = [][]string{{"23:00", "25:00"}}
	week["mon"] = [][]string{{"00:30", "01:30"}}
	if _, err := parseWeek(week); err == nil {
		t.Fatal("accepted overlap across week boundary")
	}
	week["mon"][0][0] = "01:00"
	if _, err := parseWeek(week); err != nil {
		t.Fatal(err)
	}
}
