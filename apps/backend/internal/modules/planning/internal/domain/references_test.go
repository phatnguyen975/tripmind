package domain_test

import (
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// T01.4-AC-03: a selected option that is absent from the release price facts
// is neither priced nor reported by the calculator.
func TestCalculateSpendingIgnoresOptionAbsentFromFacts(t *testing.T) {
	res := domain.CalculateSpending(domain.SpendingInput{
		Participants: []domain.ParticipantID{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p001", Selections: map[domain.ParticipantID][]domain.OptionID{"linh": {"p001-unknown"}}},
		},
		Facts: specFacts(),
	})

	c := costOf(t, res, 0, "linh")
	wantAmount(t, "visit charge", c.VisitChargeVnd, 60000)
	if c.AddOnsVnd != 0 {
		t.Fatalf("add-ons = %d, want 0", c.AddOnsVnd)
	}
	wantAmount(t, "total", c.TotalVnd, 60000)
	if len(res.Violations) != 0 {
		t.Fatalf("violations = %+v, want none", res.Violations)
	}
	if participantOf(t, res, "linh").Incomplete {
		t.Fatal("Linh is incomplete, want complete")
	}
}

// T01.4-AC-04: an option that belongs to another place is neither priced nor
// counted as a visit-covering option at the stop's place.
func TestCalculateSpendingIgnoresOptionOfAnotherPlace(t *testing.T) {
	facts := specFacts()

	addOn := domain.CalculateSpending(domain.SpendingInput{
		Participants: []domain.ParticipantID{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p001", Selections: map[domain.ParticipantID][]domain.OptionID{"linh": {"p015-m2"}}},
		},
		Facts: facts,
	})
	wantAmount(t, "p001 total with another place's add-on", costOf(t, addOn, 0, "linh").TotalVnd, 60000)

	unresolved := domain.CalculateSpending(domain.SpendingInput{
		Participants: []domain.ParticipantID{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p023", Selections: map[domain.ParticipantID][]domain.OptionID{"linh": {"p002-m2"}}},
		},
		Facts: facts,
	})
	if c := costOf(t, unresolved, 0, "linh"); c.VisitChargeVnd != nil || c.TotalVnd != nil {
		t.Fatalf("p023 cost = %+v, want an unresolved cost", c)
	}
	if got := len(violationsOf(unresolved, domain.ViolationVisitChargeUnresolved)); got != 1 {
		t.Fatalf("visitChargeUnresolved violations = %d, want 1", got)
	}
	if got := len(violationsOf(unresolved, domain.ViolationOptionUnresolved)); got != 0 {
		t.Fatalf("optionUnresolved violations = %d, want 0", got)
	}

	both := domain.CalculateSpending(domain.SpendingInput{
		Participants: []domain.ParticipantID{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p023", Selections: map[domain.ParticipantID][]domain.OptionID{"linh": {"p023-k1", "p002-m2"}}},
		},
		Facts: facts,
	})
	wantAmount(t, "p023 visit charge", costOf(t, both, 0, "linh").VisitChargeVnd, 250000)
	if got := len(violationsOf(both, domain.ViolationMultipleVisitOptions)); got != 0 {
		t.Fatalf("multipleVisitOptions violations = %d, want 0", got)
	}
}
