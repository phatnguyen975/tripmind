package planning

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// proposalRelease holds ten eligible places, p01 to p10, open 08:00 to 17:00
// with a 50,000 VND ticket, and two that are not eligible: x1 has no checked
// hours and x2 has no option that establishes its visit cost.
func proposalRelease() []AgentPlace {
	var release []AgentPlace
	for i := 1; i <= 10; i++ {
		id := fmt.Sprintf("p%02d", i)
		english := "Place " + id
		release = append(release, AgentPlace{
			Facts:   places.PlanningPlace{ID: id, NameVI: "Điểm " + id, NameEN: &english, WeeklyHours: weekly(480, 1020), Outdoor: i%2 == 0},
			Options: []places.PlanningOption{option(id+"-t", 50000, places.CoversVisit)},
		})
	}
	release = append(release,
		AgentPlace{Facts: places.PlanningPlace{ID: "x1", NameVI: "Không giờ"},
			Options: []places.PlanningOption{option("x1-t", 50000, places.CoversVisit)}},
		AgentPlace{Facts: places.PlanningPlace{ID: "x2", NameVI: "Không vé", WeeklyHours: weekly(480, 1020), DefaultVisitChargeVND: charge(60000)},
			Options: []places.PlanningOption{option("x2-d", 20000, places.AddOn)}},
	)
	return release
}

func proposalEvidence() AgentProposalEvidence {
	retrieved := map[string]AgentRetrievedFacts{}
	for _, place := range proposalRelease() {
		retrieved[place.Facts.ID] = AgentRetrievedFacts{Clocks: []int{480, 1020}, Amounts: []int64{50000}}
	}
	return AgentProposalEvidence{
		Release: proposalRelease(), Retrieved: retrieved, ParticipantRefs: []string{"m1", "m2"},
		Days: []DayDocument{{Date: "2026-12-20", OpensAtMinute: 480, ClosesAtMinute: 1320}, {Date: "2026-12-21", OpensAtMinute: 480, ClosesAtMinute: 1320}},
	}
}

func scored(place string, score float64) AgentProposalCandidate {
	return AgentProposalCandidate{Place: place, Scores: []AgentProposalScore{
		{Member: "m1", Score: score, Rationale: "Mở cửa từ 08:00 với vé 50.000 đồng."},
		{Member: "m2", Score: score, Rationale: "It opens at 8:00 and its ticket costs 50,000 VND."},
	}}
}

type proposalOutput struct {
	Candidates []AgentProposalCandidate `json:"candidates"`
	DayFrame   []AgentDayFrameEntry     `json:"dayFrame"`
}

// tenPlaces proposes p01 to p10 with a day frame over both trip dates.
func tenPlaces() proposalOutput {
	var out proposalOutput
	for i := 1; i <= 10; i++ {
		out.Candidates = append(out.Candidates, scored(fmt.Sprintf("p%02d", i), float64(i)))
	}
	out.DayFrame = []AgentDayFrameEntry{
		{Date: "2026-12-20", Period: "morning", PlaceIDs: []string{"p01", "p02", "p03"}},
		{Date: "2026-12-20", Period: "afternoon", PlaceIDs: []string{"p04", "p05"}},
		{Date: "2026-12-21", Period: "morning", PlaceIDs: []string{"p06", "p07", "p08"}},
		{Date: "2026-12-21", Period: "evening", PlaceIDs: []string{"p09", "p10"}},
	}
	return out
}

// checkProposal checks fake model output that first passes the proposal
// stage's schema, as the stage passes it on.
func checkProposal(t *testing.T, out proposalOutput, evidence AgentProposalEvidence) AgentCheckedProposal {
	t.Helper()
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CheckAgentStageOutput("proposal", raw); err != nil {
		t.Fatalf("fake model output: %v", err)
	}
	return checkRawProposal(t, raw, evidence)
}

// checkRawProposal checks output whatever its schema says, for the rules the
// checker enforces on its own.
func checkRawProposal(t *testing.T, raw json.RawMessage, evidence AgentProposalEvidence) AgentCheckedProposal {
	t.Helper()
	checked, err := CheckAgentProposal(raw, evidence)
	if err != nil {
		t.Fatalf("CheckAgentProposal: %v", err)
	}
	return checked
}

