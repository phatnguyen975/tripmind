package domain_test

import (
	"math"
	"reflect"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// agentFacts hold a place with a listed admission, a verified free place and a
// place without an established charge.
func agentFacts() domain.ReleaseFacts {
	option := func(place domain.PlaceID, price domain.Vnd, effect domain.VisitEffect) domain.OptionFacts {
		return domain.OptionFacts{PlaceID: place, PriceVnd: price, Effect: effect}
	}
	return domain.ReleaseFacts{
		Places: map[domain.PlaceID]domain.PlaceFacts{
			"paid":    {DefaultVisitChargeVnd: ptr(80000)},
			"free":    {DefaultVisitChargeVnd: ptr(0)},
			"unknown": {},
		},
		Options: map[domain.OptionID]domain.OptionFacts{
			"paid-ticket":  option("paid", 70000, domain.VisitEffectCoversVisit),
			"paid-zero":    option("paid", 0, domain.VisitEffectCoversVisit),
			"paid-addon":   option("paid", 15000, domain.VisitEffectAddOn),
			"paid-seat":    option("paid", 45000, domain.VisitEffectAddOn),
			"paid-boat":    option("paid", 55000, domain.VisitEffectAddOn),
			"paid-unknown": option("paid", 35000, domain.VisitEffectUnresolved),
			"free-entry":   option("free", 0, domain.VisitEffectCoversVisit),
			"free-drink":   option("free", 20000, domain.VisitEffectAddOn),
		},
	}
}

// agentStop is a stop at a place with each participant's selected options.
func agentStop(id domain.StopID, place domain.PlaceID, selections map[domain.ParticipantID][]domain.OptionID) domain.Stop {
	return domain.Stop{ID: id, PlaceID: place, Selections: selections}
}

func wantSpendingViolations(t *testing.T, got []domain.Violation, want ...domain.Violation) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("violations = %+v, want %+v", got, want)
	}
}

func wantUnresolvedCost(t *testing.T, res domain.SpendingResult, stop int, participant domain.ParticipantID) {
	t.Helper()
	c := costOf(t, res, stop, participant)
	if c.VisitChargeVnd != nil || c.TotalVnd != nil {
		t.Fatalf("%s cost = %+v, want a null visit charge and total", participant, c)
	}
	if !participantOf(t, res, participant).Incomplete {
		t.Fatalf("%s is complete, want incomplete", participant)
	}
}

// T05.1-AC-01: each checked unit price is multiplied by its quantity, and the
// listed place price is neither added nor used.
func TestAgentSpendingMultipliesCheckedPricesByQuantity(t *testing.T) {
	stop := agentStop("s1", "paid", map[domain.ParticipantID][]domain.OptionID{"minh": {"paid-ticket", "paid-addon"}})
	stop.Quantities = map[domain.ParticipantID]map[domain.OptionID]domain.Quantity{"minh": {"paid-addon": 2}}

	res := domain.CalculateSpending(domain.SpendingInput{
		Mode: domain.AgentMode, Participants: []domain.ParticipantID{"minh"},
		Stops: []domain.Stop{stop}, Facts: agentFacts(),
	})

	c := costOf(t, res, 0, "minh")
	wantAmount(t, "visit charge", c.VisitChargeVnd, 70000)
	if c.AddOnsVnd != 30000 {
		t.Fatalf("add-ons = %d, want 30000", c.AddOnsVnd)
	}
	wantAmount(t, "total", c.TotalVnd, 100000)
	if got := estimateOf(t, res, "minh"); got != 100000 || res.TotalVnd != 100000 {
		t.Fatalf("estimate = %d and trip total = %d, want 100000", got, res.TotalVnd)
	}
	wantSpendingViolations(t, res.Violations)
}

