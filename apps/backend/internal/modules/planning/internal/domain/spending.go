// Package domain holds the pure Schedule Rules of Itinerary Planning.
//
// Every function takes explicit inputs and returns a value. The package does
// not read a database, the network, a file or the clock, so evaluation, Save,
// the agent tools and the Evaluation Runner can all reuse it.
package domain

import (
	"slices"
	"time"
)

// Vnd is an amount of Vietnamese dong. Amounts are whole dong.
type Vnd int64

// MaxAmountVnd is the largest amount the public interfaces represent exactly,
// which is the largest integer JavaScript holds without loss.
const MaxAmountVnd Vnd = 1<<53 - 1

// Quantity is a positive number of whole units of a priced option.
type Quantity int64

// PlanningMode selects how a stop's visit charge is established.
type PlanningMode int

const (
	// ManualMode charges the place's default visit charge unless one selected
	// option covers the visit.
	ManualMode PlanningMode = iota
	// AgentMode charges only the checked options each participant selected,
	// never the place's listed price.
	AgentMode
)

// StopID identifies a draft stop.
type StopID string

// PlaceID identifies a checked place.
type PlaceID string

// OptionID identifies a priced option of a checked place.
type OptionID string

// ParticipantID identifies a trip participant.
type ParticipantID string

// VisitEffect is how a priced option relates to the place's visit charge.
type VisitEffect int

const (
	// VisitEffectUnresolved means the release does not say whether the
	// option covers the visit or is an add-on.
	VisitEffectUnresolved VisitEffect = iota
	// VisitEffectAddOn means the option's price is added to the visit charge.
	VisitEffectAddOn
	// VisitEffectCoversVisit means the option's price replaces the visit
	// charge.
	VisitEffectCoversVisit
)

// OpeningPeriod is one period during which a place is open, in minutes from
// midnight at the start of its weekday. A close above 1440 carries over past
// midnight into the next civil date.
type OpeningPeriod struct {
	OpensAtMinute  int
	ClosesAtMinute int
}

// PlaceFacts are the release facts of one checked place.
type PlaceFacts struct {
	// Outdoor is true for an outdoor place, which is rain-checked.
	Outdoor bool
	// WeeklyPeriods are the opening periods of each weekday. A weekday
	// without periods is closed.
	WeeklyPeriods map[time.Weekday][]OpeningPeriod
	// HolidayHours are the verified opening periods of public holidays.
	// A date with a key replaces the weekly periods on that date, including
	// periods carried over from the previous date, and a key with no
	// periods is a verified closure. A date without a key has no verified
	// hours. A key for a date the active calendar does not list is ignored.
	HolidayHours map[LocalDate][]OpeningPeriod
	// DefaultVisitChargeVnd is nil when the release establishes no default
	// visit charge. A verified free place has a non-nil 0.
	DefaultVisitChargeVnd *Vnd
}

// OptionFacts are the release price facts of one priced option.
type OptionFacts struct {
	PlaceID  PlaceID
	PriceVnd Vnd
	Effect   VisitEffect
}

// Leg is a directed pair of places.
type Leg struct {
	From PlaceID
	To   PlaceID
}

// ReleaseFacts are the facts of the active release the Schedule Rules read:
// its places and priced options, and its directed motorbike travel times.
type ReleaseFacts struct {
	Places  map[PlaceID]PlaceFacts
	Options map[OptionID]OptionFacts
	// TravelMinutes are the motorbike travel times of the directed matrix.
	// A pair without an entry is not checked.
	TravelMinutes map[Leg]int
}

// Stop is one draft stop with the options each participant selected there.
// The draft carries no price, total or estimate.
type Stop struct {
	ID      StopID
	PlaceID PlaceID
	// StartMinute and EndMinute count minutes from midnight at the start of
	// the stop's trip date, so a value above 1440 falls on the next civil
	// date. The spending calculator does not read them.
	StartMinute int
	EndMinute   int
	// Selections lists the option IDs selected by each participant ID.
	Selections map[ParticipantID][]OptionID
	// Quantities holds the units a participant selected of an option. A
	// selected option without an entry counts as one unit.
	Quantities map[ParticipantID]map[OptionID]Quantity
}

// SpendingInput is everything the spending calculation reads.
type SpendingInput struct {
	// Stops are the draft stops in draft order.
	Stops []Stop
	// Mode is the planning mode of the draft. The zero value is ManualMode.
	Mode PlanningMode
	// Participants are the trip participant IDs.
	Participants []ParticipantID
	Facts        ReleaseFacts
	// Limits are the budgets and caps the estimates are checked against.
	Limits SpendingLimits
}

