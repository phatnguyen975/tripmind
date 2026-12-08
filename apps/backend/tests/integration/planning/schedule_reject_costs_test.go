//go:build integration

package planningintegration

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// estimateEntry is one [stopId, participantId, visitChargeVnd, addOnsVnd] entry
// of the estimate digest of D-06. A nil visitCharge is an unknown charge.
type estimateEntry struct {
	stopID, participantID string
	visitCharge           *int64
	addOns                int64
}

// d06EstimateDigest encodes entries as D-06 defines the estimate digest: "e1."
// and the unpadded base64url SHA-256 of the canonical JSON array of the
// entries, given in trip-date, stop-position and participant order. It is
// written from the definition, not from the backend's function.
func d06EstimateDigest(t *testing.T, entries []estimateEntry) string {
	t.Helper()
	canonical := make([][]any, 0, len(entries))
	for _, entry := range entries {
		var charge any
		if entry.visitCharge != nil {
			charge = *entry.visitCharge
		}
		canonical = append(canonical, []any{entry.stopID, entry.participantID, charge, entry.addOns})
	}
	var raw bytes.Buffer
	encoder := json.NewEncoder(&raw)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(canonical); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(bytes.TrimSuffix(raw.Bytes(), []byte("\n")))
	return "e1." + base64.RawURLEncoding.EncodeToString(sum[:])
}

// entriesOf reads the amounts an evaluation shows, stop by stop and participant
// by participant, as the evaluation lists them.
func entriesOf(t *testing.T, evaluation map[string]any) []estimateEntry {
	t.Helper()
	var entries []estimateEntry
	for _, stop := range evaluation["stops"].([]any) {
		stopBody := stop.(map[string]any)
		for _, cost := range stopBody["costs"].([]any) {
			costBody := cost.(map[string]any)
			entry := estimateEntry{
				stopID: stopBody["stopId"].(string), participantID: costBody["participantId"].(string),
				addOns: int64(costBody["addOnsVnd"].(float64)),
			}
			if charge, known := costBody["visitChargeVnd"].(float64); known {
				value := int64(charge)
				entry.visitCharge = &value
			}
			entries = append(entries, entry)
		}
	}
	return entries
}

func amountOf(entry estimateEntry) int64 {
	if entry.visitCharge == nil {
		return entry.addOns
	}
	return *entry.visitCharge + entry.addOns
}

func vnd(amount int64) *int64 { return &amount }

// evaluationOf reads the evaluation of the session as Linh would.
func (s *startServer) evaluationOf(t *testing.T, session string) map[string]any {
	t.Helper()
	response := s.send(t, http.MethodGet, "/planning-sessions/"+session+"/evaluation", linhID)
	if response.Code != http.StatusOK {
		t.Fatalf("evaluation = %d %s", response.Code, response.Body.String())
	}
	return decode(t, response)
}

// FEAT-004-T12.1-AC-01: Linh's draft of the spec is saveable at 90,000 VND, and
// the helper that encodes D-06 reproduces the evaluation's own estimate digest
// from the evaluation's own amounts.
func TestEstimateDigestHelperReproducesTheEvaluationsDigest(t *testing.T) {
	s := newSaveServer(t)
	session, p001Stop, p015Stop := s.linhsSpecDraft(t)

	evaluation := s.evaluationOf(t, session)

	if evaluation["saveable"] != true || evaluation["totalVnd"] != float64(90_000) {
		t.Fatalf("saveable %v, total %v; want the spec's draft saveable at 90000", evaluation["saveable"], evaluation["totalVnd"])
	}
	entries := entriesOf(t, evaluation)
	want := []estimateEntry{
		{stopID: p001Stop, participantID: linhID, visitCharge: vnd(60_000), addOns: 25_000},
		{stopID: p015Stop, participantID: linhID, visitCharge: vnd(0), addOns: 5_000},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("evaluation amounts = %+v, want %+v", entries, want)
	}
	if got := d06EstimateDigest(t, entries); got != evaluation["estimateDigest"] {
		t.Errorf("helper digest = %s, want the evaluation's %v", got, evaluation["estimateDigest"])
	}
	unknown := []estimateEntry{{stopID: p001Stop, participantID: linhID, addOns: 0}, {stopID: p015Stop, participantID: linhID, visitCharge: vnd(0), addOns: 0}}
	zero := []estimateEntry{{stopID: p001Stop, participantID: linhID, visitCharge: vnd(0)}, {stopID: p015Stop, participantID: linhID, visitCharge: vnd(0)}}
	if d06EstimateDigest(t, unknown) == d06EstimateDigest(t, zero) {
		t.Errorf("an unknown visit charge hashes like 0, want it to differ")
	}
}