// T05.1-AC-02: visit evidence is explicit, and every case without it leaves
// the participant's estimate incomplete.
func TestAgentSpendingRequiresExplicitVisitEvidence(t *testing.T) {
	const (
		selection = domain.ViolationAgentSelectionRequired
		admission = domain.ViolationAgentAdmissionRequired
		charge    = domain.ViolationVisitChargeUnresolved
	)
	cases := []struct {
		name     string
		place    domain.PlaceID
		selected []domain.OptionID
		codes    []domain.ViolationCode
		// unresolved is the option an optionUnresolved violation names.
		unresolved domain.OptionID
	}{
		{name: "nothing selected at a listed admission", place: "paid", codes: []domain.ViolationCode{selection, admission}},
		{name: "nothing selected at a free place", place: "free", codes: []domain.ViolationCode{selection}},
		{name: "nothing selected without an established charge", place: "unknown", codes: []domain.ViolationCode{selection, charge}},
		{name: "only an add-on at a listed admission", place: "paid", selected: []domain.OptionID{"paid-addon"}, codes: []domain.ViolationCode{admission}},
		{name: "only another place's option", place: "paid", selected: []domain.OptionID{"free-entry"}, codes: []domain.ViolationCode{selection, admission}},
		{name: "only an option that is not in the release", place: "free", selected: []domain.OptionID{"gone"}, codes: []domain.ViolationCode{selection}},
		{name: "only an unresolved option", place: "paid", selected: []domain.OptionID{"paid-unknown"},
			codes: []domain.ViolationCode{domain.ViolationOptionUnresolved, admission}, unresolved: "paid-unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := domain.CalculateSpending(domain.SpendingInput{
				Mode: domain.AgentMode, Participants: []domain.ParticipantID{"linh"}, Facts: agentFacts(),
				Stops: []domain.Stop{agentStop("s1", tc.place, map[domain.ParticipantID][]domain.OptionID{"linh": tc.selected})},
			})

			want := make([]domain.Violation, len(tc.codes))
			for i, code := range tc.codes {
				want[i] = domain.Violation{Code: code, StopID: "s1", ParticipantID: "linh"}
				if code == domain.ViolationOptionUnresolved {
					want[i].OptionID = tc.unresolved
				}
			}
			wantSpendingViolations(t, res.Violations, want...)
			wantUnresolvedCost(t, res, 0, "linh")
		})
	}
}

// T05.1-AC-02: a checked zero-priced covering selection, or any checked add-on
// at a free place, gives a complete stop cost beside a traveler who selected
// nothing.
func TestAgentSpendingCompletesExplicitZeroAndFreeSelections(t *testing.T) {
	res := domain.CalculateSpending(domain.SpendingInput{
		Mode: domain.AgentMode, Participants: []domain.ParticipantID{"an", "linh", "minh"}, Facts: agentFacts(),
		Stops: []domain.Stop{agentStop("s1", "free", map[domain.ParticipantID][]domain.OptionID{
			"an": {"free-drink"}, "minh": {"free-entry"},
		})},
	})

	minh := costOf(t, res, 0, "minh")
	wantAmount(t, "Minh visit charge", minh.VisitChargeVnd, 0)
	wantAmount(t, "Minh total", minh.TotalVnd, 0)
	an := costOf(t, res, 0, "an")
	wantAmount(t, "An visit charge", an.VisitChargeVnd, 0)
	wantAmount(t, "An total", an.TotalVnd, 20000)
	if participantOf(t, res, "minh").Incomplete || participantOf(t, res, "an").Incomplete {
		t.Fatalf("participants = %+v, want Minh and An complete", res.Participants)
	}
	wantSpendingViolations(t, res.Violations,
		domain.Violation{Code: domain.ViolationAgentSelectionRequired, StopID: "s1", ParticipantID: "linh"})
	wantUnresolvedCost(t, res, 0, "linh")
}

