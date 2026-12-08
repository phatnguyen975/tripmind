package domain_test

import (
	"slices"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

func vnd(v domain.Vnd) *domain.Vnd { return &v }

// digestResult is a two-stop, two-participant result with one unknown visit
// charge, in draft order.
func digestResult() domain.SpendingResult {
	return domain.SpendingResult{Stops: []domain.StopSpending{
		{StopID: "s1", Costs: []domain.ParticipantCost{
			{ParticipantID: "u1", VisitChargeVnd: vnd(40000), AddOnsVnd: 15000},
			{ParticipantID: "u2", VisitChargeVnd: nil, AddOnsVnd: 0},
		}},
		{StopID: "s2", Costs: []domain.ParticipantCost{
			{ParticipantID: "u1", VisitChargeVnd: vnd(0), AddOnsVnd: 0},
			{ParticipantID: "u2", VisitChargeVnd: vnd(25000), AddOnsVnd: 5000},
		}},
	}}
}

// FEAT-004-T03.4-AC-01: the digest equals a value computed outside Go. The
// canonical JSON and the commands that hashed it were:
//
//	J='[["s1","u1",40000,15000],["s1","u2",null,0],["s2","u1",0,0],["s2","u2",25000,5000]]'
//	printf '%s' "$J" | openssl dgst -sha256 -binary | base64 | tr '+/' '-_' | tr -d '='
//	  -> gBq0DICw-nsRCNVDap0aFb-ach8zfFyGmryOXGbfUEU
//
// With the null visit charge replaced by 0 the same commands give
// yqSPccn-9mP9KvM12L9-ozwpmta2_Mp43gNfjlpffVw.
func TestEstimateDigestMatchesAValueComputedOutsideGo(t *testing.T) {
	if got, want := domain.EstimateDigest(digestResult()), "e1.gBq0DICw-nsRCNVDap0aFb-ach8zfFyGmryOXGbfUEU"; got != want {
		t.Errorf("digest = %q, want %q", got, want)
	}

	known := digestResult()
	known.Stops[0].Costs[1].VisitChargeVnd = vnd(0)
	if got, want := domain.EstimateDigest(known), "e1.yqSPccn-9mP9KvM12L9-ozwpmta2_Mp43gNfjlpffVw"; got != want {
		t.Errorf("digest with 0 in place of null = %q, want %q", got, want)
	}
}

// FEAT-004-T03.4-AC-02: any change of an amount or of the participant set
// changes the digest, and display order and warnings do not.
func TestEstimateDigestChangesWithAmountsAndParticipantsOnly(t *testing.T) {
	base := domain.EstimateDigest(digestResult())

	changed := map[string]func(*domain.SpendingResult){
		"null visit charge becomes 0": func(r *domain.SpendingResult) { r.Stops[0].Costs[1].VisitChargeVnd = vnd(0) },
		"one add-on amount":           func(r *domain.SpendingResult) { r.Stops[1].Costs[1].AddOnsVnd++ },
		"one visit charge":            func(r *domain.SpendingResult) { r.Stops[0].Costs[0].VisitChargeVnd = vnd(40001) },
		"a known charge becomes null": func(r *domain.SpendingResult) { r.Stops[1].Costs[0].VisitChargeVnd = nil },
		"a participant is removed": func(r *domain.SpendingResult) {
			for i := range r.Stops {
				r.Stops[i].Costs = r.Stops[i].Costs[:1]
			}
		},
		"stops swap":        func(r *domain.SpendingResult) { slices.Reverse(r.Stops) },
		"a stop ID":         func(r *domain.SpendingResult) { r.Stops[1].StopID = "s3" },
		"a stop is dropped": func(r *domain.SpendingResult) { r.Stops = r.Stops[:1] },
	}
	for name, change := range changed {
		t.Run(name, func(t *testing.T) {
			result := digestResult()
			change(&result)
			if got := domain.EstimateDigest(result); got == base {
				t.Errorf("digest did not change when %s", name)
			}
		})
	}

	unchanged := map[string]func(*domain.SpendingResult){
		"participants in another order": func(r *domain.SpendingResult) {
			for i := range r.Stops {
				slices.Reverse(r.Stops[i].Costs)
			}
		},
		"violations added": func(r *domain.SpendingResult) {
			r.Violations = append(r.Violations, domain.Violation{Code: domain.ViolationGroupBudgetExceeded}, domain.Violation{Code: domain.ViolationRain, StopID: "s1"})
		},
		"totals and estimates changed": func(r *domain.SpendingResult) {
			r.TotalVnd = 99
			r.Stops[0].TotalVnd = 7
			r.Participants = []domain.ParticipantSpending{{ParticipantID: "u1", EstimateVnd: 1, ExceedsCap: true, Incomplete: true}}
		},
		"cost totals changed": func(r *domain.SpendingResult) { r.Stops[0].Costs[0].TotalVnd = vnd(1) },
	}
	for name, change := range unchanged {
		t.Run(name, func(t *testing.T) {
			result := digestResult()
			change(&result)
			if got := domain.EstimateDigest(result); got != base {
				t.Errorf("digest = %q after %s, want %q", got, name, base)
			}
		})
	}
}

// Identifiers are encoded as plain JSON strings: no HTML escaping, and the
// participants of a stop are ordered by the bytes of their IDs.
func TestEstimateDigestUsesCanonicalJSONAndByteOrder(t *testing.T) {
	result := domain.SpendingResult{Stops: []domain.StopSpending{{StopID: "s<&>", Costs: []domain.ParticipantCost{
		{ParticipantID: "b", VisitChargeVnd: vnd(1)},
		{ParticipantID: "B", VisitChargeVnd: vnd(2)},
		{ParticipantID: "é", VisitChargeVnd: vnd(3)},
	}}}}

	// printf '%s' '[["s<&>","B",2,0],["s<&>","b",1,0],["s<&>","é",3,0]]' |
	//   openssl dgst -sha256 -binary | base64 | tr '+/' '-_' | tr -d '='
	if got, want := domain.EstimateDigest(result), "e1.QrvrxxHrJXyt2MeOFGxGVLGiRKkuKA-UEGdC3ZnZFcM"; got != want {
		t.Errorf("digest = %q, want %q", got, want)
	}
}
