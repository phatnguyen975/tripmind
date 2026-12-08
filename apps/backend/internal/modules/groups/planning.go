package groups

import (
	"context"
	"errors"
)

// PlanningInputs are the group facts Itinerary Planning reads at decision
// time: the current group budget and every member with their eligibility.
// Members are listed with the organizer first and then in join order.
type PlanningInputs struct {
	// GroupBudgetVnd is nil when the group has no budget.
	GroupBudgetVnd *int64
	Members        []PlanningMember
}

// PlanningMember is one member as planning sees them.
type PlanningMember struct {
	AccountID   string
	DisplayName string
	IsOrganizer bool
	// Eligible reports whether the account is currently an active member.
	Eligible bool
	// PersonalCapVnd is the member's cap, nil when none is set. It is always
	// nil for a member who is not eligible.
	PersonalCapVnd *int64
}

// PlanningStore reads the planning inputs of a group for one of its members
// from a single snapshot. It returns ErrGroupNotFound unless the account
// belongs to the group.
type PlanningStore interface {
	PlanningInputsForMember(ctx context.Context, groupID, accountID string) (PlanningInputs, error)
	// MemberGroupIDs returns the identifier of every group the account
	// belongs to, from one read. It carries nothing but identifiers.
	MemberGroupIDs(ctx context.Context, accountID string) ([]string, error)
}

// GroupPlanning supplies membership, eligibility, the group budget and each
// eligible member's personal cap to Itinerary Planning in process. It is not
// an HTTP operation: it has no route and is not part of the group HTTP
// services, so no response can carry an individual cap. Every call reads the
// store; nothing is cached or reserved, so a caller that acts on the values
// must recheck them under its own lock.
type GroupPlanning struct {
	Store PlanningStore
}

// Read returns the planning inputs for a member of the group. It authorizes
// exactly like GroupView.View: an ineligible actor is denied without a store
// call, and a malformed identifier, an unknown group and a group the actor
// does not belong to are one ErrGroupNotFound that carries no data.
func (p GroupPlanning) Read(ctx context.Context, actor Actor, groupID string) (PlanningInputs, error) {
	if !Eligible(actor) {
		return PlanningInputs{}, ErrAccessDenied
	}
	id, ok := CanonicalGroupID(groupID)
	if !ok {
		return PlanningInputs{}, ErrGroupNotFound
	}
	if p.Store == nil {
		return PlanningInputs{}, errors.New("group store is not configured")
	}
	inputs, err := p.Store.PlanningInputsForMember(ctx, id, actor.AccountID)
	if err != nil {
		return PlanningInputs{}, err
	}
	// A member who is not eligible carries no cap, whatever the store read.
	for i := range inputs.Members {
		if !inputs.Members[i].Eligible {
			inputs.Members[i].PersonalCapVnd = nil
		}
	}
	return inputs, nil
}

// EligibleGroupIDs returns the identifier of every group the actor currently
// belongs to, from one store read, for Itinerary Planning to build the saved
// schedule list without reading group memberships itself. It carries no budget,
// cap, member or name. It authorizes like Read: an ineligible actor is denied
// without a store call. A member of no group gets an empty, non-nil list.
func (p GroupPlanning) EligibleGroupIDs(ctx context.Context, actor Actor) ([]string, error) {
	if !Eligible(actor) {
		return nil, ErrAccessDenied
	}
	if p.Store == nil {
		return nil, errors.New("group store is not configured")
	}
	ids, err := p.Store.MemberGroupIDs(ctx, actor.AccountID)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, nil
}
