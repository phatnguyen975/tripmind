package groups

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// NewGroup is a group to persist together with its organizer's membership.
type NewGroup struct {
	Name        string
	OrganizerID string
	CreatedAt   time.Time
}

// CreateStore persists a new group and its organizer membership atomically.
type CreateStore interface {
	CreateGroup(context.Context, NewGroup) (Group, error)
}

// GroupCreation creates a group with the requester as organizer.
type GroupCreation struct {
	Store CreateStore
	Now   func() time.Time
}

// NormalizeName removes leading and trailing whitespace and reports whether the
// remaining name is 1-60 characters PostgreSQL can store.
func NormalizeName(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	length := utf8.RuneCountInString(name)
	if length < NameMinLength || length > NameMaxLength || !utf8.ValidString(name) || strings.ContainsRune(name, 0) {
		return "", false
	}
	return name, true
}

// Create makes a new group with the actor as organizer and only member. Each
// call creates a new group, even for a repeated name.
func (g GroupCreation) Create(ctx context.Context, actor Actor, name string) (Group, error) {
	if !Eligible(actor) {
		return Group{}, ErrAccessDenied
	}
	trimmed, ok := NormalizeName(name)
	if !ok {
		return Group{}, ErrInvalidName
	}
	if g.Store == nil {
		return Group{}, errors.New("group store is not configured")
	}
	now := time.Now
	if g.Now != nil {
		now = g.Now
	}
	return g.Store.CreateGroup(ctx, NewGroup{
		Name: trimmed, OrganizerID: actor.AccountID, CreatedAt: now().UTC().Truncate(time.Microsecond),
	})
}
