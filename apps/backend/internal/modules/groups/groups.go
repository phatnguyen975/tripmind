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

const (
	// BudgetMinVnd and BudgetMaxVnd bound a group budget, in whole VND.
	BudgetMinVnd int64 = 1_000
	BudgetMaxVnd int64 = 1_000_000_000
)

var (
	// ErrInvalidBudget reports a group budget outside the allowed range.
	ErrInvalidBudget = errors.New("invalid group budget")
	// ErrInvalidCap reports a personal cap outside the allowed range.
	ErrInvalidCap = errors.New("invalid personal cap")
	// ErrAccessDenied reports an account that cannot use groups.
	ErrAccessDenied = errors.New("group access denied")
	// ErrInvalidName reports a group name outside the allowed length.
	ErrInvalidName = errors.New("invalid group name")
	// ErrGroupFull reports a join to a group that already has MaxMembers
	// members. Membership is unchanged.
	ErrGroupFull = errors.New("group is full")
)

// MaxMembers is the most memberships a group may have, the organizer and
// members who are not currently eligible included.
const MaxMembers = 20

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

// ValidBudget reports whether vnd is an allowed group budget.
func ValidBudget(vnd int64) bool { return vnd >= BudgetMinVnd && vnd <= BudgetMaxVnd }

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