// T05.1-AC-03: two covering selections, or one with a quantity above one, give
// multipleVisitOptions.
func TestAgentSpendingReportsMultipleVisitUnits(t *testing.T) {
	stop := agentStop("s1", "paid", map[domain.ParticipantID][]domain.OptionID{
		"linh": {"paid-ticket", "paid-zero"}, "minh": {"paid-ticket"},
	})
	stop.Quantities = map[domain.ParticipantID]map[domain.OptionID]domain.Quantity{"minh": {"paid-ticket": 2}}

	res := domain.CalculateSpending(domain.SpendingInput{
		Mode: domain.AgentMode, Participants: []domain.ParticipantID{"linh", "minh"},
		Stops: []domain.Stop{stop}, Facts: agentFacts(),
	})

	wantSpendingViolations(t, res.Violations,
		domain.Violation{Code: domain.ViolationMultipleVisitOptions, StopID: "s1", ParticipantID: "linh"},
		domain.Violation{Code: domain.ViolationMultipleVisitOptions, StopID: "s1", ParticipantID: "minh"})
	wantUnresolvedCost(t, res, 0, "linh")
	wantUnresolvedCost(t, res, 0, "minh")
}

// T05.1-AC-03: a quantity below one is not a number of units, so the option
// stays unresolved.
func TestAgentSpendingReportsQuantityBelowOne(t *testing.T) {
	stop := agentStop("s1", "free", map[domain.ParticipantID][]domain.OptionID{"linh": {"free-drink"}})
	stop.Quantities = map[domain.ParticipantID]map[domain.OptionID]domain.Quantity{"linh": {"free-drink": -1}}

	res := domain.CalculateSpending(domain.SpendingInput{
		Mode: domain.AgentMode, Participants: []domain.ParticipantID{"linh"},
		Stops: []domain.Stop{stop}, Facts: agentFacts(),
	})

	wantSpendingViolations(t, res.Violations,
		domain.Violation{Code: domain.ViolationOptionUnresolved, StopID: "s1", ParticipantID: "linh", OptionID: "free-drink"})
	wantUnresolvedCost(t, res, 0, "linh")
	if res.TotalVnd != 0 {
		t.Fatalf("trip total = %d, want 0", res.TotalVnd)
	}
}

// largeFacts hold one free place with options near the public integer limit.
func largeFacts() domain.ReleaseFacts {
	const half = domain.MaxAmountVnd/2 + 1
	option := func(price domain.Vnd, effect domain.VisitEffect) domain.OptionFacts {
		return domain.OptionFacts{PlaceID: "big", PriceVnd: price, Effect: effect}
	}
	return domain.ReleaseFacts{
		Places: map[domain.PlaceID]domain.PlaceFacts{"big": {DefaultVisitChargeVnd: ptr(0)}},
		Options: map[domain.OptionID]domain.OptionFacts{
			"unit":   option(15000, domain.VisitEffectAddOn),
			"half-a": option(half, domain.VisitEffectAddOn),
			"half-b": option(half, domain.VisitEffectAddOn),
			"whole":  option(domain.MaxAmountVnd, domain.VisitEffectCoversVisit),
			// 6361 units of this price are exactly the limit.
			"factor": option(1416003655831, domain.VisitEffectAddOn),
		},
	}
}

func wantWithinLimit(t *testing.T, res domain.SpendingResult) {
	t.Helper()
	amounts := []domain.Vnd{res.TotalVnd}
	for _, p := range res.Participants {
		amounts = append(amounts, p.EstimateVnd)
	}
	for _, stop := range res.Stops {
		amounts = append(amounts, stop.TotalVnd)
		for _, c := range stop.Costs {
			amounts = append(amounts, c.AddOnsVnd)
			for _, v := range []*domain.Vnd{c.VisitChargeVnd, c.TotalVnd} {
				if v != nil {
					amounts = append(amounts, *v)
				}
			}
		}
	}
	for _, v := range amounts {
		if v < 0 || v > domain.MaxAmountVnd {
			t.Fatalf("amount %d is outside 0 to %d", v, domain.MaxAmountVnd)
		}
	}
}