// ViolationCode names the kind of a rule violation.
type ViolationCode string

const (
	// ViolationVisitChargeUnresolved means the place has no established
	// default visit charge and the participant selected no visit-covering
	// option.
	ViolationVisitChargeUnresolved ViolationCode = "visitChargeUnresolved"
	// ViolationOptionUnresolved means the cost of a selected option cannot be
	// established: its visit price effect is unresolved, its quantity is below
	// one, or its amount would take a sum above MaxAmountVnd.
	ViolationOptionUnresolved ViolationCode = "optionUnresolved"
	// ViolationMultipleVisitOptions means the participant selected more than
	// one visit-covering option, or more than one unit of one.
	ViolationMultipleVisitOptions ViolationCode = "multipleVisitOptions"
	// ViolationAgentSelectionRequired means an Agent Mode stop has no checked
	// selection for a participant.
	ViolationAgentSelectionRequired ViolationCode = "agentSelectionRequired"
	// ViolationAgentAdmissionRequired means a place with a listed admission
	// charge has no checked visit-covering selection for a participant.
	ViolationAgentAdmissionRequired ViolationCode = "agentAdmissionRequired"
	// ViolationIndividualBudgetExceeded means an individual trip's estimate
	// exceeds the individual budget.
	ViolationIndividualBudgetExceeded ViolationCode = "individualBudgetExceeded"
	// ViolationGroupBudgetExceeded means a group trip's total exceeds the
	// group budget.
	ViolationGroupBudgetExceeded ViolationCode = "groupBudgetExceeded"
	// ViolationParticipantCapExceeded means a participant's estimate exceeds
	// the applicable cap. It never carries the cap, the excess or its holder.
	ViolationParticipantCapExceeded ViolationCode = "participantCapExceeded"
	// ViolationParticipantIneligible means a selected participant of a group
	// trip is no longer an eligible member of the group. It carries only the
	// participant.
	ViolationParticipantIneligible ViolationCode = "participantIneligible"
)

// SpendingLimits are the limits that apply to a trip, read by the caller from
// the current budget and cap facts. At most one of its fields is set.
type SpendingLimits struct {
	// IndividualBudgetVnd is the budget of an individual trip, nil for none.
	IndividualBudgetVnd *Vnd
	// Group holds the limits of a group trip, nil for an individual trip.
	Group *GroupLimits
}

// GroupLimits are the limits of a group trip.
type GroupLimits struct {
	// BudgetVnd is the group budget, nil for none.
	BudgetVnd *Vnd
	// Members lists the trip participants with their eligibility and cap.
	// Entries for accounts outside the trip are ignored.
	Members []MemberLimit
}

// MemberLimit is one trip participant's eligibility and personal cap.
type MemberLimit struct {
	ParticipantID ParticipantID
	// Eligible reports whether the participant is currently eligible. The
	// cap of an ineligible participant is ignored.
	Eligible bool
	// CapVnd is the participant's personal cap, nil for none.
	CapVnd *Vnd
}

// Violation is one rule violation. StopID and ParticipantID name where it
// applies. OptionID is set only when the violation concerns one option. Date
// is the trip date it concerns and is zero when it concerns none.
type Violation struct {
	Code          ViolationCode
	StopID        StopID
	ParticipantID ParticipantID
	OptionID      OptionID
	Date          LocalDate
	// CivilDate is the local date on which the condition occurs when it
	// differs from Date, as after midnight in an overnight window. It is
	// zero otherwise.
	CivilDate LocalDate
}

// ParticipantCost is one participant's cost at one stop.
type ParticipantCost struct {
	ParticipantID ParticipantID
	// VisitChargeVnd is nil when the visit charge cannot be established.
	VisitChargeVnd *Vnd
	AddOnsVnd      Vnd
	// TotalVnd is nil when the visit charge cannot be established.
	TotalVnd *Vnd
}

// StopSpending is the cost of one stop for every participant.
type StopSpending struct {
	StopID StopID
	Costs  []ParticipantCost
	// TotalVnd sums the known participant totals at this stop.
	TotalVnd Vnd
}

// ParticipantSpending is one participant's estimate over all stops.
type ParticipantSpending struct {
	ParticipantID ParticipantID
	EstimateVnd   Vnd
	// Incomplete is true when at least one of the participant's stop costs
	// is unresolved, so the estimate covers only the known costs.
	Incomplete bool
	// ExceedsCap is true when the estimate exceeds the applicable cap.
	ExceedsCap bool
}

