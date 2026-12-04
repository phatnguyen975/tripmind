package accounts

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

const (
	MaxInterestTags      = 20
	MaxInterestTagLength = 64
)

var ErrInvalidInterests = errors.New("invalid interest tags")

type MemberInterestsStore interface {
	FindMemberInterests(context.Context, string) ([]string, error)
	ReplaceMemberInterests(context.Context, string, []string) ([]string, error)
}

// MemberInterests coordinates access to an eligible member's private tags.
type MemberInterests struct {
	Store MemberInterestsStore
}

func (s MemberInterests) Get(ctx context.Context, actor Authority) ([]string, error) {
	if !eligibleInterestOwner(actor) {
		return nil, ErrAccessDenied
	}
	if s.Store == nil {
		return nil, errors.New("member interest store is not configured")
	}
	tags, err := s.Store.FindMemberInterests(ctx, actor.AccountID)
	if errors.Is(err, ErrAccessDenied) {
		return nil, ErrAccessDenied
	}
	if err != nil {
		return nil, err
	}
	return tags, nil
}

func (s MemberInterests) Replace(ctx context.Context, actor Authority, tags []string) ([]string, error) {
	if !eligibleInterestOwner(actor) {
		return nil, ErrAccessDenied
	}
	if !validInterestTags(tags) {
		return nil, ErrInvalidInterests
	}
	if s.Store == nil {
		return nil, errors.New("member interest store is not configured")
	}
	saved, err := s.Store.ReplaceMemberInterests(ctx, actor.AccountID, tags)
	if errors.Is(err, ErrAccessDenied) {
		return nil, ErrAccessDenied
	}
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func eligibleInterestOwner(actor Authority) bool {
	return actor.AccountID != "" && actor.Role == RoleMember && actor.Status == StatusActive
}

func validInterestTags(tags []string) bool {
	if len(tags) > MaxInterestTags {
		return false
	}
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		if strings.TrimSpace(tag) == "" || utf8.RuneCountInString(tag) > MaxInterestTagLength {
			return false
		}
		if _, exists := seen[tag]; exists {
			return false
		}
		seen[tag] = struct{}{}
	}
	return true
}
