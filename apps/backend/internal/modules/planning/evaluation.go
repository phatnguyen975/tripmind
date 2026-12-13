package planning

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// TripMode is the kind of trip a draft belongs to.
type TripMode string

const (
	// IndividualTrip is a trip of one creator with an individual budget.
	IndividualTrip TripMode = "individual"
	// GroupTrip is a trip of a travel group, limited by the group's budget and
	// its members' personal caps.
	GroupTrip TripMode = "group"
)

// Actor is the authenticated account on whose behalf a group is read. The
// group operation authorizes it exactly as it does for the group view, so the
// caller passes the account's role and status as it holds them.
type Actor struct {
	AccountID string
	Role      string
	Status    string
}

// GroupMember is one member of a group as planning sees them.
type GroupMember struct {
	AccountID   string
	DisplayName string
	// Eligible reports whether the account is currently an active member.
	Eligible bool
	// PersonalCapVnd is nil when the member has no cap or is not eligible.
	PersonalCapVnd *int64
}

// GroupInputs are the group facts read at each evaluation.
type GroupInputs struct {
	// GroupBudgetVnd is nil when the group has no budget.
	GroupBudgetVnd *int64
	Members        []GroupMember
}

// GroupInputsSource reads the current budget, membership, eligibility and
// personal caps of a group for one of its members. It is bound to
// groups.GroupPlanning, the only source of group data, and it is read at every
// evaluation: nothing is cached.
type GroupInputsSource interface {
	Read(ctx context.Context, actor Actor, groupID string) (GroupInputs, error)
}

// LocalHour is one clock hour on a civil date.
type LocalHour struct {
	Date LocalDate
	// Hour is the clock hour that starts the hour, from 0 to 23.
	Hour int
}

// CellForecast is the hourly rain forecast of one 0.1° cell.
type CellForecast struct {
	Provider                              string
	RequestedLatitude, RequestedLongitude float64
	GridLatitude, GridLongitude           float64
	RetrievedAt                           time.Time
	// RainPercent is the rain probability of each hour the provider has a
	// value for. A missing hour has no entry.
	RainPercent map[LocalHour]int
}

// ForecastSource retrieves the forecast of the cell that contains a
// coordinate. A failure means there is no forecast for that cell. It must be
// safe for concurrent use.
type ForecastSource interface {
	Forecast(ctx context.Context, latitude, longitude float64) (CellForecast, error)
}

// Evaluator evaluates a draft against the current evidence in process. It is
// not wired to a route; the planning operations that expose it do that.
type Evaluator struct {
	Evidence  Evidence
	Groups    GroupInputsSource
	Forecasts ForecastSource
	// Now supplies the evaluation instant. The forecast horizon starts there.
	Now func() time.Time
}

// EvaluationRequest holds the trip inputs, the draft and the message language.
type EvaluationRequest struct {
	Mode TripMode
	// PlanningMode is ManualMode or AgentMode, which selects the spending
	// rules. Empty means ManualMode.
	PlanningMode string
	// Days are the trip dates with their daily windows.
	Days         []TripDay
	StartPlaceID PlaceID
	// Participants are the selected participant IDs in display order. An
	// individual trip has one: the creator.
	Participants []ParticipantID
	// IndividualBudgetVnd is the budget of an individual trip, nil for none. A
	// group trip never supplies one.
	IndividualBudgetVnd *Vnd
	// CreatorDisplayName names the creator of an individual trip.
	CreatorDisplayName string
	// GroupID and Actor identify the group of a group trip and the member
	// whose view of it planning reads.
	GroupID string
	Actor   Actor
	// Itinerary is the draft, in date order.
	Itinerary []ItineraryDate
	Language  Language
}

// BudgetKind is the kind of the applicable budget.
type BudgetKind string

const (
	// IndividualBudget is the budget of an individual trip.
	IndividualBudget BudgetKind = "individual"
	// GroupBudget is the current budget of a group.
	GroupBudget BudgetKind = "group"
)

// Budget is the applicable budget.
type Budget struct {
	Kind      BudgetKind
	AmountVnd Vnd
}

// ParticipantEstimate is one participant's estimate.
type ParticipantEstimate struct {
	ParticipantID ParticipantID
	DisplayName   string
	EstimateVnd   Vnd
	// Complete is false when at least one of the participant's costs cannot be
	// established.
	Complete bool
	// ExceedsApplicableCap never carries the cap, the excess or its holder.
	ExceedsApplicableCap bool
}