// FEAT-004-T12.1-AC-02 and AC-03: a Save whose digest claims 50,000 VND for
// Linh's 90,000 VND draft is an estimate-changed with the recalculated
// evaluation although no price changed. Nothing is stored, and the same key
// saves the draft once it carries the revised digest.
func TestSaveRefusesADigestThatClaimsAnEstimateTheBackendDoesNotCalculate(t *testing.T) {
	s := newSaveServer(t)
	session, p001Stop, p015Stop := s.linhsSpecDraft(t)
	review := s.review(t, session)
	if !review.saveable || review.totalVnd != 90_000 {
		t.Fatalf("the draft is not the spec's: saveable %t, total %v", review.saveable, review.totalVnd)
	}

	// The same stops and participant with amounts that total 50,000 VND: a
	// well-formed digest, so only the claimed amounts can cause the refusal.
	claimed := []estimateEntry{
		{stopID: p001Stop, participantID: linhID, visitCharge: vnd(30_000), addOns: 15_000},
		{stopID: p015Stop, participantID: linhID, visitCharge: vnd(0), addOns: 5_000},
	}
	var claimedTotal int64
	for _, entry := range claimed {
		claimedTotal += amountOf(entry)
	}
	if claimedTotal != 50_000 {
		t.Fatalf("claimed amounts total %d, want 50000", claimedTotal)
	}
	submission := review
	submission.digest = d06EstimateDigest(t, claimed)
	if submission.digest == review.digest {
		t.Fatalf("the claimed digest is the reviewed one")
	}
	before := s.snapshot(session)

	response := s.save(t, linhID, saveKey, submission.body())

	s.documentedAs(t, schedulesItem, "post", "409", response)
	body := decode(t, response)
	evaluation, _ := body["evaluation"].(map[string]any)
	if problemType(t, response) != "estimate-changed" || evaluation == nil {
		t.Fatalf("problem %s, body %s; want estimate-changed with an evaluation", problemType(t, response), response.Body.String())
	}
	if _, has := body["violations"]; has {
		t.Errorf("estimate-changed carries violations: %v", body["violations"])
	}
	participants := evaluation["participants"].([]any)
	if evaluation["totalVnd"] != float64(90_000) || len(participants) != 1 ||
		participants[0].(map[string]any)["participantId"] != linhID || participants[0].(map[string]any)["estimateVnd"] != float64(90_000) {
		t.Errorf("evaluation total %v, participants %v; want 90000 and Linh at 90000", evaluation["totalVnd"], participants)
	}
	if evaluation["estimateDigest"] != review.digest || evaluation["estimateDigest"] == submission.digest {
		t.Errorf("evaluation digest %v, want the reviewed %s and not the claimed %s", evaluation["estimateDigest"], review.digest, submission.digest)
	}

	// AC-03: nothing is stored, and the key is not bound.
	s.assertUntouched(t, review, before)
	if after := s.snapshot(session); after.draft != before.draft || !after.updatedAt.Equal(before.updatedAt) {
		t.Errorf("the session changed: %+v -> %+v", before, after)
	}
	revised := review
	revised.digest = evaluation["estimateDigest"].(string)
	saved := s.save(t, linhID, saveKey, revised.body())
	s.documentedAs(t, schedulesItem, "post", "201", saved)
	participants = decode(t, saved)["participants"].([]any)
	if len(participants) != 1 || participants[0].(map[string]any)["estimateVnd"] != float64(90_000) {
		t.Errorf("participants = %v, want Linh at 90000", participants)
	}
}

const (
	// optionP023K1 and optionP023K2 are the spec's fixture options at p023: a
	// ticket that covers the visit and one whose effect is not established.
	optionP023K1 = "p023-k1"
	optionP023K2 = "p023-k2"
)

// unresolvedCostsRelease is the Save fixture release with the spec's p023-k1
// (250,000 VND, covers the visit) and p023-k2 (35,000 VND, effect unresolved)
// at p023, and p002-m1 given the covers-the-visit effect. p023 keeps no
// established default visit charge.
func unresolvedCostsRelease() *release {
	spec := saveRelease()
	addSaveOptions := spec.edit
	spec.edit = func(r *dataimport.Checked) {
		addSaveOptions(r)
		covering, unresolved := int64(250_000), int64(35_000)
		r.Options = append(r.Options,
			dataimport.Option{ID: optionP023K1, PlaceID: "p023", Name: "Vé tham quan", Kind: "ticket", Price: &covering},
			dataimport.Option{ID: optionP023K2, PlaceID: "p023", Name: "Vé kết hợp", Kind: "ticket", Price: &unresolved})
	}
	spec.effects[optionP023K1] = "covers_visit"
	spec.effects["p002-m1"] = "covers_visit"
	return spec
}

func newUnresolvedCostsServer(t *testing.T) *startServer {
	t.Helper()
	return newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, time.December, 7, 10, 0), release: unresolvedCostsRelease(),
		source: &forecasts{forecast: forecastOn(controlledNow)},
	})
}

// selectingAll is Linh's selection of every option given.
func selectingAll(participant string, options ...string) string {
	list := ""
	for i, option := range options {
		if i > 0 {
			list += ","
		}
		list += `"` + option + `"`
	}
	return `[{"participantId":"` + participant + `","optionIds":[` + list + `]}]`
}

