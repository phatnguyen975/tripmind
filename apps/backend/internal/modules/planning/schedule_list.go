package planning

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// MemberGroupsSource reads the groups an actor currently belongs to as an
// eligible member. It is bound to groups.GroupPlanning, so Itinerary Planning
// never reads group memberships itself.
type MemberGroupsSource interface {
	EligibleGroupIDs(ctx context.Context, actor Actor) ([]string, error)
}

// ScheduleListQuery selects a page of the saved schedules the actor can read.
type ScheduleListQuery struct {
	Limit int
	// After is the position the previous page ended at, or nil for the first
	// page. Its time is the Save time of the last schedule on that page.
	After *ListPosition
	// GroupID limits the list to one group's schedules, in canonical form. It
	// is empty for no filter.
	GroupID string
}

// ScheduleListRequest is what the store reads: the schedules the account
// created without a group when IncludeIndividual is set, and the schedules of
// each listed group, after a position, newest saved first and then by
// identifier, at most Limit of them.
type ScheduleListRequest struct {
	AccountID         string
	GroupIDs          []string
	IncludeIndividual bool
	After             *ListPosition
	Limit             int
}

// ScheduleListRow is one schedule of the list as stored: its current revision
// and the travelers with their accepted estimates.
type ScheduleListRow struct {
	ID                 string
	GroupID            *string
	Mode               string
	SavedAt            time.Time
	CreatorDisplayName string
	StartDate          string
	EndDate            string
	// BudgetVnd is the budget at acceptance.
	BudgetVnd    int64
	Participants []StoredParticipant
}

// ScheduleSummary is one saved schedule of the list.
type ScheduleSummary struct {
	ID                 string
	Mode               string
	Scope              TripMode
	Group              *StartedGroup
	StartDate          LocalDate
	EndDate            LocalDate
	CreatorDisplayName string
	SavedAt            time.Time
	// BudgetStatus is nil for an individual schedule.
	BudgetStatus *BudgetStatus
}

// SchedulePage is one page of the list.
type SchedulePage struct {
	Items []ScheduleSummary
	// NextCursor is empty on the last page.
	NextCursor string
}

// groupOfPage is what a page reads once for a group: its name and the budget
// status inputs, or the fact that Travel Groups refused the viewer.
type groupOfPage struct {
	group   StartedGroup
	limits  GroupInputs
	refused bool
}

// List returns a page of the saved schedules the actor can read: the schedules
// they created without a group and the schedules of the groups they currently
// belong to as an eligible member, newest saved first and then by identifier.
// The groups come from Travel Groups, so planning never reads memberships. A
// filter on a group the actor does not belong to is an empty page, whether or
// not the group exists. The name and the current budget status of each distinct
// group on the page are read once through Travel Groups; a group that refuses
// the actor during the request has its entries left out. The list never reads a
// checked release and never returns a cap.
func (s Saves) List(ctx context.Context, actor Actor, query ScheduleListQuery) (SchedulePage, error) {
	if !Eligible(actor) {
		return SchedulePage{}, ErrAccessDenied
	}
	if s.Store == nil || s.MemberGroups == nil || s.Choices == nil || s.Evaluator.Groups == nil {
		return SchedulePage{}, errors.New("planning schedule list sources are not configured")
	}
	limit := min(max(query.Limit, MinListLimit), MaxListLimit)
	if query.Limit < MinListLimit {
		limit = DefaultListLimit
	}
	memberOf, err := s.MemberGroups.EligibleGroupIDs(ctx, actor)
	if err != nil {
		return SchedulePage{}, fmt.Errorf("read the groups of the viewer: %w", err)
	}
	request := ScheduleListRequest{AccountID: actor.AccountID, GroupIDs: memberOf, IncludeIndividual: true, After: query.After, Limit: limit + 1}
	if query.GroupID != "" {
		filter, valid := canonicalSessionID(query.GroupID)
		if !valid || !slices.Contains(memberOf, filter) {
			return SchedulePage{Items: []ScheduleSummary{}}, nil
		}
		request.GroupIDs, request.IncludeIndividual = []string{filter}, false
	}

	// One more than a page holds tells whether another page follows.
	rows, err := s.Store.ListSchedules(ctx, request)
	if err != nil {
		return SchedulePage{}, fmt.Errorf("list schedules: %w", err)
	}
	more := len(rows) > limit
	rows = rows[:min(len(rows), limit)]
	page := SchedulePage{Items: make([]ScheduleSummary, 0, len(rows))}
	if more {
		last := rows[len(rows)-1]
		page.NextCursor = EncodeListCursor(ListPosition{UpdatedAt: last.SavedAt, ID: last.ID})
	}

	groupsOnPage := map[string]groupOfPage{}
	for _, row := range rows {
		summary := ScheduleSummary{ID: row.ID, Mode: row.Mode, Scope: IndividualTrip, CreatorDisplayName: row.CreatorDisplayName, SavedAt: row.SavedAt.UTC()}
		if summary.StartDate, err = parseLocalDate(row.StartDate); err != nil {
			return SchedulePage{}, fmt.Errorf("first date of schedule %s: %w", row.ID, err)
		}
		if summary.EndDate, err = parseLocalDate(row.EndDate); err != nil {
			return SchedulePage{}, fmt.Errorf("last date of schedule %s: %w", row.ID, err)
		}
		if row.GroupID != nil {
			read, seen := groupsOnPage[*row.GroupID]
			if !seen {
				if read, err = s.readGroupOfPage(ctx, actor, *row.GroupID); err != nil {
					return SchedulePage{}, err
				}
				groupsOnPage[*row.GroupID] = read
			}
			if read.refused {
				continue
			}
			participants := make([]ScheduleParticipant, len(row.Participants))
			for i, participant := range row.Participants {
				participants[i] = ScheduleParticipant{ID: ParticipantID(participant.AccountID), DisplayName: participant.DisplayName, EstimateVnd: Vnd(participant.EstimateVnd)}
			}
			status := CurrentBudgetStatus(participants, read.limits, row.BudgetVnd)
			group := read.group
			summary.Scope, summary.Group, summary.BudgetStatus = GroupTrip, &group, &status
		}
		page.Items = append(page.Items, summary)
	}
	return page, nil
}

// readGroupOfPage reads a group's name and its current limits for the actor,
// once. A refusal by Travel Groups is not an error: the actor is no longer a
// member, so the group's entries are left out of the page.
func (s Saves) readGroupOfPage(ctx context.Context, actor Actor, groupID string) (groupOfPage, error) {
	choices, err := s.Choices.Read(ctx, actor, groupID)
	if errors.Is(err, ErrGroupNotFound) {
		return groupOfPage{refused: true}, nil
	}
	if err != nil {
		return groupOfPage{}, fmt.Errorf("read the group %s of the list: %w", groupID, err)
	}
	limits, err := s.Evaluator.Groups.Read(ctx, actor, groupID)
	if errors.Is(err, ErrGroupNotFound) {
		return groupOfPage{refused: true}, nil
	}
	if err != nil {
		return groupOfPage{}, fmt.Errorf("read the limits of the group %s of the list: %w", groupID, err)
	}
	return groupOfPage{group: StartedGroup{ID: choices.GroupID, Name: choices.Name}, limits: limits}, nil
}
