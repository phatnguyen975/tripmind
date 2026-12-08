// Package domain holds the pure Schedule Rules of Itinerary Planning.
//
// Every function takes explicit inputs and returns a value. The package does
// not read a database, the network, a file or the clock, so evaluation, Save,
// the agent tools and the Evaluation Runner can all reuse it.
package domain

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

// PlaceFacts are the release price facts of one checked place.
type PlaceFacts struct {
	// DefaultVisitChargeVnd is nil when the release establishes no default
	// visit charge. A verified free place has a non-nil 0.
	DefaultVisitChargeVnd *int64
}

// OptionFacts are the release price facts of one priced option.
type OptionFacts struct {
	PlaceID  string
	PriceVnd int64
	Effect   VisitEffect
}

// PriceFacts are the price facts of the active release.
type PriceFacts struct {
	Places  map[string]PlaceFacts
	Options map[string]OptionFacts
}

// Stop is one draft stop with the options each participant selected there.
// The draft carries no price, total or estimate.
type Stop struct {
	ID      string
	PlaceID string
	// Selections lists the option IDs selected by each participant ID.
	Selections map[string][]string
}

// SpendingInput is everything the spending calculation reads.
type SpendingInput struct {
	// Stops are the draft stops in draft order.
	Stops []Stop
	// Participants are the trip participant IDs.
	Participants []string
	Facts        PriceFacts
}

// ViolationCode names the kind of a rule violation.
type ViolationCode string

const (
	// ViolationVisitChargeUnresolved means the place has no established
	// default visit charge and the participant selected no visit-covering
	// option.
	ViolationVisitChargeUnresolved ViolationCode = "visitChargeUnresolved"
	// ViolationOptionUnresolved means the participant selected an option whose
	// visit price effect is unresolved.
	ViolationOptionUnresolved ViolationCode = "optionUnresolved"
	// ViolationMultipleVisitOptions means the participant selected more than
	// one visit-covering option.
	ViolationMultipleVisitOptions ViolationCode = "multipleVisitOptions"
)

// Violation is one rule violation. StopID and ParticipantID name where it
// applies. OptionID is set only when the violation concerns one option.
type Violation struct {
	Code          ViolationCode
	StopID        string
	ParticipantID string
	OptionID      string
}

// ParticipantCost is one participant's cost at one stop.
type ParticipantCost struct {
	ParticipantID string
	// VisitChargeVnd is nil when the visit charge cannot be established.
	VisitChargeVnd *int64
	AddOnsVnd      int64
	// TotalVnd is nil when the visit charge cannot be established.
	TotalVnd *int64
}

// StopSpending is the cost of one stop for every participant.
type StopSpending struct {
	StopID string
	Costs  []ParticipantCost
	// TotalVnd sums the known participant totals at this stop.
	TotalVnd int64
}

// ParticipantSpending is one participant's estimate over all stops.
type ParticipantSpending struct {
	ParticipantID string
	EstimateVnd   int64
	// Incomplete is true when at least one of the participant's stop costs
	// is unresolved, so the estimate covers only the known costs.
	Incomplete bool
}

// SpendingResult is the calculated spending of a draft.
type SpendingResult struct {
	Stops        []StopSpending
	Participants []ParticipantSpending
	// TotalVnd is the sum of the participant estimates.
	TotalVnd int64
	// Violations are the unresolved costs, in draft order.
	Violations []Violation
}

// CalculateSpending calculates each participant's spending at each stop. A
// participant's estimate and the trip total sum only the known stop totals,
// and every cost that cannot be established is reported as a violation.
func CalculateSpending(in SpendingInput) SpendingResult {
	var res SpendingResult
	estimates := make(map[string]int64, len(in.Participants))
	incomplete := make(map[string]bool, len(in.Participants))
	for _, stop := range in.Stops {
		spend := StopSpending{StopID: stop.ID}
		for _, participant := range in.Participants {
			cost, violations := participantCost(in.Facts, stop, participant)
			spend.Costs = append(spend.Costs, cost)
			res.Violations = append(res.Violations, violations...)
			if cost.TotalVnd == nil {
				incomplete[participant] = true
				continue
			}
			spend.TotalVnd += *cost.TotalVnd
			estimates[participant] += *cost.TotalVnd
		}
		res.TotalVnd += spend.TotalVnd
		res.Stops = append(res.Stops, spend)
	}
	for _, participant := range in.Participants {
		res.Participants = append(res.Participants, ParticipantSpending{
			ParticipantID: participant,
			EstimateVnd:   estimates[participant],
			Incomplete:    incomplete[participant],
		})
	}
	return res
}

// participantCost is one participant's cost at one stop and the violations
// that keep it from being established. The visit charge and total are nil
// when any violation applies. Add-ons that are known are still summed.
func participantCost(facts PriceFacts, stop Stop, participant string) (ParticipantCost, []Violation) {
	cost := ParticipantCost{ParticipantID: participant}
	violation := func(code ViolationCode, optionID string) Violation {
		return Violation{Code: code, StopID: stop.ID, ParticipantID: participant, OptionID: optionID}
	}
	var violations []Violation
	var covering []int64
	for _, id := range stop.Selections[participant] {
		switch opt := facts.Options[id]; opt.Effect {
		case VisitEffectAddOn:
			cost.AddOnsVnd += opt.PriceVnd
		case VisitEffectCoversVisit:
			covering = append(covering, opt.PriceVnd)
		case VisitEffectUnresolved:
			violations = append(violations, violation(ViolationOptionUnresolved, id))
		}
	}
	def := facts.Places[stop.PlaceID].DefaultVisitChargeVnd
	switch {
	case len(covering) > 1:
		violations = append(violations, violation(ViolationMultipleVisitOptions, ""))
	case len(covering) == 0 && def == nil:
		violations = append(violations, violation(ViolationVisitChargeUnresolved, ""))
	}
	if len(violations) > 0 {
		return cost, violations
	}
	charge := knownVisitCharge(covering, def)
	total := charge + cost.AddOnsVnd
	cost.VisitChargeVnd = &charge
	cost.TotalVnd = &total
	return cost, nil
}

// knownVisitCharge returns the single covering option's price, or the default when
// no option covers the visit. The caller has ruled out the other cases.
func knownVisitCharge(covering []int64, def *int64) int64 {
	if len(covering) == 1 {
		return covering[0]
	}
	return *def
}