// Overflow names a selected option whose price times units, or whose addition
// to a participant, stop or trip sum, is above MaxAmountVnd.
type Overflow struct {
	StopID        StopID
	ParticipantID ParticipantID
	OptionID      OptionID
}

// SpendingResult is the calculated spending of a draft.
type SpendingResult struct {
	Stops        []StopSpending
	Participants []ParticipantSpending
	// TotalVnd is the sum of the participant estimates.
	TotalVnd Vnd
	// Violations holds the unresolved-cost violations in draft order,
	// followed by the budget and cap violations and then, in participant
	// order, the ineligible participants. Budget, cap and eligibility
	// violations name no stop, and a group-budget violation names no
	// participant.
	Violations []Violation
	// Overflows holds each option whose amount cannot be represented, in
	// draft order. They add no violation of their own.
	Overflows []Overflow
}

// CalculateSpending calculates each participant's spending at each stop and
// checks it against the limits. A participant's estimate and the trip total
// sum only the known stop totals, and every cost that cannot be established
// is reported as a violation. Limits are checked against those known
// estimates even when they are incomplete. No returned amount exceeds
// MaxAmountVnd.
func CalculateSpending(in SpendingInput) SpendingResult {
	var res SpendingResult
	estimates := make(map[ParticipantID]Vnd, len(in.Participants))
	incomplete := make(map[ParticipantID]bool, len(in.Participants))
	for _, stop := range in.Stops {
		spend := StopSpending{StopID: stop.ID}
		for _, participant := range in.Participants {
			// The trip total bounds every other sum, so the room left in it
			// is the most this cost may add.
			cost, violations, overflowing := participantCost(in.Facts, in.Mode, stop, participant, MaxAmountVnd-res.TotalVnd)
			for _, option := range overflowing {
				res.Overflows = append(res.Overflows, Overflow{StopID: stop.ID, ParticipantID: participant, OptionID: option})
			}
			spend.Costs = append(spend.Costs, cost)
			res.Violations = append(res.Violations, violations...)
			if cost.TotalVnd == nil {
				incomplete[participant] = true
				continue
			}
			spend.TotalVnd += *cost.TotalVnd
			estimates[participant] += *cost.TotalVnd
			res.TotalVnd += *cost.TotalVnd
		}
		res.Stops = append(res.Stops, spend)
	}
	for _, participant := range in.Participants {
		res.Participants = append(res.Participants, ParticipantSpending{
			ParticipantID: participant,
			EstimateVnd:   estimates[participant],
			Incomplete:    incomplete[participant],
		})
	}
	checkLimits(&res, in.Limits, in.Participants)
	checkEligibility(&res, in.Limits, in.Participants)
	return res
}

// checkEligibility reports each trip participant of a group trip who is not an
// eligible member of the group now, whether the group lists them as ineligible
// or no longer lists them. The violation names only the participant. The
// participant's estimate stays calculated, and none of their cap counts.
func checkEligibility(res *SpendingResult, limits SpendingLimits, participants []ParticipantID) {
	if limits.Group == nil {
		return
	}
	eligible := make(map[ParticipantID]bool, len(limits.Group.Members))
	for _, m := range limits.Group.Members {
		eligible[m.ParticipantID] = m.Eligible
	}
	for _, p := range participants {
		if !eligible[p] {
			res.Violations = append(res.Violations, Violation{Code: ViolationParticipantIneligible, ParticipantID: p})
		}
	}
}

// checkLimits adds the budget and cap violations for the calculated
// estimates. A participant is flagged as exceeding the applicable cap, but no
// result carries the cap, the excess or the member who set the cap.
func checkLimits(res *SpendingResult, limits SpendingLimits, participants []ParticipantID) {
	if budget := limits.IndividualBudgetVnd; budget != nil {
		for _, p := range res.Participants {
			if p.EstimateVnd > *budget {
				res.Violations = append(res.Violations, Violation{Code: ViolationIndividualBudgetExceeded, ParticipantID: p.ParticipantID})
			}
		}
	}
	group := limits.Group
	if group == nil {
		return
	}
	if group.BudgetVnd != nil && res.TotalVnd > *group.BudgetVnd {
		res.Violations = append(res.Violations, Violation{Code: ViolationGroupBudgetExceeded})
	}
	limit, ok := applicableCap(group.Members, participants)
	if !ok {
		return
	}
	for i := range res.Participants {
		if res.Participants[i].EstimateVnd > limit {
			res.Participants[i].ExceedsCap = true
			res.Violations = append(res.Violations, Violation{Code: ViolationParticipantCapExceeded, ParticipantID: res.Participants[i].ParticipantID})
		}
	}
}

