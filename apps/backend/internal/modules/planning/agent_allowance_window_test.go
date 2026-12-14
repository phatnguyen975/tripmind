package planning_test

import (
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestDailyAllowanceWindowHoChiMinhBoundary(t *testing.T) {
	beforeMidnight := time.Date(2026, 12, 20, 16, 59, 59, 999_000_000, time.UTC)
	date1, reset1, retry1 := planning.DailyAllowanceWindow(beforeMidnight)
	if date1.Format(time.DateOnly) != "2026-12-20" {
		t.Fatalf("beforeMidnight date = %s, want 2026-12-20", date1.Format(time.DateOnly))
	}
	if reset1.Format(time.RFC3339) != "2026-12-21T00:00:00+07:00" {
		t.Fatalf("beforeMidnight resetAt = %s, want 2026-12-21T00:00:00+07:00", reset1.Format(time.RFC3339))
	}
	if retry1 != 1 {
		t.Fatalf("beforeMidnight retryAfter = %d, want 1", retry1)
	}

	atMidnight := time.Date(2026, 12, 20, 17, 0, 0, 0, time.UTC)
	date2, reset2, retry2 := planning.DailyAllowanceWindow(atMidnight)
	if date2.Format(time.DateOnly) != "2026-12-21" {
		t.Fatalf("atMidnight date = %s, want 2026-12-21", date2.Format(time.DateOnly))
	}
	if reset2.Format(time.RFC3339) != "2026-12-22T00:00:00+07:00" {
		t.Fatalf("atMidnight resetAt = %s, want 2026-12-22T00:00:00+07:00", reset2.Format(time.RFC3339))
	}
	if retry2 != 86400 {
		t.Fatalf("atMidnight retryAfter = %d, want 86400", retry2)
	}
}