// ExplainedViolation is a violation with its message in the requested
// language.
type ExplainedViolation struct {
	Violation
	Message string
}

// ExplainedWarning is a warning with its message in the requested language.
type ExplainedWarning struct {
	Warning
	Message string
}

// ForecastHourEvidence is one clock hour a stop read and its probability.
type ForecastHourEvidence struct {
	Date LocalDate
	Hour int
	// RainPercent is nil for a missing hour.
	RainPercent *int
}

// ForecastEvidence records what the forecast said for one place.
type ForecastEvidence struct {
	PlaceID PlaceID
	// Available is false when the forecast could not be retrieved.
	Available                             bool
	Provider                              string
	RequestedLatitude, RequestedLongitude float64
	GridLatitude, GridLongitude           float64
	RetrievedAt                           time.Time
	// Hours are the hours the place's stops read, with missing hours marked.
	Hours []ForecastHourEvidence
}

// EvaluationResult is the backend's calculation for one draft.
type EvaluationResult struct {
	EvaluatedAt    time.Time
	ReleaseVersion string
	// Budget is nil when no budget applies.
	Budget       *Budget
	Participants []ParticipantEstimate
	// Stops are the costs per stop and participant in draft order.
	Stops    []StopSpending
	TotalVnd Vnd
	// Violations follow the feasibility rules, then the spending and limit
	// rules, each in its approved order.
	Violations []ExplainedViolation
	Warnings   []ExplainedWarning
	// Saveable is true when there is no violation.
	Saveable       bool
	EstimateDigest string
	// HolidayCalendars is the calendar release used for each covered civil
	// date on which a stop occurs.
	HolidayCalendars []CalendarUse
	// Forecasts is the forecast evidence read, one entry per place.
	Forecasts []ForecastEvidence
	// overflows are the selected options whose amounts cannot be represented.
	// A draft write refuses them.
	overflows []domain.Overflow
}

// localZone is Ho Chi Minh City time, UTC+7 all year. It is built from its
// offset, so no time zone database is loaded.
var localZone = time.FixedZone("ICT", 7*60*60)

// Evaluate evaluates the draft against the active checked release, the holiday
// calendars, the forecast and the group's limits as they are now. It resolves
// the evidence, reads the group at this evaluation, requests forecasts only
// for the cells of in-release outdoor stops inside the forecast horizon, and
// calls the spending and feasibility rules. A forecast that cannot be
// retrieved becomes forecastUnavailable warnings, not an error, but a context
// that ends during retrieval is returned as its error. With no active release
// it returns ErrReleaseUnavailable.
func (e Evaluator) Evaluate(ctx context.Context, request EvaluationRequest) (EvaluationResult, error) {
	result, _, err := e.evaluate(ctx, request)
	return result, err
}

