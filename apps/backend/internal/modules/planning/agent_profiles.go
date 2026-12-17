package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// AgentRunParty says who each run-local reference of a run is. It stays inside
// the backend; nothing of it reaches a model.
type AgentRunParty struct {
	// Creator is the run's creator as the account is now.
	Creator Actor
	// GroupID is nil for an individual trip.
	GroupID *string
	// Accounts maps each selected participant's reference to the account.
	Accounts map[string]string
}

// AgentRunParties reads the party from the run's restricted input snapshot.
type AgentRunParties interface {
	FindAgentRunParty(ctx context.Context, runID string) (AgentRunParty, error)
}

// AgentInterestSource returns the tags of the requested accounts that are
// active members, keyed by lowercase account ID.
type AgentInterestSource interface {
	Read(ctx context.Context, accountIDs []string) (map[string][]string, error)
}

// AgentVisitedPlaces returns the distinct visited place IDs of the requested
// accounts, keyed by lowercase account ID.
type AgentVisitedPlaces interface {
	Read(ctx context.Context, accountIDs []string) (map[string][]string, error)
}

// AgentProfiles serves get_profile: the interests and visited places of
// selected participants who are still authorized, under run-local references.
type AgentProfiles struct {
	Parties   AgentRunParties
	Groups    GroupInputsSource
	Interests AgentInterestSource
	Visits    AgentVisitedPlaces
}

type agentProfile struct {
	Member          string   `json:"member"`
	Interests       []string `json:"interests"`
	VisitedPlaceIDs []string `json:"visitedPlaceIds"`
}

// Handle is the AgentToolHandler of get_profile. It rejects the whole call when
// any reference is outside the run or no longer authorized, and reads each peer
// once for the batch. Profile data is read only after the references and the
// group membership are accepted.
func (p AgentProfiles) Handle(ctx context.Context, scope AgentToolScope, arguments json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
	var named struct {
		Member string `json:"member"`
	}
	if err := json.Unmarshal(arguments, &named); err != nil {
		return nil, "", fmt.Errorf("decode profile arguments: %w", err)
	}
	party, err := p.Parties.FindAgentRunParty(ctx, scope.RunID)
	if err != nil {
		return nil, "", fmt.Errorf("read the run party: %w", err)
	}
	if _, selected := party.Accounts[named.Member]; !selected {
		return nil, AgentToolResourceNotAllowed, nil
	}
	refs := scope.ParticipantRefs
	if len(refs) == 0 {
		refs = []string{named.Member}
	} else if !slices.Contains(refs, named.Member) {
		return nil, AgentToolResourceNotAllowed, nil
	}
	accounts := make([]string, len(refs))
	for i, ref := range refs {
		account, selected := party.Accounts[ref]
		if !selected {
			return nil, AgentToolResourceNotAllowed, nil
		}
		accounts[i] = strings.ToLower(account)
	}

	if party.GroupID != nil {
		authorized, err := p.eligibleMembers(ctx, party.Creator, *party.GroupID)
		if err != nil {
			return nil, "", err
		}
		for _, account := range accounts {
			if !authorized[account] {
				return nil, AgentToolResourceNotAllowed, nil
			}
		}
	}

	interests, err := p.Interests.Read(ctx, accounts)
	if err != nil {
		return nil, "", fmt.Errorf("read participant interests: %w", err)
	}
	for _, account := range accounts {
		// Only an active member has an entry.
		if _, member := interests[account]; !member {
			return nil, AgentToolResourceNotAllowed, nil
		}
	}
	visits, err := p.Visits.Read(ctx, accounts)
	if err != nil {
		return nil, "", fmt.Errorf("read visited places: %w", err)
	}

	result := struct {
		Profiles []agentProfile `json:"profiles"`
	}{make([]agentProfile, len(refs))}
	for i, account := range accounts {
		result.Profiles[i] = agentProfile{
			Member:          refs[i],
			Interests:       append([]string{}, interests[account]...),
			VisitedPlaceIDs: append([]string{}, visits[account]...),
		}
	}
	content, err := json.Marshal(result)
	if err != nil {
		return nil, "", fmt.Errorf("encode profiles: %w", err)
	}
	return content, "", nil
}

// eligibleMembers is who the creator's group allows now. A creator the group no
// longer answers has nobody.
func (p AgentProfiles) eligibleMembers(ctx context.Context, creator Actor, groupID string) (map[string]bool, error) {
	inputs, err := p.Groups.Read(ctx, creator, groupID)
	if errors.Is(err, ErrGroupNotFound) || errors.Is(err, ErrAccessDenied) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read group eligibility: %w", err)
	}
	eligible := map[string]bool{}
	for _, member := range inputs.Members {
		if member.Eligible {
			eligible[strings.ToLower(member.AccountID)] = true
		}
	}
	return eligible, nil
}
