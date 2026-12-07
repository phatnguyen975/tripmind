package places

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ErrInvalidParticipantID reports that a requested participant identifier is
// empty or not a canonical hyphenated UUID.
var ErrInvalidParticipantID = errors.New("invalid participant account id")

var participantIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// VisitHistoryStore reads distinct visited place IDs for a set of canonical
// participant account IDs.
type VisitHistoryStore interface {
	// ListVisitedPlaceIDsByAccounts returns distinct place IDs each requested
	// account has checked in at. Accounts without check-ins may be omitted
	// or mapped to an empty slice.
	ListVisitedPlaceIDsByAccounts(ctx context.Context, accountIDs []string) (map[string][]string, error)
}

// VisitHistoryReader supplies the distinct visited place IDs of requested run
// participants to Itinerary Planning in process. It is not exposed over HTTP;
// the caller owns run authorization.
type VisitHistoryReader struct {
	Store VisitHistoryStore
}

// Read returns a map keyed by canonical lowercase participant account ID,
// holding ascending-sorted distinct visited place IDs for each requested
// participant (always a non-nil empty slice when a participant has no
// check-ins). It carries no check-in times, visit counts, ratings or saved
// places.
func (r VisitHistoryReader) Read(ctx context.Context, participantIDs []string) (map[string][]string, error) {
	if r.Store == nil {
		return nil, errors.New("visit history store is not configured")
	}
	uniqueIDs, err := canonicalParticipantIDs(participantIDs)
	if err != nil {
		return nil, err
	}
	if len(uniqueIDs) == 0 {
		return map[string][]string{}, nil
	}
	stored, err := r.Store.ListVisitedPlaceIDsByAccounts(ctx, uniqueIDs)
	if err != nil {
		return nil, fmt.Errorf("list visited place ids: %w", err)
	}
	history := make(map[string][]string, len(uniqueIDs))
	for _, id := range uniqueIDs {
		history[id] = normalizePlaceIDs(stored[id])
	}
	return history, nil
}

func canonicalParticipantIDs(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(raw))
	unique := make([]string, 0, len(raw))
	for _, candidate := range raw {
		if !participantIDPattern.MatchString(candidate) {
			return nil, ErrInvalidParticipantID
		}
		id := strings.ToLower(candidate)
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	return unique, nil
}

func normalizePlaceIDs(raw []string) []string {
	if len(raw) == 0 {
		return []string{}
	}
	sorted := slices.Clone(raw)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}