// T05.1-AC-03: a product, or a stop, participant or trip sum, above
// 9007199254740991 leaves the option that crosses it unresolved, and no amount
// above the limit is returned.
func TestAgentSpendingKeepsAmountsWithinThePublicLimit(t *testing.T) {
	type selections = map[domain.ParticipantID][]domain.OptionID
	cases := []struct {
		name         string
		participants []domain.ParticipantID
		stops        []selections
		units        domain.Quantity
		wantTotal    domain.Vnd
		// wantStop, wantParticipant and wantOption name the one violation.
		wantStop        domain.StopID
		wantParticipant domain.ParticipantID
		wantOption      domain.OptionID
	}{
		{name: "price times quantity", participants: []domain.ParticipantID{"linh"},
			stops: []selections{{"linh": {"unit"}}}, units: domain.Quantity(domain.MaxAmountVnd/15000) + 1,
			wantStop: "s1", wantParticipant: "linh", wantOption: "unit"},
		{name: "a quantity whose product wraps", participants: []domain.ParticipantID{"linh"},
			stops: []selections{{"linh": {"unit"}}}, units: math.MaxInt64,
			wantStop: "s1", wantParticipant: "linh", wantOption: "unit"},
		{name: "a stop sum of add-ons", participants: []domain.ParticipantID{"linh"},
			stops:    []selections{{"linh": {"half-a", "half-b"}}},
			wantStop: "s1", wantParticipant: "linh", wantOption: "half-b"},
		{name: "a stop sum with the visit charge", participants: []domain.ParticipantID{"linh"},
			stops:    []selections{{"linh": {"unit", "whole"}}},
			wantStop: "s1", wantParticipant: "linh", wantOption: "unit"},
		{name: "a participant sum over stops", participants: []domain.ParticipantID{"linh"},
			stops:     []selections{{"linh": {"half-a"}}, {"linh": {"half-b"}}},
			wantTotal: domain.MaxAmountVnd/2 + 1, wantStop: "s2", wantParticipant: "linh", wantOption: "half-b"},
		{name: "a trip sum over participants", participants: []domain.ParticipantID{"linh", "minh"},
			stops:     []selections{{"linh": {"half-a"}, "minh": {"half-b"}}},
			wantTotal: domain.MaxAmountVnd/2 + 1, wantStop: "s1", wantParticipant: "minh", wantOption: "half-b"},
		{name: "a covering price after the limit is reached", participants: []domain.ParticipantID{"linh", "minh"},
			stops:     []selections{{"linh": {"half-a"}, "minh": {"whole"}}},
			wantTotal: domain.MaxAmountVnd/2 + 1, wantStop: "s1", wantParticipant: "minh", wantOption: "whole"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := domain.SpendingInput{Mode: domain.AgentMode, Participants: tc.participants, Facts: largeFacts()}
			for i, selected := range tc.stops {
				stop := agentStop([]domain.StopID{"s1", "s2"}[i], "big", selected)
				if tc.units != 0 {
					stop.Quantities = map[domain.ParticipantID]map[domain.OptionID]domain.Quantity{"linh": {"unit": tc.units}}
				}
				in.Stops = append(in.Stops, stop)
			}

			res := domain.CalculateSpending(in)

			wantWithinLimit(t, res)
			wantSpendingViolations(t, res.Violations, domain.Violation{Code: domain.ViolationOptionUnresolved,
				StopID: tc.wantStop, ParticipantID: tc.wantParticipant, OptionID: tc.wantOption})
			if res.TotalVnd != tc.wantTotal {
				t.Fatalf("trip total = %d, want %d", res.TotalVnd, tc.wantTotal)
			}
			if !participantOf(t, res, tc.wantParticipant).Incomplete {
				t.Fatalf("%s is complete, want incomplete", tc.wantParticipant)
			}
		})
	}
}