// evaluate is Evaluate that also returns the evidence it read, so the caller
// can name the draft's places and options from the same release.
func (e Evaluator) evaluate(ctx context.Context, request EvaluationRequest) (EvaluationResult, EvidenceResult, error) {
	if e.Groups == nil || e.Forecasts == nil || e.Now == nil {
		return EvaluationResult{}, EvidenceResult{}, errors.New("planning evaluator sources are not configured")
	}
	now := e.Now()
	instant := localInstant(now)
	evidence, err := e.Evidence.Resolve(ctx, EvidenceRequest{Days: request.Days, Itinerary: request.Itinerary, StartPlaceID: request.StartPlaceID})
	if err != nil {
		return EvaluationResult{}, EvidenceResult{}, err
	}
	trip, err := e.tripLimits(ctx, request)
	if err != nil {
		return EvaluationResult{}, EvidenceResult{}, err
	}
	rain, forecasts, err := e.forecasts(ctx, request.Itinerary, evidence, instant)
	if err != nil {
		return EvaluationResult{}, EvidenceResult{}, err
	}

	feasibility := domain.CheckFeasibility(domain.FeasibilityInput{
		Days: request.Days, Itinerary: request.Itinerary, StartPlaceID: request.StartPlaceID, Participants: request.Participants,
		Facts: evidence.Facts, HolidayCalendars: evidence.Calendars, Now: instant, RainPercent: rain,
	})
	var stops []Stop
	for _, date := range request.Itinerary {
		stops = append(stops, date.Stops...)
	}
	rules := domain.ManualMode
	if request.PlanningMode == AgentMode {
		rules = domain.AgentMode
	}
	spending := domain.CalculateSpending(domain.SpendingInput{
		Mode: rules, Stops: stops, Participants: request.Participants, Facts: evidence.Facts, Limits: trip.limits,
	})

	messages := Messages{Language: request.Language, Names: messageNames(request.Itinerary, evidence)}
	result := EvaluationResult{
		EvaluatedAt:      now.UTC(),
		ReleaseVersion:   evidence.ReleaseVersion,
		Budget:           trip.budget,
		Stops:            spending.Stops,
		TotalVnd:         spending.TotalVnd,
		EstimateDigest:   domain.EstimateDigest(spending),
		HolidayCalendars: feasibility.HolidayCalendars,
		Forecasts:        forecasts,
		overflows:        spending.Overflows,
	}
	for _, p := range spending.Participants {
		name, known := trip.names[p.ParticipantID]
		if !known {
			name = string(p.ParticipantID)
		}
		result.Participants = append(result.Participants, ParticipantEstimate{
			ParticipantID: p.ParticipantID, DisplayName: name, EstimateVnd: p.EstimateVnd,
			Complete: !p.Incomplete, ExceedsApplicableCap: p.ExceedsCap,
		})
	}
	for _, v := range slices.Concat(feasibility.Violations, spending.Violations) {
		result.Violations = append(result.Violations, ExplainedViolation{Violation: v, Message: messages.Violation(v)})
	}
	for _, w := range feasibility.Warnings {
		result.Warnings = append(result.Warnings, ExplainedWarning{Warning: w, Message: messages.Warning(w)})
	}
	result.Saveable = len(result.Violations) == 0
	return result, evidence, nil
}

// localInstant is the local civil date and minute of an instant.
func localInstant(now time.Time) domain.LocalInstant {
	local := now.In(localZone)
	return domain.LocalInstant{
		Date:   NewLocalDate(local.Year(), local.Month(), local.Day()),
		Minute: local.Hour()*60 + local.Minute(),
	}
}

// tripLimits are the budget, caps and names that apply to a trip.
type tripLimits struct {
	limits domain.SpendingLimits
	budget *Budget
	names  map[ParticipantID]string
}

// tripLimits reads what limits the trip: the creator's budget for an
// individual trip, and for a group trip the group's current budget, members
// and caps, read now through the group source.
func (e Evaluator) tripLimits(ctx context.Context, request EvaluationRequest) (tripLimits, error) {
	switch request.Mode {
	case IndividualTrip:
		trip := tripLimits{limits: domain.SpendingLimits{IndividualBudgetVnd: request.IndividualBudgetVnd}, names: map[ParticipantID]string{}}
		for _, id := range request.Participants {
			trip.names[id] = request.CreatorDisplayName
		}
		if request.IndividualBudgetVnd != nil {
			trip.budget = &Budget{Kind: IndividualBudget, AmountVnd: *request.IndividualBudgetVnd}
		}
		return trip, nil
	case GroupTrip:
		inputs, err := e.Groups.Read(ctx, request.Actor, request.GroupID)
		if err != nil {
			return tripLimits{}, fmt.Errorf("read group: %w", err)
		}
		group := &domain.GroupLimits{}
		trip := tripLimits{limits: domain.SpendingLimits{Group: group}, names: map[ParticipantID]string{}}
		if inputs.GroupBudgetVnd != nil {
			budget := Vnd(*inputs.GroupBudgetVnd)
			group.BudgetVnd = &budget
			trip.budget = &Budget{Kind: GroupBudget, AmountVnd: budget}
		}
		for _, member := range inputs.Members {
			limit := domain.MemberLimit{ParticipantID: ParticipantID(member.AccountID), Eligible: member.Eligible}
			if member.PersonalCapVnd != nil {
				capVnd := Vnd(*member.PersonalCapVnd)
				limit.CapVnd = &capVnd
			}
			group.Members = append(group.Members, limit)
			trip.names[ParticipantID(member.AccountID)] = member.DisplayName
		}
		return trip, nil
	default:
		return tripLimits{}, fmt.Errorf("unknown trip mode %q", request.Mode)
	}
}