func candidatePlaces(checked AgentCheckedProposal) []string {
	ids := make([]string, len(checked.Candidates))
	for i, candidate := range checked.Candidates {
		ids[i] = candidate.Place
	}
	return ids
}

func TestCheckAgentProposalCompletesTenScoredEligiblePlaces(t *testing.T) {
	out := tenPlaces()
	checked := checkProposal(t, out, proposalEvidence())

	if checked.Kind != AgentProposalComplete || len(checked.Reasons) != 0 {
		t.Fatalf("kind %q with reasons %v, want complete without reasons", checked.Kind, checked.Reasons)
	}
	if !slices.EqualFunc(checked.Candidates, out.Candidates, func(a, b AgentProposalCandidate) bool {
		return a.Place == b.Place && slices.Equal(a.Scores, b.Scores)
	}) {
		t.Errorf("candidates = %+v, want the ten proposed with their scores", checked.Candidates)
	}
	if !slices.EqualFunc(checked.DayFrame, out.DayFrame, func(a, b AgentDayFrameEntry) bool {
		return a.Date == b.Date && a.Period == b.Period && slices.Equal(a.PlaceIDs, b.PlaceIDs)
	}) {
		t.Errorf("day frame = %+v, want the proposed frame", checked.DayFrame)
	}
}

func TestCheckAgentProposalDecidesEligibilityWithoutScore(t *testing.T) {
	evidence := proposalEvidence()
	free := AgentPlace{
		Facts:   places.PlanningPlace{ID: "f1", NameVI: "Công viên", WeeklyHours: weekly(360, 1320), DefaultVisitChargeVND: charge(0), Outdoor: true},
		Options: []places.PlanningOption{option("f1-f", 0, places.AddOn)},
	}
	evidence.Release = append(evidence.Release, free)
	evidence.Retrieved["f1"] = AgentRetrievedFacts{Clocks: []int{480}, Amounts: []int64{50000}}

	var out proposalOutput
	out.Candidates = append(out.Candidates, scored("p01", 0))
	for i := 2; i <= 8; i++ {
		out.Candidates = append(out.Candidates, scored(fmt.Sprintf("p%02d", i), 5))
	}
	out.Candidates = append(out.Candidates, scored("f1", 0), scored("x1", 10), scored("x2", 10), scored("y9", 10))
	out.DayFrame = []AgentDayFrameEntry{
		{Date: "2026-12-20", Period: "morning", PlaceIDs: []string{"p01", "p02", "p03", "p04"}},
		{Date: "2026-12-21", Period: "afternoon", PlaceIDs: []string{"p05", "p06", "p07", "p08", "f1"}},
	}
	checked := checkProposal(t, out, evidence)

	want := []string{"p01", "p02", "p03", "p04", "p05", "p06", "p07", "p08", "f1"}
	if got := candidatePlaces(checked); !slices.Equal(got, want) {
		t.Errorf("candidates = %v, want %v: eligibility alone decides, whatever the score", got, want)
	}
	if checked.Kind != AgentProposalComplete || len(checked.Reasons) != 0 {
		t.Errorf("kind %q with reasons %v, want complete without reasons", checked.Kind, checked.Reasons)
	}
}

func TestCheckAgentProposalInvalidatesBrokenReferences(t *testing.T) {
	tests := []struct {
		name   string
		change func(*proposalOutput)
		reason AgentProposalReason
	}{
		{"duplicate place", func(out *proposalOutput) { out.Candidates[9] = scored("p01", 9) }, AgentProposalDuplicatePlace},
		{"day frame names an unknown place", func(out *proposalOutput) {
			out.DayFrame[0].PlaceIDs = append(out.DayFrame[0].PlaceIDs, "p11")
		}, AgentProposalUnknownDayFramePlace},
		{"day frame date outside the trip", func(out *proposalOutput) { out.DayFrame[3].Date = "2026-12-23" }, AgentProposalDayFrameDate},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := tenPlaces()
			test.change(&out)
			checked := checkProposal(t, out, proposalEvidence())

			if checked.Kind != AgentProposalInvalid || !slices.Contains(checked.Reasons, test.reason) {
				t.Errorf("kind %q with reasons %v, want invalid with %q", checked.Kind, checked.Reasons, test.reason)
			}
			places := candidatePlaces(checked)
			if len(slices.Compact(slices.Sorted(slices.Values(places)))) != len(places) {
				t.Errorf("candidates %v repeat a place", places)
			}
			for _, entry := range checked.DayFrame {
				for _, id := range entry.PlaceIDs {
					if !slices.Contains(places, id) || entry.Date == "2026-12-23" {
						t.Errorf("day frame keeps %s on %s, which is not a checked candidate on a trip date", id, entry.Date)
					}
				}
			}
		})
	}
}

