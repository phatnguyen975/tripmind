package planning

import (
	"encoding/json"
	"fmt"
	"slices"
)

// agentProposalFacts are the checked values a stage's tool results gave, and
// the places they were about. A rationale is grounded only in these.
type agentProposalFacts struct {
	places       []string
	searchPlaces []string
	retrieved    map[string]AgentRetrievedFacts
	menus        []agentMenu
}

// newAgentProposalFacts starts from the places an earlier attempt checked. Their
// values are retrieved again, because no result is kept across attempts.
func newAgentProposalFacts(checked []string) *agentProposalFacts {
	return &agentProposalFacts{places: slices.Clone(checked), retrieved: map[string]AgentRetrievedFacts{}}
}

// add reads the replies of one tool round. A rejected call retrieved nothing.
func (f *agentProposalFacts) add(replies []AgentToolReply) error {
	for _, reply := range replies {
		if reply.Rejection != "" {
			continue
		}
		var err error
		switch reply.Name {
		case "get_menu":
			err = f.addMenus(reply.Content)
		}
		if err != nil {
			return fmt.Errorf("read the %s result: %w", reply.Name, err)
		}
	}
	return nil
}

func (f *agentProposalFacts) addSearch(content json.RawMessage) error {
	var result struct {
		Candidates []agentCandidate `json:"candidates"`
	}
	if err := json.Unmarshal(content, &result); err != nil {
		return err
	}
	for _, candidate := range result.Candidates {
		var clocks []int
		for _, opening := range candidate.Opening {
			for _, period := range opening.Periods {
				for _, clock := range []string{period.OpensAt, period.ClosesAt} {
					var hour, minute int
					if _, err := fmt.Sscanf(clock, "%d:%d", &hour, &minute); err != nil {
						return err
					}
					clocks = append(clocks, hour*60+minute)
				}
			}
		}
		// The price level is a tier, not an amount a rationale may state.
		f.searchPlaces = append(f.searchPlaces, candidate.Place)
		f.place(candidate.Place, clocks, nil)
	}
	return nil
}

func (f *agentProposalFacts) addMenus(content json.RawMessage) error {
	var result struct {
		Menus []agentMenu `json:"menus"`
	}
	if err := json.Unmarshal(content, &result); err != nil {
		return err
	}
	for _, menu := range result.Menus {
		if i := slices.IndexFunc(f.menus, func(previous agentMenu) bool { return previous.Place == menu.Place }); i >= 0 {
			f.menus[i] = menu
		} else {
			f.menus = append(f.menus, menu)
		}
		amounts := make([]int64, len(menu.Options))
		for i, option := range menu.Options {
			amounts[i] = option.PriceVnd
		}
		f.place(menu.Place, nil, amounts)
	}
	return nil
}

func (f *agentProposalFacts) place(id string, clocks []int, amounts []int64) {
	if !slices.Contains(f.places, id) {
		f.places = append(f.places, id)
	}
	facts := f.retrieved[id]
	facts.Clocks = append(facts.Clocks, clocks...)
	facts.Amounts = append(facts.Amounts, amounts...)
	f.retrieved[id] = facts
}

// data is what the checkpoint keeps of the facts: the checked places only.
func (f *agentProposalFacts) data() *AgentStageData {
	return &AgentStageData{CheckedPlaceIDs: slices.Clone(f.places)}
}