// applicableCap is the lowest cap among the trip participants who are
// currently eligible. It reports false when none of them has a cap. Entries
// for accounts outside the trip and ineligible participants are ignored.
func applicableCap(members []MemberLimit, participants []ParticipantID) (Vnd, bool) {
	inTrip := make(map[ParticipantID]bool, len(participants))
	for _, p := range participants {
		inTrip[p] = true
	}
	var lowest Vnd
	found := false
	for _, m := range members {
		if m.CapVnd == nil || !m.Eligible || !inTrip[m.ParticipantID] {
			continue
		}
		if !found || *m.CapVnd < lowest {
			lowest, found = *m.CapVnd, true
		}
	}
	return lowest, found
}

// selectedOption is a checked option a participant selected, with its units.
type selectedOption struct {
	id    OptionID
	price Vnd
	units Quantity
}

// participantCost is one participant's cost at one stop and the violations
// that keep it from being established. The visit charge and total are nil
// when any violation applies. Add-ons that are known are still summed. The
// cost adds no more than room, and what does not fit is reported as
// unresolved. It also lists the options whose amounts cannot be represented.
func participantCost(facts ReleaseFacts, mode PlanningMode, stop Stop, participant ParticipantID, room Vnd) (ParticipantCost, []Violation, []OptionID) {
	cost := ParticipantCost{ParticipantID: participant}
	var violations []Violation
	var overflowing []OptionID
	overflow := func(option OptionID) {
		if !slices.Contains(overflowing, option) {
			overflowing = append(overflowing, option)
		}
	}
	report := func(code ViolationCode, optionID OptionID) {
		violations = append(violations, Violation{Code: code, StopID: stop.ID, ParticipantID: participant, OptionID: optionID})
	}
	var covering, addOns []selectedOption
	selected := false
	for _, id := range stop.Selections[participant] {
		opt, known := facts.Options[id]
		if !known {
			continue
		}
		units, stated := stop.Quantities[participant][id]
		if !stated {
			units = 1
		}
		// Divide, so that the product cannot wrap.
		if units > 0 && opt.PriceVnd > 0 && Vnd(units) > MaxAmountVnd/opt.PriceVnd {
			overflow(id)
		}
		if opt.PlaceID != stop.PlaceID {
			// Option reference violations belong to the reference checks, so
			// the calculator neither prices nor reports such a selection.
			continue
		}
		selected = true
		switch {
		case units < 1 || opt.Effect == VisitEffectUnresolved:
			report(ViolationOptionUnresolved, id)
		case opt.Effect == VisitEffectAddOn:
			addOns = append(addOns, selectedOption{id, opt.PriceVnd, units})
		case opt.Effect == VisitEffectCoversVisit:
			covering = append(covering, selectedOption{id, opt.PriceVnd, units})
		}
	}

	def := facts.Places[stop.PlaceID].DefaultVisitChargeVnd
	var charge Vnd
	switch {
	case len(covering) > 1 || (len(covering) == 1 && covering[0].units > 1):
		report(ViolationMultipleVisitOptions, "")
	case len(covering) == 1:
		charge = covering[0].price
	case mode == AgentMode:
		// Only a verified free place is complete without a covering option,
		// and only when the participant selected something there.
		if !selected {
			report(ViolationAgentSelectionRequired, "")
		}
		switch {
		case def == nil:
			report(ViolationVisitChargeUnresolved, "")
		case *def > 0:
			report(ViolationAgentAdmissionRequired, "")
		}
	case def == nil:
		report(ViolationVisitChargeUnresolved, "")
	default:
		charge = *def
	}

	// An established charge takes its room first, so a sum that crosses the
	// limit names the add-on that crosses it.
	if len(violations) == 0 {
		switch {
		case charge <= room:
			room -= charge
		case len(covering) == 1:
			report(ViolationOptionUnresolved, covering[0].id)
			overflow(covering[0].id)
		default:
			report(ViolationVisitChargeUnresolved, "")
		}
	}
	for _, addOn := range addOns {
		// Divide before multiplying, so that the product cannot wrap.
		if addOn.price > 0 && Vnd(addOn.units) > room/addOn.price {
			report(ViolationOptionUnresolved, addOn.id)
			overflow(addOn.id)
			continue
		}
		amount := addOn.price * Vnd(addOn.units)
		room -= amount
		cost.AddOnsVnd += amount
	}

	if len(violations) > 0 {
		return cost, violations, overflowing
	}
	total := charge + cost.AddOnsVnd
	cost.VisitChargeVnd = &charge
	cost.TotalVnd = &total
	return cost, nil, overflowing
}
