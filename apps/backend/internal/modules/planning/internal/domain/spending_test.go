package domain_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

func ptr(v int64) *int64 { return &v }

// specFacts are the controlled price facts of the FEAT-004 specification.
func specFacts() domain.PriceFacts {
	return domain.PriceFacts{
		Places: map[string]domain.PlaceFacts{
			"p001": {DefaultVisitChargeVnd: ptr(60000)},
			"p002": {DefaultVisitChargeVnd: ptr(60000)},
			"p015": {DefaultVisitChargeVnd: ptr(0)},
			"p023": {},
		},
		Options: map[string]domain.OptionFacts{
			"p002-m1": {PlaceID: "p002", PriceVnd: 60000, Effect: domain.VisitEffectCoversVisit},
			"p002-m2": {PlaceID: "p002", PriceVnd: 30000, Effect: domain.VisitEffectCoversVisit},
			"p015-m2": {PlaceID: "p015", PriceVnd: 5000, Effect: domain.VisitEffectAddOn},
			"p001-d1": {PlaceID: "p001", PriceVnd: 25000, Effect: domain.VisitEffectAddOn},
			"p023-k1": {PlaceID: "p023", PriceVnd: 250000, Effect: domain.VisitEffectCoversVisit},
			"p023-k2": {PlaceID: "p023", PriceVnd: 35000, Effect: domain.VisitEffectUnresolved},
		},
	}
}

func costOf(t *testing.T, res domain.SpendingResult, stop int, participant string) domain.ParticipantCost {
	t.Helper()
	if stop >= len(res.Stops) {
		t.Fatalf("result has %d stops, want a stop at index %d", len(res.Stops), stop)
	}
	for _, c := range res.Stops[stop].Costs {
		if c.ParticipantID == participant {
			return c
		}
	}
	t.Fatalf("stop %d has no cost for %s", stop, participant)
	return domain.ParticipantCost{}
}

func wantAmount(t *testing.T, what string, got *int64, want int64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s is nil, want %d", what, want)
	}
	if *got != want {
		t.Fatalf("%s = %d, want %d", what, *got, want)
	}
}

func estimateOf(t *testing.T, res domain.SpendingResult, participant string) int64 {
	t.Helper()
	for _, p := range res.Participants {
		if p.ParticipantID == participant {
			return p.EstimateVnd
		}
	}
	t.Fatalf("result has no estimate for %s", participant)
	return 0
}

// T01.1-AC-01: the default visit charge is counted once and add-ons are added.
func TestCalculateSpendingDefaultChargeOnceAndAddOn(t *testing.T) {
	res := domain.CalculateSpending(domain.SpendingInput{
		Participants: []string{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p001", Selections: map[string][]string{"linh": {"p001-d1"}}},
		},
		Facts: specFacts(),
	})

	c := costOf(t, res, 0, "linh")
	wantAmount(t, "p001 visit charge", c.VisitChargeVnd, 60000)
	if c.AddOnsVnd != 25000 {
		t.Fatalf("p001 add-ons = %d, want 25000", c.AddOnsVnd)
	}
	wantAmount(t, "p001 total", c.TotalVnd, 85000)
}

// T01.1-AC-01: a verified free default of 0 is a known charge, not a missing one.
func TestCalculateSpendingVerifiedFreeDefaultIsKnown(t *testing.T) {
	res := domain.CalculateSpending(domain.SpendingInput{
		Participants: []string{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p015", Selections: map[string][]string{"linh": {"p015-m2"}}},
			{ID: "s2", PlaceID: "p015"},
		},
		Facts: specFacts(),
	})

	c := costOf(t, res, 0, "linh")
	wantAmount(t, "p015 visit charge", c.VisitChargeVnd, 0)
	if c.AddOnsVnd != 5000 {
		t.Fatalf("p015 add-ons = %d, want 5000", c.AddOnsVnd)
	}
	wantAmount(t, "p015 total", c.TotalVnd, 5000)

	free := costOf(t, res, 1, "linh")
	wantAmount(t, "free stop visit charge", free.VisitChargeVnd, 0)
	wantAmount(t, "free stop total", free.TotalVnd, 0)
}

// T01.1-AC-02: an option that covers the visit replaces the default charge
// for the participant who selected it, and only for that participant.
func TestCalculateSpendingCoveringOptionReplacesDefaultPerParticipant(t *testing.T) {
	res := domain.CalculateSpending(domain.SpendingInput{
		Participants: []string{"linh", "minh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p002", Selections: map[string][]string{"minh": {"p002-m2"}}},
		},
		Facts: specFacts(),
	})

	linh := costOf(t, res, 0, "linh")
	wantAmount(t, "Linh visit charge", linh.VisitChargeVnd, 60000)
	wantAmount(t, "Linh total", linh.TotalVnd, 60000)

	minh := costOf(t, res, 0, "minh")
	wantAmount(t, "Minh visit charge", minh.VisitChargeVnd, 30000)
	if minh.AddOnsVnd != 0 {
		t.Fatalf("Minh add-ons = %d, want 0", minh.AddOnsVnd)
	}
	wantAmount(t, "Minh total", minh.TotalVnd, 30000)
}

