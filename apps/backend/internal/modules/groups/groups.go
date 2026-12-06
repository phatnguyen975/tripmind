// Package groups owns travel group membership rules: who may use groups, how a
// group is named and what a group looks like to one of its members. Later group
// operations in this package reuse the eligibility rule below.
package groups

import "errors"

// Account values the eligibility rule depends on. They mirror the values the
// accounts table enforces; this package deliberately does not import the
// accounts capability.
const (
	roleMember   = "member"
	statusActive = "active"
)

const (
	// NameMinLength and NameMaxLength bound a group name, in characters, after
	// leading and trailing whitespace is removed.
	NameMinLength = 1
	NameMaxLength = 60
)

var (
	// ErrAccessDenied reports an account that cannot use groups.
	ErrAccessDenied = errors.New("group access denied")
	// ErrInvalidName reports a group name outside the allowed length.
	ErrInvalidName = errors.New("invalid group name")
)

// Actor is the authenticated account that asks for a group operation.
type Actor struct {
	AccountID string
	Role      string
	Status    string
}

// Eligible reports whether the actor may use groups: an active account with
// the member role.
func Eligible(actor Actor) bool {
	return actor.AccountID != "" && actor.Role == roleMember && actor.Status == statusActive
}

// Group is a group as one of its members sees it.
type Group struct {
	ID          string
	Name        string
	IsOrganizer bool
	Members     []Member
	Limits      Limits
}

// Member is one member of a group.
type Member struct {
	ID                string
	DisplayName       string
	IsOrganizer       bool
	AvailableForTrips bool
}

// Limits are the group limits visible to the requester. A nil value means the
// limit is not set.
type Limits struct {
	GroupBudgetVnd  *int64
	MyCapVnd        *int64
	EffectiveCapVnd *int64
}
