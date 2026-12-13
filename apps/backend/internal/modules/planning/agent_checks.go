package planning

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// The codes of what the checks judge beside the Schedule Rules: the structure
// a draft write requires.
const (
	agentStopInterval ViolationCode = "stopInterval"
	agentTooManyStops ViolationCode = "tooManyStops"
)

// AgentMemberLimit is one selected participant of a group trip as a run's
// checks limit them.
type AgentMemberLimit struct {
	Ref      string
	Eligible bool
	// CapVnd is the participant's personal cap, nil for none.
	CapVnd *Vnd
}

// AgentSpendingLimits are the budget and caps a run's checks apply. They name
// participants by run-local reference only.
type AgentSpendingLimits struct {
	Mode TripMode
	// BudgetVnd is the individual or group budget, nil for none.
	BudgetVnd *Vnd
	// Members are the selected participants of a group trip.
	Members []AgentMemberLimit
}

// AgentChecks serves compute_cost and validate_plan: it gives a draft and the
// run's pinned evidence to the Schedule Rules in Agent Mode.
type AgentChecks struct {
	Catalog   AgentCatalog
	Calendars AgentCalendars
	// Limits supplies the run's budget and caps. The stage owner decides where
	// they are read from.
	Limits    func(context.Context, AgentToolScope) (AgentSpendingLimits, error)
	Forecasts ForecastSource
	Now       func() time.Time
}

type agentDraftItem struct {
	Item string   `json:"item"`
	Qty  *float64 `json:"qty"`
	For  []string `json:"for"`
}

// agentDraftStop holds numbers as floats because the schema also accepts an
// integer written with a fraction.
type agentDraftStop struct {
	Date           string           `json:"date"`
	Place          string           `json:"place"`
	Start          string           `json:"start"`
	End            string           `json:"end"`
	StartDayOffset float64          `json:"startDayOffset"`
	EndDayOffset   float64          `json:"endDayOffset"`
	Items          []agentDraftItem `json:"items"`
}

// agentPlan is a draft and the pinned release as the Schedule Rules read them.
type agentPlan struct {
	// stops are in draft order, each identified by its index in the draft.
	stops []Stop
	// itinerary holds the same stops by date, in date order.
	itinerary    []ItineraryDate
	participants []ParticipantID
	facts        ReleaseFacts
	coordinates  map[PlaceID]Coordinates
}

// ComputeCost is the AgentToolHandler of compute_cost. It reads only the
// prices of the pinned release.
func (c AgentChecks) ComputeCost(ctx context.Context, scope AgentToolScope, arguments json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
	plan, rejection, err := c.plan(ctx, scope, arguments)
	if err != nil || rejection != "" {
		return nil, rejection, err
	}
	spending := domain.CalculateSpending(domain.SpendingInput{
		Mode: domain.AgentMode, Stops: plan.stops, Participants: plan.participants, Facts: plan.facts,
	})

	type personCost struct {
		Member   ParticipantID `json:"member"`
		CostVnd  Vnd           `json:"costVnd"`
		Complete bool          `json:"complete"`
	}
	result := struct {
		PerPersonCost []personCost `json:"perPersonCost"`
		TotalVnd      Vnd          `json:"totalVnd"`
	}{make([]personCost, len(spending.Participants)), spending.TotalVnd}
	for i, person := range spending.Participants {
		result.PerPersonCost[i] = personCost{Member: person.ParticipantID, CostVnd: person.EstimateVnd, Complete: !person.Incomplete}
	}
	return agentResult(result)
}

type agentViolation struct {
	Code      ViolationCode `json:"code"`
	Date      string        `json:"date,omitempty"`
	StopIndex *int          `json:"stopIndex,omitempty"`
	Member    ParticipantID `json:"member,omitempty"`
	Item      OptionID      `json:"item,omitempty"`
}

type agentWarning struct {
	Code      WarningCode `json:"code"`
	Date      string      `json:"date,omitempty"`
	StopIndex *int        `json:"stopIndex,omitempty"`
}

