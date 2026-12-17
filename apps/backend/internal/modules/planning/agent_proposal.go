package planning

import (
	"encoding/json"
	"fmt"
	"slices"
)

// agentProposalMinimum is the fewest eligible places of a complete proposal.
const agentProposalMinimum = 8

// AgentProposalKind classifies a checked proposal.
type AgentProposalKind string

const (
	AgentProposalComplete AgentProposalKind = "complete"
	AgentProposalPartial  AgentProposalKind = "partial"
	AgentProposalInvalid  AgentProposalKind = "invalid"
)

// AgentProposalReason is a safe code for what keeps a proposal from being
// complete. It never quotes model text.
type AgentProposalReason string

const (
	AgentProposalInsufficientCandidates AgentProposalReason = "insufficientCandidates"
	AgentProposalDuplicatePlace         AgentProposalReason = "duplicatePlace"
	AgentProposalUnknownDayFramePlace   AgentProposalReason = "unknownDayFramePlace"
	AgentProposalDayFrameDate           AgentProposalReason = "dayFrameDate"
	AgentProposalMissingDayFrame        AgentProposalReason = "missingDayFrame"
	AgentProposalMissingScore           AgentProposalReason = "missingScore"
	AgentProposalUnknownParticipant     AgentProposalReason = "unknownParticipant"
	AgentProposalDuplicateScore         AgentProposalReason = "duplicateScore"
	AgentProposalScoreRange             AgentProposalReason = "scoreOutOfRange"
	AgentProposalUngroundedRationale    AgentProposalReason = "ungroundedRationale"
)

// AgentRetrievedFacts are the checked values the run's tool results gave for
// one place.
type AgentRetrievedFacts struct {
	// Clocks are the opening and closing times of the place's search_places
	// periods, in minutes from the trip date's midnight. A time past midnight
	// matches the same clock time of the next day.
	Clocks []int
	// Amounts are the place's get_menu option prices in VND and its
	// search_places price level.
	Amounts []int64
}

// AgentProposalEvidence is what a proposal is checked against.
type AgentProposalEvidence struct {
	// Release is every place of the run's pinned release.
	Release  []AgentPlace
	Eligible []AgentPlace
	// Retrieved holds, by place ID, the checked values the run retrieved.
	Retrieved         map[string]AgentRetrievedFacts
	rationaleRejected func(string)
	ParticipantRefs   []string
	Days              []DayDocument
}

// AgentProposalScore is one participant's suitability score for a candidate.
type AgentProposalScore struct {
	Member    string  `json:"member"`
	Score     float64 `json:"score"`
	Rationale string  `json:"rationale"`
}

// AgentProposalCandidate is a proposed place and its scores.
type AgentProposalCandidate struct {
	Place  string               `json:"place"`
	Scores []AgentProposalScore `json:"scores"`
}

// AgentDayFrameEntry suggests places for a time of day on a trip date.
type AgentDayFrameEntry struct {
	Date     string   `json:"date"`
	Period   string   `json:"period"`
	PlaceIDs []string `json:"placeIds"`
}

// AgentCheckedProposal is a proposal as the backend may expose it: only
// eligible, distinct candidates with their checked scores, and only day-frame
// entries on trip dates that name them.
type AgentCheckedProposal struct {
	Kind       AgentProposalKind
	Candidates []AgentProposalCandidate
	DayFrame   []AgentDayFrameEntry
	Reasons    []AgentProposalReason
}

