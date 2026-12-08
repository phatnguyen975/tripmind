package domain_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// tripWith builds a one-stop draft in which every participant's estimate is
// exactly the amount given, through a covering option priced at that amount.
func tripWith(estimates map[domain.ParticipantID]domain.Vnd, order []domain.ParticipantID, limits domain.SpendingLimits) domain.SpendingInput {
	facts := domain.ReleaseFacts{
		Places:  map[domain.PlaceID]domain.PlaceFacts{"pq": {}},
		Options: map[domain.OptionID]domain.OptionFacts{},
	}
	selections := map[domain.ParticipantID][]domain.OptionID{}
	for id, amount := range estimates {
		opt := domain.OptionID("pq-" + string(id))
		facts.Options[opt] = domain.OptionFacts{PlaceID: "pq", PriceVnd: amount, Effect: domain.VisitEffectCoversVisit}
		selections[id] = []domain.OptionID{opt}
	}
	return domain.SpendingInput{
		Participants: order,
		Stops:        []domain.Stop{{ID: "s1", PlaceID: "pq", Selections: selections}},
		Facts:        facts,
		Limits:       limits,
	}
}

func members(entries ...domain.MemberLimit) *domain.GroupLimits {
	return &domain.GroupLimits{Members: entries}
}

func member(id domain.ParticipantID, eligible bool, cap *domain.Vnd) domain.MemberLimit {
	return domain.MemberLimit{ParticipantID: id, Eligible: eligible, CapVnd: cap}
}

func flagged(res domain.SpendingResult) []domain.ParticipantID {
	var out []domain.ParticipantID
	for _, p := range res.Participants {
		if p.ExceedsCap {
			out = append(out, p.ParticipantID)
		}
	}
	return out
}

// T01.3-AC-01: the individual budget is inclusive, and an individual trip
// never has an applicable cap.
func TestCheckLimitsIndividualBudget(t *testing.T) {
	limits := domain.SpendingLimits{IndividualBudgetVnd: ptr(100000)}

	at := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 100000}, []domain.ParticipantID{"linh"}, limits))
	if len(at.Violations) != 0 || len(flagged(at)) != 0 {
		t.Fatalf("estimate at the budget: violations %+v, flagged %v, want none", at.Violations, flagged(at))
	}

	over := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 100001}, []domain.ParticipantID{"linh"}, limits))
	want := []domain.Violation{{Code: domain.ViolationIndividualBudgetExceeded, ParticipantID: "linh"}}
	if !reflect.DeepEqual(over.Violations, want) {
		t.Fatalf("violations = %+v, want %+v", over.Violations, want)
	}
	if got := flagged(over); len(got) != 0 {
		t.Fatalf("an individual trip flagged %v as exceeding the applicable cap", got)
	}
}

// T01.3-AC-02: the group budget is inclusive and applies to the total.
func TestCheckLimitsGroupBudget(t *testing.T) {
	order := []domain.ParticipantID{"linh", "minh", "an"}
	limits := domain.SpendingLimits{Group: &domain.GroupLimits{
		BudgetVnd: ptr(3000000),
		Members:   members(member("linh", true, nil), member("minh", true, nil), member("an", true, nil)).Members,
	}}

	at := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 1000000, "minh": 1000000, "an": 1000000}, order, limits))
	if len(at.Violations) != 0 {
		t.Fatalf("total at the budget: violations %+v, want none", at.Violations)
	}

	over := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 1000001, "minh": 1000000, "an": 1000000}, order, limits))
	want := []domain.Violation{{Code: domain.ViolationGroupBudgetExceeded}}
	if !reflect.DeepEqual(over.Violations, want) {
		t.Fatalf("violations = %+v, want %+v", over.Violations, want)
	}
	if got := flagged(over); len(got) != 0 {
		t.Fatalf("flagged %v with no cap, want none", got)
	}
}

// T01.3-AC-03: the lowest cap of the eligible participants applies to everyone.
func TestCheckLimitsApplicableCapIsLowestEligibleCap(t *testing.T) {
	order := []domain.ParticipantID{"linh", "minh"}
	limits := domain.SpendingLimits{Group: &domain.GroupLimits{
		Members: []domain.MemberLimit{member("linh", true, nil), member("minh", true, ptr(800000))},
	}}

	res := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 850000, "minh": 100000}, order, limits))
	want := []domain.Violation{{Code: domain.ViolationParticipantCapExceeded, ParticipantID: "linh"}}
	if !reflect.DeepEqual(res.Violations, want) {
		t.Fatalf("violations = %+v, want %+v", res.Violations, want)
	}
	if got := flagged(res); !reflect.DeepEqual(got, []domain.ParticipantID{"linh"}) {
		t.Fatalf("flagged = %v, want only linh", got)
	}

	order = []domain.ParticipantID{"linh", "minh", "an"}
	lower := domain.SpendingLimits{Group: &domain.GroupLimits{
		Members: []domain.MemberLimit{member("linh", true, nil), member("minh", true, ptr(800000)), member("an", true, ptr(600000))},
	}}
	within := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 600000, "minh": 500000, "an": 600000}, order, lower))
	if len(within.Violations) != 0 || len(flagged(within)) != 0 {
		t.Fatalf("estimates at the lowest cap: violations %+v, flagged %v, want none", within.Violations, flagged(within))
	}
	above := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 600001, "minh": 500000, "an": 600000}, order, lower))
	if got := flagged(above); !reflect.DeepEqual(got, []domain.ParticipantID{"linh"}) {
		t.Fatalf("flagged = %v, want only linh above the lowest cap", got)
	}
}

