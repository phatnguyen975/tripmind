package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// LockAgentAdmissionPublications takes the publication locks before the caller
// locks accounts, group and workspace. The caller must verify the workspace
// revision under lock before using the pins in a new admission. Use a read
// committed transaction so a publication that won the lock is visible.
func LockAgentAdmissionPublications(ctx context.Context, tx pgx.Tx, request planning.RequestDocument, admittedAt time.Time) (planning.AgentPublicationPins, error) {
	years, err := planning.AgentAdmissionYears(request, admittedAt)
	if err != nil {
		return planning.AgentPublicationPins{}, err
	}
	q := planningsql.New(tx)
	if err := lockPlanningPublications(ctx, q, years); err != nil {
		return planning.AgentPublicationPins{}, fmt.Errorf("lock admission publications: %w", err)
	}
	facts := places.PlanningFacts{Store: PlaceCatalog{tx: tx}}
	checked, err := facts.Read(ctx, places.PlanningFactsRequest{PlaceIDs: []string{request.StartingPlaceID}})
	if errors.Is(err, places.ErrUnavailable) {
		return planning.AgentPublicationPins{}, planning.ErrReleaseUnavailable
	}
	if err != nil {
		return planning.AgentPublicationPins{}, fmt.Errorf("read checked release for admission: %w", err)
	}
	requested := make([]int32, len(years))
	for i, year := range years {
		requested[i] = int32(year)
	}
	calendarRows, err := q.ListActiveHolidayCalendars(ctx, requested)
	if err != nil {
		return planning.AgentPublicationPins{}, fmt.Errorf("read active calendars for admission: %w", err)
	}
	_, available := checked.Places[request.StartingPlaceID]
	pins := planning.AgentPublicationPins{
		CheckedReleaseID: checked.Release.ID, StartingPlaceAvailable: available,
		Calendars: make([]planning.AgentCalendarPin, 0, len(calendarRows)),
	}
	for _, row := range calendarRows {
		pins.Calendars = append(pins.Calendars, planning.AgentCalendarPin{Year: int(row.CalendarYear), ReleaseID: row.ID.String()})
	}
	return pins, nil
}

// LockAgentAdmissionParty reads only the selected accounts and their authorized
// group caps, holding the ordered account locks before the group lock.
func LockAgentAdmissionParty(ctx context.Context, tx pgx.Tx, session planning.SessionRecord) (planning.AgentAdmissionParty, error) {
	creator, err := parseUUID(session.CreatorID)
	if err != nil {
		return planning.AgentAdmissionParty{}, planning.ErrAccessDenied
	}
	accounts := make([]pgtype.UUID, 1, len(session.Request.ParticipantIDs)+1)
	accounts[0] = creator
	selectedIDs := make(map[string]bool, len(session.Request.ParticipantIDs))
	for _, selected := range session.Request.ParticipantIDs {
		id, err := parseUUID(selected)
		if err != nil {
			// Snapshot validation rejects unresolvable selections after the
			// creator and group have been authorized.
			continue
		}
		accounts = append(accounts, id)
		selectedIDs[id.String()] = true
	}
	rows, err := planningsql.New(tx).LockPlanningAccounts(ctx, accounts)
	if err != nil {
		return planning.AgentAdmissionParty{}, fmt.Errorf("lock admission accounts: %w", err)
	}
	active := make(map[string]bool, len(rows))
	for _, row := range rows {
		active[row.ID.String()] = row.Eligible
	}
	if !active[creator.String()] {
		return planning.AgentAdmissionParty{}, planning.ErrAccessDenied
	}

	party := planning.AgentAdmissionParty{Participants: make(map[string]*int64)}
	if session.GroupID == nil {
		if selectedIDs[creator.String()] {
			party.Participants[creator.String()] = nil
		}
		return party, nil
	}
	group, err := LockedGroupPlanningInputs(ctx, tx, *session.GroupID, session.CreatorID)
	if errors.Is(err, groups.ErrGroupNotFound) {
		return planning.AgentAdmissionParty{}, planning.ErrGroupNotFound
	}
	if err != nil {
		return planning.AgentAdmissionParty{}, err
	}
	party.GroupBudgetVnd = group.GroupBudgetVnd
	for _, member := range group.Members {
		if member.Eligible && selectedIDs[member.AccountID] && active[member.AccountID] {
			party.Participants[member.AccountID] = member.PersonalCapVnd
		}
	}
	return party, nil
}