func TestCheckAgentProposalDropsIneligiblePlacesFromTheDayFrame(t *testing.T) {
	out := tenPlaces()
	out.Candidates = append(out.Candidates, scored("x1", 10))
	out.DayFrame[0].PlaceIDs = append(out.DayFrame[0].PlaceIDs, "x1")
	out.DayFrame = append(out.DayFrame, AgentDayFrameEntry{Date: "2026-12-21", Period: "night", PlaceIDs: []string{"x1"}})
	checked := checkProposal(t, out, proposalEvidence())

	if checked.Kind != AgentProposalComplete || len(checked.Reasons) != 0 {
		t.Errorf("kind %q with reasons %v, want complete: an ineligible place leaves with its candidate", checked.Kind, checked.Reasons)
	}
	want := tenPlaces().DayFrame
	if !slices.EqualFunc(checked.DayFrame, want, func(a, b AgentDayFrameEntry) bool {
		return a.Date == b.Date && a.Period == b.Period && slices.Equal(a.PlaceIDs, b.PlaceIDs)
	}) {
		t.Errorf("day frame = %+v, want %+v without x1 or an entry left empty", checked.DayFrame, want)
	}
}

func TestCheckAgentProposalReportsAShortfallOfEligiblePlaces(t *testing.T) {
	var out proposalOutput
	for i := 1; i <= 7; i++ {
		out.Candidates = append(out.Candidates, scored(fmt.Sprintf("p%02d", i), float64(i)))
	}
	out.Candidates = append(out.Candidates, scored("x1", 9))
	out.DayFrame = []AgentDayFrameEntry{{Date: "2026-12-20", Period: "morning", PlaceIDs: []string{"p01", "p02", "p03", "p04", "p05", "p06", "p07"}}}
	checked := checkProposal(t, out, proposalEvidence())

	if checked.Kind != AgentProposalPartial || !slices.Equal(checked.Reasons, []AgentProposalReason{AgentProposalInsufficientCandidates}) {
		t.Fatalf("kind %q with reasons %v, want partial with only insufficientCandidates", checked.Kind, checked.Reasons)
	}
	if !slices.EqualFunc(checked.Candidates, out.Candidates[:7], func(a, b AgentProposalCandidate) bool {
		return a.Place == b.Place && slices.Equal(a.Scores, b.Scores)
	}) {
		t.Errorf("candidates = %+v, want the seven eligible places with their checked scores", checked.Candidates)
	}
}

func TestCheckAgentProposalInvalidOutranksAShortfall(t *testing.T) {
	var out proposalOutput
	for i := 1; i <= 7; i++ {
		out.Candidates = append(out.Candidates, scored(fmt.Sprintf("p%02d", i), 5))
	}
	out.Candidates = append(out.Candidates, scored("p01", 6))
	out.DayFrame = []AgentDayFrameEntry{{Date: "2026-12-20", Period: "morning", PlaceIDs: []string{"p01"}}}
	checked := checkProposal(t, out, proposalEvidence())

	want := []AgentProposalReason{AgentProposalDuplicatePlace, AgentProposalInsufficientCandidates}
	if checked.Kind != AgentProposalInvalid || !slices.Equal(checked.Reasons, want) {
		t.Errorf("kind %q with reasons %v, want invalid with %v", checked.Kind, checked.Reasons, want)
	}
}