// T05.1-AC-03: the limit itself is a valid amount.
func TestAgentSpendingAcceptsAmountAtThePublicLimit(t *testing.T) {
	stop := agentStop("s1", "big", map[domain.ParticipantID][]domain.OptionID{"linh": {"factor"}})
	stop.Quantities = map[domain.ParticipantID]map[domain.OptionID]domain.Quantity{"linh": {"factor": 6361}}

	res := domain.CalculateSpending(domain.SpendingInput{
		Mode: domain.AgentMode, Participants: []domain.ParticipantID{"linh"},
		Stops: []domain.Stop{stop}, Facts: largeFacts(),
	})

	wantAmount(t, "total", costOf(t, res, 0, "linh").TotalVnd, 9007199254740991)
	if res.TotalVnd != 9007199254740991 {
		t.Fatalf("trip total = %d, want 9007199254740991", res.TotalVnd)
	}
	wantSpendingViolations(t, res.Violations)
}

// T05.1-AC-03: a default visit charge that no longer fits the trip sum is not
// established either, so Manual Mode returns no amount above the limit.
func TestManualSpendingKeepsDefaultChargeWithinThePublicLimit(t *testing.T) {
	facts := largeFacts()
	facts.Places["small"] = domain.PlaceFacts{DefaultVisitChargeVnd: ptr(70000)}

	res := domain.CalculateSpending(domain.SpendingInput{
		Participants: []domain.ParticipantID{"linh"}, Facts: facts,
		Stops: []domain.Stop{
			agentStop("s1", "big", map[domain.ParticipantID][]domain.OptionID{"linh": {"whole"}}),
			agentStop("s2", "small", nil),
		},
	})

	wantWithinLimit(t, res)
	wantSpendingViolations(t, res.Violations,
		domain.Violation{Code: domain.ViolationVisitChargeUnresolved, StopID: "s2", ParticipantID: "linh"})
	wantUnresolvedCost(t, res, 1, "linh")
}

// T05.1-AC-04: the lowest cap of the selected travelers applies to Agent
// estimates, a non-traveler's cap is ignored and the violation carries no cap.
func TestAgentSpendingFlagsOnlyTheEstimateAboveTheApplicableCap(t *testing.T) {
	stop := agentStop("s1", "paid", map[domain.ParticipantID][]domain.OptionID{
		"linh": {"paid-zero", "paid-seat"}, "minh": {"paid-zero", "paid-boat"},
	})
	stop.Quantities = map[domain.ParticipantID]map[domain.OptionID]domain.Quantity{
		"linh": {"paid-seat": 2}, "minh": {"paid-boat": 2},
	}

	res := domain.CalculateSpending(domain.SpendingInput{
		Mode: domain.AgentMode, Participants: []domain.ParticipantID{"linh", "minh"},
		Stops: []domain.Stop{stop}, Facts: agentFacts(),
		Limits: domain.SpendingLimits{Group: &domain.GroupLimits{BudgetVnd: ptr(300000), Members: []domain.MemberLimit{
			{ParticipantID: "linh", Eligible: true, CapVnd: ptr(100000)},
			{ParticipantID: "minh", Eligible: true},
			{ParticipantID: "outsider", Eligible: true, CapVnd: ptr(50000)},
		}}},
	})

	if linh, minh := estimateOf(t, res, "linh"), estimateOf(t, res, "minh"); linh != 90000 || minh != 110000 {
		t.Fatalf("estimates = %d and %d, want 90000 and 110000", linh, minh)
	}
	wantSpendingViolations(t, res.Violations, domain.Violation{Code: domain.ViolationParticipantCapExceeded, ParticipantID: "minh"})
	if participantOf(t, res, "linh").ExceedsCap || !participantOf(t, res, "minh").ExceedsCap {
		t.Fatalf("participants = %+v, want only Minh over the cap", res.Participants)
	}
}