// forecasts reads the forecast of each place that has an in-release outdoor
// stop with an hour inside the horizon. A failed cell leaves every hour of its
// places missing, so the rules warn instead of the evaluation failing. It
// returns the rain probabilities by hour and the evidence of what was read, or
// the context's error if the context ended during retrieval.
func (e Evaluator) forecasts(ctx context.Context, itinerary []ItineraryDate, evidence EvidenceResult, now domain.LocalInstant) (map[domain.ForecastHour]int, []ForecastEvidence, error) {
	var order []PlaceID
	hours := map[PlaceID][]domain.ForecastHour{}
	for _, date := range itinerary {
		for _, stop := range date.Stops {
			if !evidence.Facts.Places[stop.PlaceID].Outdoor {
				continue
			}
			for _, hour := range domain.ForecastHoursInHorizon(stop.PlaceID, now, date.Date, stop) {
				if _, seen := hours[stop.PlaceID]; !seen {
					order = append(order, stop.PlaceID)
				}
				if !slices.Contains(hours[stop.PlaceID], hour) {
					hours[stop.PlaceID] = append(hours[stop.PlaceID], hour)
				}
			}
		}
	}
	cells := e.cellForecasts(ctx, order, evidence.Coordinates)
	if err := ctx.Err(); err != nil {
		return nil, nil, fmt.Errorf("retrieve forecasts: %w", err)
	}
	rain := map[domain.ForecastHour]int{}
	var recorded []ForecastEvidence
	for _, place := range order {
		read := cells[cellOf(evidence.Coordinates[place])]
		forecast, err := read.forecast, read.err
		entry := ForecastEvidence{PlaceID: place, Available: err == nil}
		if err == nil {
			entry.Provider = forecast.Provider
			entry.RequestedLatitude, entry.RequestedLongitude = forecast.RequestedLatitude, forecast.RequestedLongitude
			entry.GridLatitude, entry.GridLongitude = forecast.GridLatitude, forecast.GridLongitude
			entry.RetrievedAt = forecast.RetrievedAt
		}
		for _, hour := range hours[place] {
			read := ForecastHourEvidence{Date: hour.Date, Hour: hour.Hour}
			if err == nil {
				if percent, ok := forecast.RainPercent[LocalHour{Date: hour.Date, Hour: hour.Hour}]; ok {
					rain[hour] = percent
					read.RainPercent = &percent
				}
			}
			entry.Hours = append(entry.Hours, read)
		}
		recorded = append(recorded, entry)
	}
	return rain, recorded, nil
}

// forecastCell is a 0.1° cell, in tenths of a degree.
type forecastCell struct{ lat, lon int }

func cellOf(at Coordinates) forecastCell {
	return forecastCell{lat: int(math.Round(at.Latitude * 10)), lon: int(math.Round(at.Longitude * 10))}
}

// cellRead is what the forecast source answered for one cell.
type cellRead struct {
	forecast CellForecast
	err      error
}

// cellForecasts requests each cell of the places once, all cells at the same
// time, so a hanging provider delays an evaluation by one request and not by
// one per cell. The answers are used for this evaluation only.
func (e Evaluator) cellForecasts(ctx context.Context, ids []PlaceID, coordinates map[PlaceID]Coordinates) map[forecastCell]*cellRead {
	cells := map[forecastCell]*cellRead{}
	var wg sync.WaitGroup
	for _, place := range ids {
		where := coordinates[place]
		if _, requested := cells[cellOf(where)]; requested {
			continue
		}
		read := &cellRead{}
		cells[cellOf(where)] = read
		wg.Go(func() {
			read.forecast, read.err = e.Forecasts.Forecast(ctx, where.Latitude, where.Longitude)
		})
	}
	wg.Wait()
	return cells
}

// messageNames gives the messages the names of the draft's places and options
// and the place of each stop and option.
func messageNames(itinerary []ItineraryDate, evidence EvidenceResult) MessageNames {
	names := MessageNames{
		Places: evidence.PlaceNames, Options: evidence.OptionNames,
		StopPlaces: map[StopID]PlaceID{}, OptionPlaces: map[OptionID]PlaceID{},
	}
	for _, date := range itinerary {
		for _, stop := range date.Stops {
			names.StopPlaces[stop.ID] = stop.PlaceID
		}
	}
	for id, option := range evidence.Facts.Options {
		names.OptionPlaces[id] = option.PlaceID
	}
	return names
}
