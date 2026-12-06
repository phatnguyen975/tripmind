package groupsapi

import "github.com/phatnguyen975/tripmind/backend/internal/modules/groups"

// groupDetailsResponse is the contract's group-details schema.
type groupDetailsResponse struct {
	GroupID     string           `json:"groupId"`
	Name        string           `json:"name"`
	IsOrganizer bool             `json:"isOrganizer"`
	MemberCount int              `json:"memberCount"`
	Members     []memberResponse `json:"members"`
	Limits      limitsResponse   `json:"limits"`
}

type memberResponse struct {
	MemberID          string `json:"memberId"`
	DisplayName       string `json:"displayName"`
	IsOrganizer       bool   `json:"isOrganizer"`
	AvailableForTrips bool   `json:"availableForTrips"`
}

// limitsResponse always carries all three fields, as null when a limit is not
// set, so none of them uses omitempty.
type limitsResponse struct {
	GroupBudgetVnd  *int64 `json:"groupBudgetVnd"`
	MyCapVnd        *int64 `json:"myCapVnd"`
	EffectiveCapVnd *int64 `json:"effectiveCapVnd"`
}

func groupDetails(group groups.Group) groupDetailsResponse {
	members := make([]memberResponse, len(group.Members))
	for i, member := range group.Members {
		members[i] = memberResponse{
			MemberID: member.ID, DisplayName: member.DisplayName,
			IsOrganizer: member.IsOrganizer, AvailableForTrips: member.AvailableForTrips,
		}
	}
	return groupDetailsResponse{
		GroupID: group.ID, Name: group.Name, IsOrganizer: group.IsOrganizer,
		MemberCount: len(members), Members: members,
		Limits: limitsResponse{
			GroupBudgetVnd: group.Limits.GroupBudgetVnd, MyCapVnd: group.Limits.MyCapVnd,
			EffectiveCapVnd: group.Limits.EffectiveCapVnd,
		},
	}
}