func TestCheckAgentProposalRequiresOneScoreForEachSelectedParticipant(t *testing.T) {
	tests := []struct {
		name   string
		scores func([]AgentProposalScore) []AgentProposalScore
		reason AgentProposalReason
		// outsideSchema marks output the stage schema already refuses.
		outsideSchema bool
	}{
		{"missing score", func(s []AgentProposalScore) []AgentProposalScore { return s[:1] }, AgentProposalMissingScore, false},
		{"reference outside the selection", func(s []AgentProposalScore) []AgentProposalScore {
			return append(s, AgentProposalScore{Member: "m3", Score: 4, Rationale: s[0].Rationale})
		}, AgentProposalUnknownParticipant, false},
		{"second score for one participant", func(s []AgentProposalScore) []AgentProposalScore {
			return append(s, AgentProposalScore{Member: "m1", Score: 2, Rationale: s[0].Rationale})
		}, AgentProposalDuplicateScore, false},
		{"score of 11", func(s []AgentProposalScore) []AgentProposalScore {
			s[0].Score = 11
			return s
		}, AgentProposalScoreRange, true},
		{"negative score", func(s []AgentProposalScore) []AgentProposalScore {
			s[1].Score = -1
			return s
		}, AgentProposalScoreRange, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := tenPlaces()
			out.Candidates[3].Scores = test.scores(out.Candidates[3].Scores)
			var checked AgentCheckedProposal
			if test.outsideSchema {
				raw, err := json.Marshal(out)
				if err != nil {
					t.Fatal(err)
				}
				checked = checkRawProposal(t, raw, proposalEvidence())
			} else {
				checked = checkProposal(t, out, proposalEvidence())
			}

			if checked.Kind != AgentProposalInvalid || !slices.Equal(checked.Reasons, []AgentProposalReason{test.reason}) {
				t.Errorf("kind %q with reasons %v, want invalid with only %q", checked.Kind, checked.Reasons, test.reason)
			}
			for _, candidate := range checked.Candidates {
				for _, score := range candidate.Scores {
					if score.Member == "m3" || score.Score < 0 || score.Score > 10 {
						t.Errorf("%s keeps an unchecked score %+v", candidate.Place, score)
					}
				}
			}
			if kept := checked.Candidates[3].Scores; len(kept) > 1 && kept[0].Member == kept[1].Member {
				t.Errorf("%s keeps two scores for %s", checked.Candidates[3].Place, kept[0].Member)
			}
		})
	}
}

// p03 is indoor and p04 outdoor; the run retrieved 08:00, 17:00 and 50,000 VND
// for each place.
func TestCheckAgentProposalRejectsUngroundedRationales(t *testing.T) {
	tests := []struct {
		name, place, rationale string
	}{
		{"empty", "p04", "   "},
		{"two sentences", "p04", "Mở cửa lúc 08:00. Vé 50.000 đồng."},
		{"line break", "p04", "Mở cửa lúc 08:00\nvé hợp lý"},
		{"markup", "p04", "<b>Vé</b> 50.000 đồng."},
		{"markdown", "p04", "**Vé** chỉ 50.000 đồng."},
		{"invented price", "p04", "Vé chỉ 30.000 đồng."},
		{"invented opening time", "p04", "Mở cửa từ 07:00 mỗi ngày."},
		{"morning time for an afternoon closing", "p04", "Đóng cửa lúc 5:00."},
		{"invented time in hours", "p04", "Đóng cửa lúc 5 giờ sáng."},
		{"invented count", "p04", "It has 3 exhibition halls."},
		{"another place by Vietnamese name", "p04", "Gần Điểm p05 nên dễ kết hợp."},
		{"another place by English name", "p04", "It is close to Place p05."},
		{"indoor for an outdoor place", "p04", "Một không gian trong nhà mát mẻ."},
		{"indoor in English for an outdoor place", "p04", "A cozy indoor gallery."},
		{"outdoor for an indoor place", "p03", "Không gian ngoài trời rộng rãi."},
		{"outdoor in English for an indoor place", "p03", "Lovely open-air seating."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := tenPlaces()
			index := slices.IndexFunc(out.Candidates, func(c AgentProposalCandidate) bool { return c.Place == test.place })
			out.Candidates[index].Scores[0].Rationale = test.rationale
			checked := checkProposal(t, out, proposalEvidence())

			if checked.Kind != AgentProposalInvalid || !slices.Equal(checked.Reasons, []AgentProposalReason{AgentProposalUngroundedRationale}) {
				t.Errorf("kind %q with reasons %v, want invalid with only ungroundedRationale", checked.Kind, checked.Reasons)
			}
			if scores := checked.Candidates[index].Scores; len(scores) != 1 || scores[0].Member != "m2" {
				t.Errorf("%s keeps scores %+v, want only the grounded one of m2", test.place, scores)
			}
		})
	}
}