// ValidatePlan is the AgentToolHandler of validate_plan. It lists the broken
// structure of the draft first, then the feasibility rules' violations and the
// spending ones.
func (c AgentChecks) ValidatePlan(ctx context.Context, scope AgentToolScope, arguments json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
	found, rejection, err := c.assess(ctx, scope, arguments)
	if err != nil || rejection != "" {
		return nil, rejection, err
	}
	return found.reply()
}

// agentAssessment is what the structure and both rule sets find for one draft.
type agentAssessment struct {
	structure  []agentViolation
	violations []Violation
	warnings   []Warning
	spending   domain.SpendingResult
}

func (a agentAssessment) valid() bool { return len(a.structure) == 0 && len(a.violations) == 0 }

// reply is the validate_plan result of an assessment.
func (a agentAssessment) reply() (json.RawMessage, AgentToolRejection, error) {
	result := struct {
		Valid      bool             `json:"valid"`
		Violations []agentViolation `json:"violations"`
		Warnings   []agentWarning   `json:"warnings"`
	}{Valid: a.valid(), Violations: a.structure, Warnings: []agentWarning{}}
	for _, v := range a.violations {
		result.Violations = append(result.Violations, agentViolationOf(v))
	}
	for _, w := range a.warnings {
		result.Warnings = append(result.Warnings, agentWarning{Code: w.Code, Date: agentDate(w.Date), StopIndex: agentStopIndex(w.StopID)})
	}
	return agentResult(result)
}

// assess checks a draft against the run's pinned evidence and limits. It
// rejects what validate_plan rejects.
func (c AgentChecks) assess(ctx context.Context, scope AgentToolScope, arguments json.RawMessage) (agentAssessment, AgentToolRejection, error) {
	var none agentAssessment
	if c.Limits == nil || c.Forecasts == nil || c.Now == nil {
		return none, "", fmt.Errorf("agent check sources: %w", errAgentToolNotConfigured)
	}
	plan, rejection, err := c.plan(ctx, scope, arguments)
	if err != nil || rejection != "" {
		return none, rejection, err
	}
	calendars, pinned, err := pinnedHolidays(ctx, c.Calendars, scope)
	if err != nil || !pinned {
		return none, unavailable(err), err
	}
	days := make([]TripDay, len(scope.Days))
	for i, day := range scope.Days {
		date, err := parseLocalDate(day.Date)
		if err != nil {
			return none, "", fmt.Errorf("trip date: %w", err)
		}
		days[i] = TripDay{Date: date, OpensAtMinute: day.OpensAtMinute, ClosesAtMinute: day.ClosesAtMinute}
	}
	limits, err := c.spendingLimits(ctx, scope)
	if err != nil {
		return none, "", err
	}
	nodes := []string{scope.StartingPlaceID}
	for _, stop := range plan.stops {
		if !slices.Contains(nodes, string(stop.PlaceID)) {
			nodes = append(nodes, string(stop.PlaceID))
		}
	}
	if plan.facts.TravelMinutes, err = c.Catalog.TravelMinutes(ctx, scope.CheckedReleaseID, nodes); err != nil {
		return none, "", fmt.Errorf("read travel legs: %w", err)
	}
	now := localInstant(c.Now())
	rain, _, err := Evaluator{Forecasts: c.Forecasts}.forecasts(ctx, plan.itinerary,
		EvidenceResult{Facts: plan.facts, Coordinates: plan.coordinates}, now)
	if err != nil {
		return none, "", err
	}
	feasibility := domain.CheckFeasibility(domain.FeasibilityInput{
		Days: days, Itinerary: plan.itinerary, StartPlaceID: PlaceID(scope.StartingPlaceID), Participants: plan.participants,
		Facts: plan.facts, HolidayCalendars: calendars, Now: now, RainPercent: rain,
	})
	spending := domain.CalculateSpending(domain.SpendingInput{
		Mode: domain.AgentMode, Stops: plan.stops, Participants: plan.participants, Facts: plan.facts, Limits: limits,
	})

	return agentAssessment{
		structure: plan.structure(), violations: slices.Concat(feasibility.Violations, spending.Violations),
		warnings: feasibility.Warnings, spending: spending,
	}, "", nil
}