// onlyStop starts Linh's session and gives it a draft of one stop on the
// saturday from startMinute for an hour, which the caller picks inside the
// place's opening hours so that no other rule applies.
func (s *startServer) onlyStop(t *testing.T, place string, startMinute int, selections string) string {
	t.Helper()
	session := s.startSession(t)
	response := s.put(t, linhID, session, edit(1, saturday, stopJSON("", place, startMinute, startMinute+60, selections)))
	if response.Code != http.StatusOK {
		t.Fatalf("draft = %d %s", response.Code, response.Body.String())
	}
	return session
}

// violationsOf lists the violations of an evaluation or a problem.
func violationsOf(body map[string]any) []map[string]any {
	var out []map[string]any
	for _, violation := range body["violations"].([]any) {
		out = append(out, violation.(map[string]any))
	}
	return out
}

// FEAT-004-T12.2-AC-01: the fixture release adds the options without making p023
// unresolved by itself. Linh's one stop at p023 that selects only p023-k1 is
// saveable.
func TestUnresolvedCostsFixtureReleaseDoesNotMakeP023UnresolvedByItself(t *testing.T) {
	s := newUnresolvedCostsServer(t)
	session := s.onlyStop(t, "p023", 660, selecting(linhID, optionP023K1))

	evaluation := s.evaluationOf(t, session)

	if evaluation["saveable"] != true || len(violationsOf(evaluation)) != 0 || evaluation["totalVnd"] != float64(250_000) {
		t.Errorf("saveable %v, violations %v, total %v; want saveable at 250000 with no violation",
			evaluation["saveable"], evaluation["violations"], evaluation["totalVnd"])
	}
}

// FEAT-004-T12.2-AC-02, AC-03 and AC-04: each unresolved cost of AC-024 is
// reported by the evaluation, and a Save of that draft is a 422 schedule-invalid
// with that one violation. Nothing is stored and the key is not bound.
func TestSaveRefusesEachUnresolvedCostWithItsViolation(t *testing.T) {
	tests := []struct {
		name, place  string
		startMinute  int
		selections   string
		code, option string
	}{
		{"p023 with no options", "p023", 660, "", "visitChargeUnresolved", ""},
		{"p023 with p023-k1 and p023-k2", "p023", 660, selectingAll(linhID, optionP023K1, optionP023K2), "optionUnresolved", optionP023K2},
		// p002 is closed from 11:30 to 13:00, so its stop is in the morning.
		{"p002 with p002-m1 and p002-m2", "p002", 600, selectingAll(linhID, "p002-m1", "p002-m2"), "multipleVisitOptions", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Each example has its own server, so one that is wrongly saved cannot
			// bind the key or fill the tables for the others.
			s := newUnresolvedCostsServer(t)
			session := s.onlyStop(t, tc.place, tc.startMinute, tc.selections)
			evaluation := s.evaluationOf(t, session)
			stopID := stopsOf(t, decode(t, s.send(t, http.MethodGet, "/planning-sessions/"+session, linhID)))[0]["stopId"].(string)

			// AC-02: the evaluation reports exactly this violation for Linh.
			violations := violationsOf(evaluation)
			if evaluation["saveable"] != false || len(violations) != 1 {
				t.Fatalf("saveable %v, violations %v; want one violation and not saveable", evaluation["saveable"], evaluation["violations"])
			}
			assertViolation := func(where string, violation map[string]any) {
				if violation["code"] != tc.code || violation["stopId"] != stopID || violation["participantId"] != linhID {
					t.Errorf("%s: violation %v, want %s at stop %s for Linh", where, violation, tc.code, stopID)
				}
				if tc.option != "" && violation["optionId"] != tc.option {
					t.Errorf("%s: violation names option %v, want %s", where, violation["optionId"], tc.option)
				}
			}
			assertViolation("evaluation", violations[0])
			participants := evaluation["participants"].([]any)
			if len(participants) != 1 || participants[0].(map[string]any)["participantId"] != linhID || participants[0].(map[string]any)["complete"] != false {
				t.Errorf("participants = %v, want Linh incomplete", participants)
			}
			costs := evaluation["stops"].([]any)[0].(map[string]any)["costs"].([]any)
			if len(costs) != 1 || costs[0].(map[string]any)["visitChargeVnd"] != nil || costs[0].(map[string]any)["totalVnd"] != nil {
				t.Errorf("costs = %v, want Linh's visit charge and total null", costs)
			}

			// AC-03: the Save of the draft at its reviewed state is refused.
			review := s.review(t, session)
			before := s.snapshot(session)
			response := s.save(t, linhID, saveKey, review.body())

			s.documentedAs(t, schedulesItem, "post", "422", response)
			body := decode(t, response)
			if got := problemType(t, response); got != "schedule-invalid" || !reflect.DeepEqual(problemViolationCodes(body), []string{tc.code}) {
				t.Fatalf("problem %s with %v, want schedule-invalid with %s alone", got, problemViolationCodes(body), tc.code)
			}
			assertViolation("save", violationsOf(body)[0])
			if body["evaluation"].(map[string]any)["saveable"] != false {
				t.Errorf("the evaluation of the refused Save is saveable")
			}

			// AC-04: nothing is stored, so the key is not bound.
			s.assertUntouched(t, review, before)
		})
	}
}