// T01.3-AC-04: caps held outside the trip or by ineligible participants do
// not lower the applicable cap.
func TestCheckLimitsIgnoresCapsOutsideTripAndIneligible(t *testing.T) {
	outside := domain.SpendingLimits{Group: &domain.GroupLimits{
		Members: []domain.MemberLimit{
			member("linh", true, nil), member("minh", true, ptr(900000)), member("an", true, ptr(300000)),
		},
	}}
	res := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 850000, "minh": 850000}, []domain.ParticipantID{"linh", "minh"}, outside))
	if len(res.Violations) != 0 || len(flagged(res)) != 0 {
		t.Fatalf("cap of a member outside the trip: violations %+v, flagged %v, want none", res.Violations, flagged(res))
	}

	ineligible := domain.SpendingLimits{Group: &domain.GroupLimits{
		Members: []domain.MemberLimit{
			member("linh", true, nil), member("minh", true, ptr(900000)), member("an", false, ptr(300000)),
		},
	}}
	res = domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 850000, "minh": 850000, "an": 100000}, []domain.ParticipantID{"linh", "minh", "an"}, ineligible))
	// An's cap lowers nothing: the only violation is that An is ineligible.
	wantIneligible := []domain.Violation{{Code: domain.ViolationParticipantIneligible, ParticipantID: "an"}}
	if !reflect.DeepEqual(res.Violations, wantIneligible) || len(flagged(res)) != 0 {
		t.Fatalf("cap of an ineligible participant: violations %+v, flagged %v, want only %+v", res.Violations, flagged(res), wantIneligible)
	}
}

// T01.3-AC-05: a cap violation reports neither the cap, the excess nor the
// member who set it.
func TestCheckLimitsNeverAttributesCap(t *testing.T) {
	limits := domain.SpendingLimits{Group: &domain.GroupLimits{
		Members: []domain.MemberLimit{member("linh", true, nil), member("minh", true, ptr(800000))},
	}}
	res := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 850000, "minh": 700000}, []domain.ParticipantID{"linh", "minh"}, limits))

	want := []domain.Violation{{Code: domain.ViolationParticipantCapExceeded, ParticipantID: "linh"}}
	if !reflect.DeepEqual(res.Violations, want) {
		t.Fatalf("violations = %+v, want %+v", res.Violations, want)
	}
	if got := flagged(res); !reflect.DeepEqual(got, []domain.ParticipantID{"linh"}) {
		t.Fatalf("flagged = %v, want only linh", got)
	}

	// The result types have no field that can hold a cap, an excess or an amount.
	for _, typ := range []reflect.Type{reflect.TypeOf(domain.Violation{}), reflect.TypeOf(domain.ParticipantSpending{})} {
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			name := strings.ToLower(f.Name)
			if f.Type.Kind() == reflect.Bool && f.Name == "ExceedsCap" {
				continue
			}
			for _, banned := range []string{"cap", "excess", "holder", "over", "limit"} {
				if strings.Contains(name, banned) {
					t.Errorf("%s.%s can carry cap information", typ.Name(), f.Name)
				}
			}
			if typ.Name() == "Violation" && strings.Contains(name, "vnd") {
				t.Errorf("%s.%s can carry an amount", typ.Name(), f.Name)
			}
		}
	}

	// Compare numbers by value, because Linh's estimate of 850000 contains the
	// digits of the 50000 excess.
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	var numbers []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for _, e := range x {
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		case json.Number:
			numbers = append(numbers, x.String())
		}
	}
	walk(doc)
	for _, n := range numbers {
		if n == strconv.Itoa(800000) || n == strconv.Itoa(50000) {
			t.Errorf("result contains the number %s, which is the cap or the excess", n)
		}
	}
	for _, v := range res.Violations {
		if v.ParticipantID == "minh" {
			t.Errorf("violation %+v names the cap holder", v)
		}
	}
}

// T01.3-AC-06: limits use the estimate of known costs even when it is incomplete.
func TestCheckLimitsUseKnownCostsOfIncompleteEstimate(t *testing.T) {
	in := domain.SpendingInput{
		Participants: []domain.ParticipantID{"linh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p001"},
			{ID: "s2", PlaceID: "p023"},
		},
		Facts:  specFacts(),
		Limits: domain.SpendingLimits{IndividualBudgetVnd: ptr(50000)},
	}
	res := domain.CalculateSpending(in)

	if got := len(violationsOf(res, domain.ViolationIndividualBudgetExceeded)); got != 1 {
		t.Fatalf("individualBudgetExceeded violations = %d, want 1 for the known 60000", got)
	}
	if got := len(violationsOf(res, domain.ViolationVisitChargeUnresolved)); got != 1 {
		t.Fatalf("visitChargeUnresolved violations = %d, want 1 alongside the budget violation", got)
	}

	group := domain.SpendingInput{
		Participants: []domain.ParticipantID{"linh", "minh"},
		Stops: []domain.Stop{
			{ID: "s1", PlaceID: "p001"},
			{ID: "s2", PlaceID: "p023", Selections: map[domain.ParticipantID][]domain.OptionID{"minh": {"p023-k1"}}},
		},
		Facts: specFacts(),
		Limits: domain.SpendingLimits{Group: &domain.GroupLimits{
			Members: []domain.MemberLimit{member("linh", true, nil), member("minh", true, ptr(50000))},
		}},
	}
	got := domain.CalculateSpending(group)
	if flags := flagged(got); !reflect.DeepEqual(flags, []domain.ParticipantID{"linh", "minh"}) {
		t.Fatalf("flagged = %v, want linh (known 60000, incomplete) and minh (310000)", flags)
	}
}