// plan reads a draft against the pinned release. A selection for someone
// outside the run rejects the call.
func (c AgentChecks) plan(ctx context.Context, scope AgentToolScope, arguments json.RawMessage) (agentPlan, AgentToolRejection, error) {
	var draft struct {
		Stops []agentDraftStop `json:"stops"`
	}
	if err := json.Unmarshal(arguments, &draft); err != nil {
		return agentPlan{}, "", fmt.Errorf("decode draft: %w", err)
	}
	for _, stop := range draft.Stops {
		for _, item := range stop.Items {
			for _, ref := range item.For {
				if !slices.Contains(scope.ParticipantRefs, ref) {
					return agentPlan{}, AgentToolResourceNotAllowed, nil
				}
			}
		}
	}
	release, err := releasePlaces(ctx, c.Catalog, scope)
	if err != nil || len(release) == 0 {
		return agentPlan{}, unavailable(err), err
	}

	plan := agentPlan{
		facts:       ReleaseFacts{Places: map[PlaceID]domain.PlaceFacts{}, Options: map[OptionID]domain.OptionFacts{}},
		coordinates: map[PlaceID]Coordinates{},
	}
	used := map[string]bool{scope.StartingPlaceID: true}
	for _, stop := range draft.Stops {
		used[stop.Place] = true
	}
	for _, place := range release {
		id := PlaceID(place.Facts.ID)
		for _, option := range place.Options {
			plan.facts.Options[OptionID(option.ID)] = domain.OptionFacts{
				PlaceID: id, PriceVnd: Vnd(option.PriceVND), Effect: visitEffect(option.VisitChargeRelation),
			}
		}
		if !used[place.Facts.ID] {
			continue
		}
		facts, err := placeFacts(place.Facts)
		if err != nil {
			return agentPlan{}, "", err
		}
		plan.facts.Places[id] = facts
		plan.coordinates[id] = Coordinates{Latitude: place.Facts.Latitude, Longitude: place.Facts.Longitude}
	}
	for _, ref := range scope.ParticipantRefs {
		plan.participants = append(plan.participants, ParticipantID(ref))
	}

	byDate := map[LocalDate][]Stop{}
	var dates []LocalDate
	for i, drafted := range draft.Stops {
		date, err := parseLocalDate(drafted.Date)
		if err != nil {
			return agentPlan{}, "", fmt.Errorf("stop date: %w", err)
		}
		start, err := agentMinute(drafted.Start, drafted.StartDayOffset)
		if err != nil {
			return agentPlan{}, "", err
		}
		end, err := agentMinute(drafted.End, drafted.EndDayOffset)
		if err != nil {
			return agentPlan{}, "", err
		}
		stop := Stop{ID: StopID(strconv.Itoa(i)), PlaceID: PlaceID(drafted.Place), StartMinute: start, EndMinute: end}
		stop.Selections, stop.Quantities = agentSelections(drafted, scope.ParticipantRefs)
		plan.stops = append(plan.stops, stop)
		if _, seen := byDate[date]; !seen {
			dates = append(dates, date)
		}
		byDate[date] = append(byDate[date], stop)
	}
	slices.SortFunc(dates, func(a, b LocalDate) int { return strings.Compare(a.String(), b.String()) })
	for _, date := range dates {
		plan.itinerary = append(plan.itinerary, ItineraryDate{Date: date, Stops: byDate[date]})
	}
	return plan, "", nil
}

