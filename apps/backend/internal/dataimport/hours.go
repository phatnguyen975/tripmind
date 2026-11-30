package dataimport

import (
	"fmt"
	"slices"
	"strconv"
)

const dayMinutes = 1440

func ParsePeriods(raw [][]string) ([][2]int16, error) {
	periods := make([][2]int16, 0, len(raw))
	for _, pair := range raw {
		if len(pair) != 2 {
			return nil, fmt.Errorf("expected two times per period")
		}
		var p [2]int16
		for i, s := range pair {
			if len(s) != 5 || s[2] != ':' {
				return nil, fmt.Errorf("invalid time %q", s)
			}
			h, a := strconv.ParseUint(s[:2], 10, 8)
			m, b := strconv.ParseUint(s[3:], 10, 8)
			if a != nil || b != nil || h > 48 || m >= 60 {
				return nil, fmt.Errorf("invalid time %q", s)
			}
			p[i] = int16(h*60 + m)
		}
		if p[0] >= dayMinutes || p[1] <= p[0] || p[1] > 2*dayMinutes {
			return nil, fmt.Errorf("invalid period %v", pair)
		}
		periods = append(periods, p)
	}
	slices.SortFunc(periods, func(a, b [2]int16) int { return int(a[0]) - int(b[0]) })
	for i := 1; i < len(periods); i++ {
		if periods[i][0] < periods[i-1][1] {
			return nil, fmt.Errorf("overlapping periods")
		}
	}
	return periods, nil
}

func parseWeek(raw map[string][][]string) ([]Opening, error) {
	weekdays := []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	if len(raw) != len(weekdays) {
		return nil, fmt.Errorf("expected seven weekdays")
	}
	var openings []Opening
	const week = 7 * dayMinutes
	first, previousEnd := week, 0
	for i, day := range weekdays {
		if raw[day] == nil {
			return nil, fmt.Errorf("missing intervals array for %s", day)
		}
		periods, err := ParsePeriods(raw[day])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", day, err)
		}
		for _, p := range periods {
			start := i*dayMinutes + int(p[0])
			if start < previousEnd {
				return nil, fmt.Errorf("weekly periods overlap across days")
			}
			first = min(first, start)
			previousEnd = i*dayMinutes + int(p[1])
			openings = append(openings, Opening{int16(i + 1), p})
		}
	}
	if previousEnd > first+week {
		return nil, fmt.Errorf("weekly periods overlap across the week boundary")
	}
	return openings, nil
}
