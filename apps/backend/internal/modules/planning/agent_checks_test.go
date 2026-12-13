package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

const (
	budgetForTest = Vnd(50000)
	capForTest    = Vnd(44444)
)

// checkRefs are the run-local references of the two travelers under test.
var checkRefs = []string{"traveler-1", "traveler-2"}

func checkScope() AgentToolScope {
	scope := evidenceScope()
	scope.Stage, scope.ParticipantRefs = "generation", slices.Clone(checkRefs)
	return scope
}

// The clock is 2026-12-18 10:00 local, so both trip dates are inside the
// forecast horizon. 18:00 on the first one has rain.
func checkTools() (AgentChecks, *agentForecasts, *agentCatalog) {
	_, catalog := evidenceTools()
	forecasts := &agentForecasts{rain: map[LocalHour]int{{Date: NewLocalDate(2026, time.December, 20), Hour: 18}: 80}}
	budget, cap := budgetForTest, capForTest
	return AgentChecks{Catalog: catalog, Calendars: pinnedCalendars(), Forecasts: forecasts,
		Limits: func(context.Context, AgentToolScope) (AgentSpendingLimits, error) {
			return AgentSpendingLimits{Mode: GroupTrip, BudgetVnd: &budget, Members: []AgentMemberLimit{
				{Ref: "traveler-1", Eligible: true, CapVnd: &cap}, {Ref: "traveler-2", Eligible: true},
			}}, nil
		},
		Now: func() time.Time { return time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC) },
	}, forecasts, catalog
}

func stopJSON(date, place, start, end, items string) string {
	return fmt.Sprintf(`{"date":%q,"place":%q,"start":%q,"end":%q,"items":[%s]}`, date, place, start, end, items)
}

func draftJSON(stops ...string) string { return `{"stops":[` + strings.Join(stops, ",") + `]}` }

// overspent starts before the window, walks outdoors in rain and costs more
// than the budget and the cap.
func overspent() string {
	return draftJSON(
		stopJSON("2026-12-20", "p1", "07:00", "07:30", `{"item":"p1-t"},{"item":"p1-d","for":["traveler-1"]}`),
		stopJSON("2026-12-20", "p3", "18:00", "19:00", `{"item":"p3-d","for":["traveler-2"]}`),
	)
}

type costed struct {
	PerPersonCost []struct {
		Member   string
		CostVnd  int64
		Complete bool
	}
	TotalVnd int64
}

func (c costed) String() string {
	out := make([]string, len(c.PerPersonCost))
	for i, person := range c.PerPersonCost {
		out[i] = fmt.Sprintf("%s=%d/%t", person.Member, person.CostVnd, person.Complete)
	}
	return fmt.Sprintf("%s total %d", strings.Join(out, " "), c.TotalVnd)
}

type finding struct {
	Code      string
	Date      string
	StopIndex *int
	Member    string
	Item      string
}

func (f finding) String() string {
	stop := ""
	if f.StopIndex != nil {
		stop = strconv.Itoa(*f.StopIndex)
	}
	return strings.Join([]string{f.Code, f.Date, stop, f.Member, f.Item}, "|")
}

type checked struct {
	Valid      bool
	Violations []finding
	Warnings   []finding
}

func rendered(findings []finding) []string {
	out := []string{}
	for _, f := range findings {
		out = append(out, f.String())
	}
	return out
}