func TestCheckAgentProposalGroundsNumbersInWhatTheRunRetrievedForThePlace(t *testing.T) {
	evidence := proposalEvidence()
	evidence.Retrieved["p04"] = AgentRetrievedFacts{Clocks: []int{480, 1020}}
	out := tenPlaces()
	out.Candidates[3].Scores[0].Rationale = "Vé 50.000 đồng."
	checked := checkProposal(t, out, evidence)

	if checked.Kind != AgentProposalInvalid || !slices.Equal(checked.Reasons, []AgentProposalReason{AgentProposalUngroundedRationale}) {
		t.Errorf("kind %q with reasons %v, want invalid: the run never retrieved the price of p04", checked.Kind, checked.Reasons)
	}
}

func TestCheckAgentProposalAcceptsCommonWaysOfWritingCheckedFacts(t *testing.T) {
	for _, rationale := range []string{
		"Vé chỉ 50k và mở cửa từ 8h.",
		"Mở cửa từ 8h00 đến 17h00.",
		"Điểm p04 mở cửa lúc 08:00.",
		"Place p04 opens at 8:00 and closes at 17:00.",
		"Nằm ở TP. HCM, mở cửa lúc 08:00.",
		"It opens at 8 AM and closes at 5 PM.",
		"It opens at 8 a.m. and its ticket costs 50,000 VND.",
		"Mở cửa từ 8 giờ sáng đến 5 giờ chiều.",
		"Mở cửa từ 8h sáng đến 17 giờ.",
	} {
		t.Run(rationale, func(t *testing.T) {
			out := tenPlaces()
			out.Candidates[3].Scores[0].Rationale = rationale
			checked := checkProposal(t, out, proposalEvidence())

			if checked.Kind != AgentProposalComplete || len(checked.Reasons) != 0 {
				t.Errorf("kind %q with reasons %v, want complete", checked.Kind, checked.Reasons)
			}
		})
	}
}

func TestCheckAgentProposalRequiresADayFrame(t *testing.T) {
	out := tenPlaces()
	out.Candidates = append(out.Candidates, scored("x1", 10))
	out.DayFrame = []AgentDayFrameEntry{{Date: "2026-12-20", Period: "morning", PlaceIDs: []string{"x1"}}}
	checked := checkProposal(t, out, proposalEvidence())

	if checked.Kind != AgentProposalInvalid || !slices.Equal(checked.Reasons, []AgentProposalReason{AgentProposalMissingDayFrame}) {
		t.Errorf("kind %q with reasons %v, want invalid with only missingDayFrame", checked.Kind, checked.Reasons)
	}
}

func TestCheckAgentProposalReadsOvernightClosingAsAClockTime(t *testing.T) {
	for _, rationale := range []string{"Mở cửa đến 2h sáng.", "It stays open until 2:00."} {
		t.Run(rationale, func(t *testing.T) {
			evidence := proposalEvidence()
			evidence.Retrieved["p04"] = AgentRetrievedFacts{Clocks: []int{480, 1560}, Amounts: []int64{50000}}
			out := tenPlaces()
			out.Candidates[3].Scores[0].Rationale = rationale
			checked := checkProposal(t, out, evidence)

			if checked.Kind != AgentProposalComplete || len(checked.Reasons) != 0 {
				t.Errorf("kind %q with reasons %v, want complete: closing at minute 1560 is 2:00", checked.Kind, checked.Reasons)
			}
		})
	}
}

func TestCheckAgentProposalRejectsAnotherPlaceWhoseNameHoldsTheCandidates(t *testing.T) {
	evidence := proposalEvidence()
	evidence.Release = append(evidence.Release, AgentPlace{Facts: places.PlanningPlace{ID: "p41", NameVI: "Điểm p04 Mới"}})
	out := tenPlaces()
	out.Candidates[3].Scores[0].Rationale = "Gần Điểm p04 Mới nên dễ kết hợp."
	checked := checkProposal(t, out, evidence)

	if checked.Kind != AgentProposalInvalid || !slices.Equal(checked.Reasons, []AgentProposalReason{AgentProposalUngroundedRationale}) {
		t.Errorf("kind %q with reasons %v, want invalid: the rationale names p41", checked.Kind, checked.Reasons)
	}
}