// agentSelections lists each traveler's options at a stop and the units of
// each. A draft names an option once for a traveler at a stop, so one named
// again has no established units.
func agentSelections(stop agentDraftStop, everyone []string) (map[ParticipantID][]OptionID, map[ParticipantID]map[OptionID]domain.Quantity) {
	chosen := map[ParticipantID][]OptionID{}
	units := map[ParticipantID]map[OptionID]domain.Quantity{}
	for _, item := range stop.Items {
		refs := item.For
		if len(refs) == 0 {
			refs = everyone
		}
		option := OptionID(item.Item)
		for _, ref := range refs {
			participant := ParticipantID(ref)
			if units[participant] == nil {
				units[participant] = map[OptionID]domain.Quantity{}
			}
			if _, repeated := units[participant][option]; repeated {
				units[participant][option] = 0
				continue
			}
			chosen[participant] = append(chosen[participant], option)
			units[participant][option] = agentUnits(item.Qty)
		}
	}
	return chosen, units
}

// agentUnits is the units of a draft item: one when it states none, and zero,
// which the rules leave unresolved, when it states no positive whole number
// they can count.
func agentUnits(qty *float64) domain.Quantity {
	switch {
	case qty == nil:
		return 1
	case *qty < 1 || *qty > float64(domain.MaxAmountVnd) || *qty != math.Trunc(*qty):
		return 0
	}
	return domain.Quantity(*qty)
}

// structure reports what a draft write would refuse and the rules do not: an
// interval that does not increase and more stops on a date than one holds.
func (p agentPlan) structure() []agentViolation {
	found := []agentViolation{}
	for _, date := range p.itinerary {
		if len(date.Stops) > MaxStopsPerDate {
			found = append(found, agentViolation{Code: agentTooManyStops, Date: date.Date.String()})
		}
		for _, stop := range date.Stops {
			if stop.EndMinute <= stop.StartMinute {
				found = append(found, agentViolation{Code: agentStopInterval, Date: date.Date.String(), StopIndex: agentStopIndex(stop.ID)})
			}
		}
	}
	return found
}

func (c AgentChecks) spendingLimits(ctx context.Context, scope AgentToolScope) (domain.SpendingLimits, error) {
	limits, err := c.Limits(ctx, scope)
	if err != nil {
		return domain.SpendingLimits{}, fmt.Errorf("read the run's limits: %w", err)
	}
	switch limits.Mode {
	case IndividualTrip:
		return domain.SpendingLimits{IndividualBudgetVnd: limits.BudgetVnd}, nil
	case GroupTrip:
		group := &domain.GroupLimits{BudgetVnd: limits.BudgetVnd}
		for _, member := range limits.Members {
			group.Members = append(group.Members, domain.MemberLimit{
				ParticipantID: ParticipantID(member.Ref), Eligible: member.Eligible, CapVnd: member.CapVnd,
			})
		}
		return domain.SpendingLimits{Group: group}, nil
	}
	return domain.SpendingLimits{}, fmt.Errorf("unknown trip mode %q", limits.Mode)
}

// agentViolationOf names a violation by date, stop index and reference.
func agentViolationOf(v Violation) agentViolation {
	return agentViolation{Code: v.Code, Date: agentDate(v.Date), StopIndex: agentStopIndex(v.StopID),
		Member: v.ParticipantID, Item: v.OptionID}
}

func agentDate(date LocalDate) string {
	if date == (LocalDate{}) {
		return ""
	}
	return date.String()
}

// agentStopIndex is the draft index a stop's identifier holds, or nil for a
// violation that names no stop.
func agentStopIndex(id StopID) *int {
	index, err := strconv.Atoi(string(id))
	if err != nil {
		return nil
	}
	return &index
}

// agentMinute counts a clock time and its day offset from the trip date's
// midnight.
func agentMinute(clock string, dayOffset float64) (int, error) {
	var hour, minute int
	if _, err := fmt.Sscanf(clock, "%d:%d", &hour, &minute); err != nil {
		return 0, fmt.Errorf("stop time: %w", err)
	}
	return int(dayOffset)*24*60 + hour*60 + minute, nil
}
