package groups

import "context"

// TripParticipants are the starting inputs of a group trip: the members who
// can take part, the members who currently cannot and the group's limits, all
// from one read.
type TripParticipants struct {
	// Name is the group's name.
	Name string
	// Eligible are the members whose accounts are currently active members,
	// the organizer first when eligible and the rest in join order.
	Eligible []Member
	// Unavailable are the other members, in join order.
	Unavailable []Member
	Limits      Limits
}

// GroupTripParticipants lets a member read who can take part in a group trip.
// Eligibility is the one the group view reports as availableForTrips, so a
// suspended member moves to Unavailable and returns on reactivation with
// membership and cap unchanged.
// It has the shape of GroupView on purpose, so both read the group the same way.
type GroupTripParticipants struct {
	Store ViewStore
}

// Read returns the participants and limits for a member of the group. It
// authorizes exactly like GroupView.View, so an ineligible actor is denied
// without a read and a malformed identifier, an unknown group and a group the
// actor does not belong to are one ErrGroupNotFound. Limits carry only the
// requester's own cap and the unattributed effective cap.
func (g GroupTripParticipants) Read(ctx context.Context, actor Actor, groupID string) (TripParticipants, error) {
	group, err := GroupView(g).View(ctx, actor, groupID)
	if err != nil {
		return TripParticipants{}, err
	}
	out := TripParticipants{
		Name:        group.Name,
		Eligible:    make([]Member, 0, len(group.Members)),
		Unavailable: make([]Member, 0, len(group.Members)),
		Limits:      group.Limits,
	}
	for _, member := range group.Members {
		if member.AvailableForTrips {
			out.Eligible = append(out.Eligible, member)
		} else {
			out.Unavailable = append(out.Unavailable, member)
		}
	}
	return out, nil
}
