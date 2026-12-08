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