// CheckAgentProposal checks schema-valid proposal output against the run's
// evidence. Eligibility comes from the release alone, never from a score, and
// a candidate that is not eligible is left out. The proposal is complete with
// at least eight eligible places, a day frame and no reason; partial when it
// is only short of places; and invalid when anything else breaks. Only a
// complete proposal can be confirmed. An error means the output could not be
// read.
func CheckAgentProposal(output json.RawMessage, evidence AgentProposalEvidence) (AgentCheckedProposal, error) {
	var proposal struct {
		Candidates []AgentProposalCandidate `json:"candidates"`
		DayFrame   []AgentDayFrameEntry     `json:"dayFrame"`
	}
	if err := json.Unmarshal(output, &proposal); err != nil {
		return AgentCheckedProposal{}, fmt.Errorf("decode proposal: %w", err)
	}
	dates, err := agentTripDates(evidence.Days)
	if err != nil {
		return AgentCheckedProposal{}, err
	}
	eligible := map[string]bool{}
	eligibleRelease := evidence.Eligible
	if eligibleRelease == nil {
		eligibleRelease = eligiblePlaces(evidence.Release)
	}
	for _, place := range eligibleRelease {
		eligible[place.Facts.ID] = true
	}
	grounds := agentGrounds{release: evidence.Release, retrieved: evidence.Retrieved}

	checked := AgentCheckedProposal{}
	proposed := map[string]bool{}
	for _, candidate := range proposal.Candidates {
		if proposed[candidate.Place] {
			checked.flag(AgentProposalDuplicatePlace)
			continue
		}
		proposed[candidate.Place] = true
		if eligible[candidate.Place] {
			candidate.Scores = checked.scores(candidate.Scores, evidence.ParticipantRefs,
				func(rationale string) bool {
					reason := grounds.rejection(candidate.Place, rationale)
					if reason != "" && evidence.rationaleRejected != nil {
						evidence.rationaleRejected(reason)
					}
					return reason == ""
				})
			checked.Candidates = append(checked.Candidates, candidate)
		}
	}
	checked.DayFrame = checked.dayFrame(proposal.DayFrame, proposed, dates)

	// A shortfall is explained as such; only a proposal with enough places
	// needs a frame to be complete. A broken proposal is invalid even when it
	// is also short of places.
	short := len(checked.Candidates) < agentProposalMinimum
	if !short && len(checked.DayFrame) == 0 {
		checked.flag(AgentProposalMissingDayFrame)
	}
	invalid := len(checked.Reasons) > 0
	if short {
		checked.flag(AgentProposalInsufficientCandidates)
	}
	switch {
	case invalid:
		checked.Kind = AgentProposalInvalid
	case len(checked.Reasons) > 0:
		checked.Kind = AgentProposalPartial
	default:
		checked.Kind = AgentProposalComplete
	}
	return checked, nil
}

// scores keeps the checked scores of one candidate: one from 0 to 10 for each
// selected participant.
func (p *AgentCheckedProposal) scores(scores []AgentProposalScore, participants []string, grounded func(string) bool) []AgentProposalScore {
	var kept []AgentProposalScore
	entered := map[string]bool{}
	for _, score := range scores {
		switch {
		case !slices.Contains(participants, score.Member):
			p.flag(AgentProposalUnknownParticipant)
		case entered[score.Member]:
			p.flag(AgentProposalDuplicateScore)
			kept = slices.DeleteFunc(kept, func(k AgentProposalScore) bool { return k.Member == score.Member })
		case score.Score < 0 || score.Score > 10:
			entered[score.Member] = true
			p.flag(AgentProposalScoreRange)
		case !grounded(score.Rationale):
			entered[score.Member] = true
			p.flag(AgentProposalUngroundedRationale)
		default:
			entered[score.Member] = true
			kept = append(kept, score)
		}
	}
	for _, member := range participants {
		if !entered[member] {
			p.flag(AgentProposalMissingScore)
		}
	}
	return kept
}

// dayFrame keeps the entries on trip dates and in them the checked candidates.
// A place that was proposed but is not eligible leaves the frame with its
// candidate; a place that was never proposed makes the proposal invalid.
func (p *AgentCheckedProposal) dayFrame(frame []AgentDayFrameEntry, proposed map[string]bool, dates []LocalDate) []AgentDayFrameEntry {
	var kept []AgentDayFrameEntry
	for _, entry := range frame {
		if !slices.ContainsFunc(dates, func(date LocalDate) bool { return date.String() == entry.Date }) {
			p.flag(AgentProposalDayFrameDate)
			continue
		}
		var ids []string
		for _, id := range entry.PlaceIDs {
			switch {
			case !proposed[id]:
				p.flag(AgentProposalUnknownDayFramePlace)
			case slices.ContainsFunc(p.Candidates, func(c AgentProposalCandidate) bool { return c.Place == id }):
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			kept = append(kept, AgentDayFrameEntry{Date: entry.Date, Period: entry.Period, PlaceIDs: ids})
		}
	}
	return kept
}

// flag records a reason once, in the order first found.
func (p *AgentCheckedProposal) flag(reason AgentProposalReason) {
	if !slices.Contains(p.Reasons, reason) {
		p.Reasons = append(p.Reasons, reason)
	}
}