// T01.1-AC-03: a place without a default charge is calculable through an
// option that covers the visit.
func TestCalculateSpendingCoveringOptionEstablishesChargeWithoutDefault(t *testing.T) {
	res := domain.CalculateSpending(domain.SpendingInput{
		Participants: []string{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p023", Selections: map[string][]string{"linh": {"p023-k1"}}},
		},
		Facts: specFacts(),
	})

	c := costOf(t, res, 0, "linh")
	wantAmount(t, "p023 visit charge", c.VisitChargeVnd, 250000)
	if c.AddOnsVnd != 0 {
		t.Fatalf("p023 add-ons = %d, want 0", c.AddOnsVnd)
	}
	wantAmount(t, "p023 total", c.TotalVnd, 250000)
}

// T01.1-AC-01: the estimate sums a participant's stop totals and the trip
// total equals the participant estimates.
func TestCalculateSpendingIndividualEstimateAndTripTotal(t *testing.T) {
	res := domain.CalculateSpending(domain.SpendingInput{
		Participants: []string{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p001", Selections: map[string][]string{"linh": {"p001-d1"}}},
			{ID: "s2", PlaceID: "p015", Selections: map[string][]string{"linh": {"p015-m2"}}},
		},
		Facts: specFacts(),
	})

	if got := estimateOf(t, res, "linh"); got != 90000 {
		t.Fatalf("Linh estimate = %d, want 90000", got)
	}
	if res.TotalVnd != 90000 {
		t.Fatalf("trip total = %d, want 90000", res.TotalVnd)
	}
}

// T01.1-AC-02: each estimate sums only that participant's costs, and the stop
// and trip totals sum every participant.
func TestCalculateSpendingGroupTotals(t *testing.T) {
	res := domain.CalculateSpending(domain.SpendingInput{
		Participants: []string{"linh", "minh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p002", Selections: map[string][]string{"minh": {"p002-m2"}}},
		},
		Facts: specFacts(),
	})

	if got := estimateOf(t, res, "linh"); got != 60000 {
		t.Fatalf("Linh estimate = %d, want 60000", got)
	}
	if got := estimateOf(t, res, "minh"); got != 30000 {
		t.Fatalf("Minh estimate = %d, want 30000", got)
	}
	if got := res.Stops[0].TotalVnd; got != 90000 {
		t.Fatalf("stop total = %d, want 90000", got)
	}
	if res.TotalVnd != 90000 {
		t.Fatalf("trip total = %d, want 90000", res.TotalVnd)
	}
}

// T01.1-AC-03: an add-on selected without a visit charge does not establish
// the visit charge.
func TestCalculateSpendingAddOnDoesNotEstablishVisitCharge(t *testing.T) {
	facts := specFacts()
	facts.Options["p023-x1"] = domain.OptionFacts{PlaceID: "p023", PriceVnd: 10000, Effect: domain.VisitEffectAddOn}

	res := domain.CalculateSpending(domain.SpendingInput{
		Participants: []string{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p023", Selections: map[string][]string{"linh": {"p023-x1"}}},
		},
		Facts: facts,
	})

	c := costOf(t, res, 0, "linh")
	if c.VisitChargeVnd != nil {
		t.Fatalf("visit charge = %d, want none established", *c.VisitChargeVnd)
	}
	if c.TotalVnd != nil {
		t.Fatalf("total = %d, want none established", *c.TotalVnd)
	}
}

// T01.1-AC-04: the same draft and facts always give the same result, and the
// facts alone decide it, so a reviewed estimate cannot set it.
func TestCalculateSpendingDependsOnlyOnDraftAndFacts(t *testing.T) {
	in := domain.SpendingInput{
		Participants: []string{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p001", Selections: map[string][]string{"linh": {"p001-d1"}}},
		},
		Facts: specFacts(),
	}

	first := domain.CalculateSpending(in)
	if second := domain.CalculateSpending(in); !reflect.DeepEqual(first, second) {
		t.Fatalf("same input gave different results: %+v and %+v", first, second)
	}

	changed := specFacts()
	opt := changed.Options["p001-d1"]
	opt.PriceVnd = 40000
	changed.Options["p001-d1"] = opt
	in.Facts = changed
	if got := domain.CalculateSpending(in).TotalVnd; got != 100000 {
		t.Fatalf("trip total after the option price changed = %d, want 100000", got)
	}
}

// T01.1-AC-04: the draft-side input types have no field for a client-supplied
// price, total or estimate. Release price facts are separate and server-owned.
func TestSpendingDraftInputsCarryNoClientAmounts(t *testing.T) {
	for _, typ := range []reflect.Type{
		reflect.TypeOf(domain.SpendingInput{}),
		reflect.TypeOf(domain.Stop{}),
	} {
		for i := 0; i < typ.NumField(); i++ {
			name := strings.ToLower(typ.Field(i).Name)
			if name == "facts" {
				continue
			}
			for _, banned := range []string{"price", "total", "estimate", "vnd", "amount", "cost"} {
				if strings.Contains(name, banned) {
					t.Errorf("%s.%s can carry a client-supplied amount", typ.Name(), typ.Field(i).Name)
				}
			}
		}
	}
}