func cost(t *testing.T, tools AgentChecks, draft string) costed {
	t.Helper()
	var out costed
	if err := json.Unmarshal([]byte(answered(t, tools.ComputeCost, checkScope(), "compute_cost", draft)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func validate(t *testing.T, tools AgentChecks, draft string) checked {
	t.Helper()
	var out checked
	if err := json.Unmarshal([]byte(answered(t, tools.ValidatePlan, checkScope(), "validate_plan", draft)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// rulesOnOverspent gives the Schedule Rules the draft of overspent and its
// evidence directly.
func rulesOnOverspent() (domain.FeasibilityResult, domain.SpendingResult) {
	sunday, monday := NewLocalDate(2026, time.December, 20), NewLocalDate(2026, time.December, 21)
	week := func(opens, closes int) map[time.Weekday][]domain.OpeningPeriod {
		out := map[time.Weekday][]domain.OpeningPeriod{}
		for day := time.Sunday; day <= time.Saturday; day++ {
			out[day] = []domain.OpeningPeriod{{OpensAtMinute: opens, ClosesAtMinute: closes}}
		}
		return out
	}
	free, budget, cap := Vnd(0), budgetForTest, capForTest
	facts := ReleaseFacts{
		Places: map[PlaceID]domain.PlaceFacts{
			"p9": {},
			"p1": {WeeklyPeriods: week(480, 1020), HolidayHours: map[LocalDate][]domain.OpeningPeriod{monday: {}}},
			"p3": {Outdoor: true, WeeklyPeriods: week(1080, 1560), DefaultVisitChargeVnd: &free},
		},
		Options: map[OptionID]domain.OptionFacts{
			"p1-t": {PlaceID: "p1", PriceVnd: 40000, Effect: domain.VisitEffectCoversVisit},
			"p1-d": {PlaceID: "p1", PriceVnd: 20000, Effect: domain.VisitEffectAddOn},
			"p3-d": {PlaceID: "p3", PriceVnd: 30000, Effect: domain.VisitEffectAddOn},
		},
		TravelMinutes: map[Leg]int{{From: "p9", To: "p1"}: 12, {From: "p1", To: "p9"}: 15, {From: "p1", To: "p3"}: 0},
	}
	participants := []ParticipantID{"traveler-1", "traveler-2"}
	stops := []Stop{
		{ID: "0", PlaceID: "p1", StartMinute: 420, EndMinute: 450, Selections: map[ParticipantID][]OptionID{
			"traveler-1": {"p1-t", "p1-d"}, "traveler-2": {"p1-t"}}},
		{ID: "1", PlaceID: "p3", StartMinute: 1080, EndMinute: 1140, Selections: map[ParticipantID][]OptionID{
			"traveler-2": {"p3-d"}}},
	}
	feasibility := domain.CheckFeasibility(domain.FeasibilityInput{
		Days:      []TripDay{{Date: sunday, OpensAtMinute: 480, ClosesAtMinute: 1320}, {Date: monday, OpensAtMinute: 480, ClosesAtMinute: 1560}},
		Itinerary: []ItineraryDate{{Date: sunday, Stops: stops}}, StartPlaceID: "p9", Participants: participants, Facts: facts,
		HolidayCalendars: []HolidayCalendar{{Version: "VN-2026-r1", CoversFrom: NewLocalDate(2026, time.January, 1),
			CoversTo: NewLocalDate(2026, time.December, 31), Holidays: []LocalDate{monday}}},
		Now:         domain.LocalInstant{Date: NewLocalDate(2026, time.December, 18), Minute: 600},
		RainPercent: map[domain.ForecastHour]int{{PlaceID: "p3", Date: sunday, Hour: 18}: 80},
	})
	spending := domain.CalculateSpending(domain.SpendingInput{Mode: domain.AgentMode, Stops: stops, Participants: participants, Facts: facts,
		Limits: domain.SpendingLimits{Group: &domain.GroupLimits{BudgetVnd: &budget, Members: []domain.MemberLimit{
			{ParticipantID: "traveler-1", Eligible: true, CapVnd: &cap}, {ParticipantID: "traveler-2", Eligible: true}}}}})
	return feasibility, spending
}

// FEAT-006-T03.5-AC-01: validate_plan reports what the Schedule Rules report
// for the same draft and evidence, in their order.
func TestValidatePlanMatchesTheScheduleRules(t *testing.T) {
	tools, _, catalog := checkTools()
	got := validate(t, tools, overspent())

	feasibility, spending := rulesOnOverspent()
	want := []string{}
	for _, v := range slices.Concat(feasibility.Violations, spending.Violations) {
		date := ""
		if v.Date != (LocalDate{}) {
			date = v.Date.String()
		}
		want = append(want, strings.Join([]string{string(v.Code), date, string(v.StopID), string(v.ParticipantID), string(v.OptionID)}, "|"))
	}
	if !slices.Equal(rendered(got.Violations), want) || got.Valid {
		t.Errorf("valid = %t, violations =\n%q\nwant\n%q", got.Valid, rendered(got.Violations), want)
	}
	// The expectation must hold something, or the comparison proves nothing.
	for _, code := range []string{"outsideDailyWindow", "openingPeriod", "rain", "agentSelectionRequired", "groupBudgetExceeded", "participantCapExceeded"} {
		if !slices.ContainsFunc(want, func(v string) bool { return strings.HasPrefix(v, code+"|") }) {
			t.Errorf("the rules report no %s: %q", code, want)
		}
	}
	if len(got.Warnings) != len(feasibility.Warnings) {
		t.Errorf("warnings = %q, want %v", rendered(got.Warnings), feasibility.Warnings)
	}
	if !slices.Equal(slices.Compact(catalog.releases), []string{"release-1"}) {
		t.Errorf("releases read = %v", catalog.releases)
	}
}

// FEAT-006-T03.5-AC-01: compute_cost reports the shared rules' spending.
func TestComputeCostMatchesTheScheduleRules(t *testing.T) {
	tools, _, _ := checkTools()
	got := cost(t, tools, overspent())

	_, spending := rulesOnOverspent()
	want := costed{TotalVnd: int64(spending.TotalVnd)}
	for _, p := range spending.Participants {
		want.PerPersonCost = append(want.PerPersonCost, struct {
			Member   string
			CostVnd  int64
			Complete bool
		}{string(p.ParticipantID), int64(p.EstimateVnd), !p.Incomplete})
	}
	if got.String() != want.String() || got.String() != "traveler-1=60000/false traveler-2=70000/true total 130000" {
		t.Errorf("cost = %s, want %s", got, want)
	}
}

// FEAT-006-T03.5-AC-01: a draft the rules accept is valid, and a missing
// forecast is only a warning.
func TestValidatePlanAcceptsAPlanWithinTheRules(t *testing.T) {
	tools, forecasts, _ := checkTools()
	forecasts.rain = nil
	tools.Limits = func(context.Context, AgentToolScope) (AgentSpendingLimits, error) {
		budget := Vnd(1000000)
		return AgentSpendingLimits{Mode: IndividualTrip, BudgetVnd: &budget}, nil
	}
	draft := draftJSON(
		stopJSON("2026-12-20", "p1", "09:00", "10:00", `{"item":"p1-t","qty":1}`),
		stopJSON("2026-12-20", "p3", "18:00", "19:00", `{"item":"p3-f"}`),
	)
	got := validate(t, tools, draft)
	if !got.Valid || len(got.Violations) != 0 ||
		!slices.Equal(rendered(got.Warnings), []string{"forecastUnavailable|2026-12-20|1||"}) {
		t.Errorf("valid = %t, violations = %q, warnings = %q", got.Valid, rendered(got.Violations), rendered(got.Warnings))
	}
	if total := cost(t, tools, draft); total.String() != "traveler-1=40000/true traveler-2=40000/true total 80000" {
		t.Errorf("cost = %s", total)
	}
}

// FEAT-006-T03.5-AC-01: day offsets place a stop on the next civil date.
func TestValidatePlanReadsDayOffsets(t *testing.T) {
	tools, forecasts, _ := checkTools()
	forecasts.rain = nil
	tools.Limits = func(context.Context, AgentToolScope) (AgentSpendingLimits, error) {
		return AgentSpendingLimits{Mode: IndividualTrip}, nil
	}
	night := `{"date":"2026-12-21","place":"p3","start":"00:30","end":"01:30","startDayOffset":1,"endDayOffset":1,"items":[{"item":"p3-f"}]}`
	if got := validate(t, tools, draftJSON(night)); !got.Valid {
		t.Errorf("violations = %q", rendered(got.Violations))
	}
	sameDay := stopJSON("2026-12-21", "p3", "00:30", "01:30", `{"item":"p3-f"}`)
	got := validate(t, tools, draftJSON(sameDay))
	if !slices.Contains(rendered(got.Violations), "outsideDailyWindow|2026-12-21|0||") {
		t.Errorf("without offsets = %q", rendered(got.Violations))
	}
}

// noLimits is an individual trip without a budget.
func noLimits(context.Context, AgentToolScope) (AgentSpendingLimits, error) {
	return AgentSpendingLimits{Mode: IndividualTrip}, nil
}

// FEAT-006-T05.2-AC-01: both checks count the units of a checked selection,
// called directly or through the gateway.
func TestChecksCountCheckedQuantities(t *testing.T) {
	tools, _, catalog := checkTools()
	tools.Limits = noLimits
	catalog.places = append(catalog.places, AgentPlace{
		Facts: places.PlanningPlace{ID: "p10", NameVI: "Name p10", WeeklyHours: weekly(480, 1020), DefaultVisitChargeVND: charge(70000)},
		Type:  "museum", District: "d1", PriceLevel: 2,
		Options: []places.PlanningOption{option("p10-a", 15000, places.AddOn), option("p10-t", 70000, places.CoversVisit)},
	})
	draft := draftJSON(stopJSON("2026-12-20", "p10", "09:00", "10:00",
		`{"item":"p10-t"},{"item":"p10-a","qty":2,"for":["traveler-1"]}`))
	const want = "traveler-1=100000/true traveler-2=70000/true total 170000"

	if got := cost(t, tools, draft); got.String() != want {
		t.Errorf("cost = %s, want %s", got, want)
	}
	if got := validate(t, tools, draft); !got.Valid || len(got.Violations) != 0 {
		t.Errorf("valid = %t, violations = %q", got.Valid, rendered(got.Violations))
	}

	store := newGatewayStore("generation", 0)
	store.input.ParticipantRefs = slices.Clone(checkRefs)
	store.input.Days = checkScope().Days
	gateway := AgentToolGateway{Window: time.Second, Handlers: map[string]AgentToolHandler{"compute_cost": tools.ComputeCost}}
	var reply AgentToolReply
	var failure error
	inStage(t, store, nil, func(ctx context.Context, stage AgentStage) {
		reply, failure = gateway.RunCheck(ctx, stage, "compute_cost", json.RawMessage(draft))
	})
	var charged costed
	if failure != nil || reply.Rejection != "" || json.Unmarshal(reply.Content, &charged) != nil || charged.String() != want {
		t.Errorf("gateway reply = %s, %q, %v; want %s", reply.Content, reply.Rejection, failure, want)
	}
}

// FEAT-006-T05.2-AC-02: the checks apply the Agent Mode rules, so the listed
// price is never charged and missing evidence is the shared calculator's codes.
func TestChecksReportAgentModeViolations(t *testing.T) {
	tools, _, _ := checkTools()
	tools.Limits = noLimits
	draft := draftJSON(stopJSON("2026-12-20", "p2", "09:00", "10:00", `{"item":"p2-d","for":["traveler-1"]}`))

	listed := Vnd(60000)
	shared := domain.CalculateSpending(domain.SpendingInput{
		Mode: domain.AgentMode, Participants: []ParticipantID{"traveler-1", "traveler-2"},
		Stops: []Stop{{ID: "0", PlaceID: "p2", Selections: map[ParticipantID][]OptionID{"traveler-1": {"p2-d"}}}},
		Facts: ReleaseFacts{
			Places:  map[PlaceID]domain.PlaceFacts{"p2": {DefaultVisitChargeVnd: &listed}},
			Options: map[OptionID]domain.OptionFacts{"p2-d": {PlaceID: "p2", PriceVnd: 20000, Effect: domain.VisitEffectAddOn}},
		},
	})
	want := []string{}
	for _, v := range shared.Violations {
		want = append(want, strings.Join([]string{string(v.Code), "", string(v.StopID), string(v.ParticipantID), string(v.OptionID)}, "|"))
	}

	got := validate(t, tools, draft)
	if got.Valid || !slices.Equal(rendered(got.Violations), want) {
		t.Errorf("valid = %t, violations =\n%q\nwant\n%q", got.Valid, rendered(got.Violations), want)
	}
	for _, code := range []string{"agentSelectionRequired||0|traveler-2|", "agentAdmissionRequired||0|traveler-1|"} {
		if !slices.Contains(rendered(got.Violations), code) {
			t.Errorf("violations = %q, want %s", rendered(got.Violations), code)
		}
	}
	if total := cost(t, tools, draft); total.String() != "traveler-1=0/false traveler-2=0/false total 0" {
		t.Errorf("cost = %s", total)
	}
}

// FEAT-006-T05.2-AC-02: units the rules cannot establish leave the option
// unresolved. A draft naming an option again is never priced as one unit.
func TestChecksLeaveUnestablishedUnitsUnresolved(t *testing.T) {
	tools, _, _ := checkTools()
	tools.Limits = noLimits
	// The rain hour is 18:00, so the second stop starts after it.
	second := stopJSON("2026-12-20", "p3", "19:00", "20:00", `{"item":"p3-f"}`)
	units := func(qty string) string {
		return `{"item":"p1-t"},{"item":"p1-d","qty":` + qty + `,"for":["traveler-1"]}`
	}
	for name, items := range map[string]string{
		"more than an amount holds": units("9007199254740991"),
		"more than a unit count":    units("1e19"),
		"a fraction of a unit":      units("1.5"),
		"no units":                  units("0"),
		"an option twice":           `{"item":"p1-t"},{"item":"p1-d","for":["traveler-1"]},{"item":"p1-d","qty":1,"for":["traveler-1"]}`,
		"an option three times": `{"item":"p1-t"},{"item":"p1-d","for":["traveler-1"]},` +
			`{"item":"p1-d","qty":1,"for":["traveler-1"]},{"item":"p1-d","qty":2,"for":["traveler-1"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			draft := draftJSON(stopJSON("2026-12-20", "p1", "09:00", "10:00", items), second)
			if got := cost(t, tools, draft); got.String() != "traveler-1=0/false traveler-2=40000/true total 40000" {
				t.Errorf("cost = %s", got)
			}
			got := validate(t, tools, draft)
			if got.Valid || !slices.Equal(rendered(got.Violations), []string{"optionUnresolved||0|traveler-1|p1-d"}) {
				t.Errorf("valid = %t, violations = %q", got.Valid, rendered(got.Violations))
			}
		})
	}
}

// FEAT-006-T03.5-AC-03: a selection names only travelers of the run.
func TestChecksRejectAnUnknownTraveler(t *testing.T) {
	tools, _, _ := checkTools()
	draft := draftJSON(stopJSON("2026-12-20", "p1", "09:00", "10:00", `{"item":"p1-t","for":["traveler-9"]}`))
	refused(t, tools.ComputeCost, checkScope(), draft, AgentToolResourceNotAllowed)
	refused(t, tools.ValidatePlan, checkScope(), draft, AgentToolResourceNotAllowed)
}

// FEAT-006-T03.5-AC-01: a draft that no draft write would take is not valid.
func TestValidatePlanHoldsTheStructureOfADraft(t *testing.T) {
	tools, _, _ := checkTools()
	stops := func(count int) string {
		out := make([]string, count)
		for i := range out {
			out[i] = stopJSON("2026-12-20", "p1", fmt.Sprintf("%02d:00", 9+i/2), fmt.Sprintf("%02d:20", 9+i/2), `{"item":"p1-t"}`)
		}
		return draftJSON(out...)
	}
	has := func(draft, want string) bool {
		return slices.Contains(rendered(validate(t, tools, draft).Violations), want)
	}
	for _, end := range []string{"09:00", "08:30"} {
		if !has(draftJSON(stopJSON("2026-12-20", "p1", "09:00", end, `{"item":"p1-t"}`)), "stopInterval|2026-12-20|0||") {
			t.Errorf("an end at %s passes", end)
		}
	}
	if !has(stops(13), "tooManyStops|2026-12-20|||") {
		t.Error("thirteen stops on a date pass")
	}
	if has(stops(12), "tooManyStops|2026-12-20|||") {
		t.Error("twelve stops on a date are refused")
	}
}

// FEAT-006-T03.5-AC-01: references outside the release are violations, not
// rejections, so a repair can see them.
func TestValidatePlanReportsReferencesOutsideTheRelease(t *testing.T) {
	tools, _, _ := checkTools()
	got := validate(t, tools, draftJSON(stopJSON("2026-12-20", "p8", "09:00", "10:00", `{"item":"nope","for":["traveler-1"]}`)))
	for _, want := range []string{"placeNotInRelease|2026-12-20|0||", "optionNotInRelease|2026-12-20|0|traveler-1|nope"} {
		if !slices.Contains(rendered(got.Violations), want) {
			t.Errorf("violations = %q, want %s", rendered(got.Violations), want)
		}
	}
	if empty := validate(t, tools, `{"stops":[]}`); empty.Valid || !slices.Contains(rendered(empty.Violations), "scheduleEmpty||||") {
		t.Errorf("an empty draft = %q", rendered(empty.Violations))
	}
}

// FEAT-006-T03.5-AC-03: results name travelers by reference and report budget
// fit without any cap or budget value.
func TestCheckResultsCarryNoLimitValues(t *testing.T) {
	tools, _, _ := checkTools()
	for _, content := range []string{
		answered(t, tools.ComputeCost, checkScope(), "compute_cost", overspent()),
		answered(t, tools.ValidatePlan, checkScope(), "validate_plan", overspent()),
	} {
		for _, private := range []string{strconv.Itoa(int(capForTest)), strconv.Itoa(int(budgetForTest)), "accountId", "cap\""} {
			if strings.Contains(content, private) {
				t.Errorf("the result carries %q: %s", private, content)
			}
		}
	}
}

// FEAT-006-T03.5-AC-01: cost needs only the pinned prices.
func TestComputeCostReadsOnlyTheRelease(t *testing.T) {
	tools, forecasts, _ := checkTools()
	tools.Calendars, tools.Limits = nil, nil
	if got := cost(t, tools, overspent()); got.TotalVnd != 130000 || forecasts.calls != 0 {
		t.Errorf("cost = %s after %d forecasts", got, forecasts.calls)
	}
}

// FEAT-006-T03.5-AC-01: unreadable pinned evidence makes a check unavailable,
// and a failed read or an ended context is an error.
func TestChecksReportUnavailableEvidence(t *testing.T) {
	tools, _, catalog := checkTools()
	gone := checkScope()
	gone.CheckedReleaseID = "retired"
	refused(t, tools.ComputeCost, gone, overspent(), AgentToolEvidenceUnavailable)
	refused(t, tools.ValidatePlan, gone, overspent(), AgentToolEvidenceUnavailable)
	uncovered := checkScope()
	uncovered.CalendarPins[0].ReleaseID = "gone"
	refused(t, tools.ValidatePlan, uncovered, overspent(), AgentToolEvidenceUnavailable)

	failed := func(name string, ctx context.Context, handler AgentToolHandler) {
		t.Helper()
		content, rejection, err := handler(ctx, checkScope(), json.RawMessage(overspent()))
		if err == nil || content != nil || rejection != "" {
			t.Errorf("%s = %s, %q, %v", name, content, rejection, err)
		}
	}
	limits := tools
	limits.Limits = func(context.Context, AgentToolScope) (AgentSpendingLimits, error) {
		return AgentSpendingLimits{}, errors.New("no limits")
	}
	failed("failed limits", t.Context(), limits.ValidatePlan)
	unknown := tools
	unknown.Limits = func(context.Context, AgentToolScope) (AgentSpendingLimits, error) { return AgentSpendingLimits{}, nil }
	failed("limits without a mode", t.Context(), unknown.ValidatePlan)
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	failed("ended context", ended, tools.ValidatePlan)
	catalog.err = errors.New("store failed")
	failed("failed catalog for cost", t.Context(), tools.ComputeCost)
	failed("failed catalog for validation", t.Context(), tools.ValidatePlan)
}

// FEAT-006-T03.5-AC-02: the backend's calls are charged as the two mandatory
// checks, and the model's calls use the same handlers and the same allowance.
func TestMandatoryChecksAndModelCallsShareTheGateway(t *testing.T) {
	tools, forecasts, catalog := checkTools()
	store := newGatewayStore("generation", 0)
	store.input.ParticipantRefs = slices.Clone(checkRefs)
	store.input.Days = checkScope().Days
	gateway := AgentToolGateway{Window: time.Second, Handlers: map[string]AgentToolHandler{
		"compute_cost": tools.ComputeCost, "validate_plan": tools.ValidatePlan,
	}}
	draft := json.RawMessage(overspent())
	var backend, model, totals []AgentToolReply
	var failures []error
	reads := 0
	inStage(t, store, nil, func(ctx context.Context, stage AgentStage) {
		for _, name := range []string{"compute_cost", "validate_plan"} {
			reply, err := gateway.RunCheck(ctx, stage, name, draft)
			backend, failures = append(backend, reply), append(failures, err)
		}
		var err error
		model, err = gateway.RunRound(ctx, stage, true, []AgentToolCall{
			{Ref: "c1", Name: "compute_cost", Arguments: draft}, {Ref: "c2", Name: "validate_plan", Arguments: draft},
		})
		failures = append(failures, err)
		reads = len(catalog.releases) + forecasts.calls
		totals, err = gateway.RunRound(ctx, stage, true, []AgentToolCall{
			{Ref: "c3", Name: "compute_cost", Arguments: json.RawMessage(`{"stops":[],"totalVnd":1}`)},
		})
		failures = append(failures, err)
	})
	if err := errors.Join(failures...); err != nil {
		t.Fatal(err)
	}
	if len(model) != 2 || len(backend) != 2 || string(model[0].Content) != string(backend[0].Content) ||
		string(model[1].Content) != string(backend[1].Content) || backend[0].Rejection != "" {
		t.Fatalf("backend = %s, model = %s", backend, model)
	}
	operations := []AgentOperation{AgentCostCheck, AgentValidationCheck, AgentOptionalToolBatch, AgentOptionalToolBatch}
	for i, request := range store.requests {
		if i >= len(operations) || request.Operation != operations[i] {
			t.Fatalf("requests = %+v", store.requests)
		}
	}
	var origins []string
	for _, settlement := range store.settlements {
		for _, evidence := range settlement.Evidence {
			origins = append(origins, evidence.Origin)
		}
	}
	if !slices.Equal(origins, []string{"backend", "backend", "model", "model", "model"}) || store.input.Usage.ToolAttempts != 5 {
		t.Errorf("origins = %v after %d attempts", origins, store.input.Usage.ToolAttempts)
	}
	// A model's own total is not an argument, so nothing reads evidence for it.
	if totals[0].Rejection != AgentToolInvalidArguments || len(catalog.releases)+forecasts.calls != reads {
		t.Errorf("a supplied total = %s", totals[0].Content)
	}
}

// FEAT-006-T03.5-AC-01: travel time, pinned holidays, the individual budget and
// current eligibility all reach the rules.
func TestValidatePlanGivesTheRulesEveryInput(t *testing.T) {
	tools, _, _ := checkTools()
	budget := budgetForTest
	tools.Limits = func(context.Context, AgentToolScope) (AgentSpendingLimits, error) {
		return AgentSpendingLimits{Mode: IndividualTrip, BudgetVnd: &budget}, nil
	}
	got := validate(t, tools, draftJSON(
		stopJSON("2026-12-20", "p1", "08:05", "08:30", `{"item":"p1-t"}`),
		stopJSON("2026-12-21", "p1", "09:00", "10:00", `{"item":"p1-t"}`),
	))
	for _, want := range []string{"travelGap|2026-12-20|0||", "holidayClosure|2026-12-21|1||", "individualBudgetExceeded|||traveler-1|"} {
		if !slices.Contains(rendered(got.Violations), want) {
			t.Errorf("violations = %q, want %s", rendered(got.Violations), want)
		}
	}
	tools.Limits = func(context.Context, AgentToolScope) (AgentSpendingLimits, error) {
		return AgentSpendingLimits{Mode: GroupTrip, Members: []AgentMemberLimit{
			{Ref: "traveler-1", Eligible: true}, {Ref: "traveler-2"},
		}}, nil
	}
	got = validate(t, tools, draftJSON(stopJSON("2026-12-20", "p1", "09:00", "10:00", `{"item":"p1-t"}`)))
	if !slices.Equal(rendered(got.Violations), []string{"participantIneligible|||traveler-2|"}) {
		t.Errorf("violations = %q", rendered(got.Violations))
	}
}
