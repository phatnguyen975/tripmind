package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var (
	_ planning.SessionStartStore = PlanningSessions{}
	_ planning.SessionStore      = PlanningSessions{}
)

// PlanningSessions persists planning sessions and their events.
type PlanningSessions struct {
	Pool             *pgxpool.Pool
	AgentModeEnabled bool
	// OnAgentRunCancelled receives the evidence of each Agent run that a
	// committed cancellation or input change ends.
	OnAgentRunCancelled func(context.Context, planning.AgentRunEvidence)
	// OnEvent receives each planning event after its transaction commits.
	OnEvent func(context.Context, planning.SessionEvent)
}

// reportSessionEvents hands committed events to report, in order.
func reportSessionEvents(ctx context.Context, report func(context.Context, planning.SessionEvent), events ...planning.SessionEvent) {
	if report == nil {
		return
	}
	for _, event := range events {
		report(ctx, event)
	}
}

// appendEditEvents records the event of an accepted edit and the violations its
// evaluation observed, and returns the events that were stored.
func appendEditEvents(ctx context.Context, queries *planningsql.Queries, session pgtype.UUID, mode string, edit planning.SessionEdit, input, draft int64) ([]planning.SessionEvent, error) {
	at := pgtype.Timestamptz{Time: edit.At, Valid: true}
	if err := queries.AppendPlanningEvent(ctx, planningsql.AppendPlanningEventParams{
		SessionID: session, Kind: edit.Event, OccurredAt: at,
		InputRevision: input, DraftRevision: draft, Detail: []byte(`{}`),
	}); err != nil {
		return nil, err
	}
	event := planning.SessionEvent{
		SessionID: session.String(), Mode: mode, Kind: edit.Event, At: edit.At, InputRevision: input, DraftRevision: draft,
	}
	events := []planning.SessionEvent{event}
	stored, err := appendViolationsObserved(ctx, queries, session, event, edit.ViolationCodes)
	if stored != nil {
		events = append(events, *stored)
	}
	return events, err
}

// appendViolationsObserved records the violations observed at the revisions of
// cause. It returns nil when there are none or the pair already has the event.
func appendViolationsObserved(ctx context.Context, queries *planningsql.Queries, session pgtype.UUID, cause planning.SessionEvent, codes []string) (*planning.SessionEvent, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	detail, err := json.Marshal(map[string]any{"codes": codes})
	if err != nil {
		return nil, fmt.Errorf("encode violation codes: %w", err)
	}
	inserted, err := queries.AppendViolationsObserved(ctx, planningsql.AppendViolationsObservedParams{
		SessionID: session, OccurredAt: pgtype.Timestamptz{Time: cause.At, Valid: true},
		InputRevision: cause.InputRevision, DraftRevision: cause.DraftRevision, Detail: detail,
	})
	if err != nil || inserted == 0 {
		return nil, err
	}
	observed := cause
	observed.Kind, observed.Reason, observed.Codes = planning.EventViolationsObserved, "", codes
	return &observed, nil
}

// eventPlanningStarted is the kind of the event a start records.
const eventPlanningStarted = "planning_started"

// StartSession stores a new session and its planning_started event in one
// transaction. It takes the creator's account row FOR SHARE and rechecks that
// the account is still an active member, so a suspension that commits first
// denies the start. It then takes the creator's advisory lock, which orders
// concurrent starts of one creator, counts the open sessions and inserts only
// below the limit. The event carries no personal data.
func (s PlanningSessions) StartSession(ctx context.Context, session planning.NewSession) (planning.StoredSession, error) {
	creator, err := parseUUID(session.CreatorID)
	if err != nil {
		return planning.StoredSession{}, planning.ErrAccessDenied
	}
	request, err := json.Marshal(session.Request)
	if err != nil {
		return planning.StoredSession{}, fmt.Errorf("encode session request: %w", err)
	}
	draft, err := json.Marshal(session.Draft)
	if err != nil {
		return planning.StoredSession{}, fmt.Errorf("encode session draft: %w", err)
	}
	at := pgtype.Timestamptz{Time: session.At, Valid: true}
	var group pgtype.UUID
	if session.GroupID != nil {
		if group, err = parseUUID(*session.GroupID); err != nil {
			return planning.StoredSession{}, fmt.Errorf("group of the new session: %w", err)
		}
	}

	var stored planning.StoredSession
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := planningsql.New(tx)
		displayName, err := queries.LockEligibleCreator(ctx, creator)
		if errors.Is(err, pgx.ErrNoRows) {
			return planning.ErrAccessDenied
		}
		if err != nil {
			return err
		}
		if err := queries.LockOpenSessions(ctx, creator); err != nil {
			return err
		}
		open, err := queries.CountOpenPlanningSessions(ctx, creator)
		if err != nil {
			return err
		}
		if open >= int64(session.OpenLimit) {
			return planning.ErrOpenSessionLimit
		}
		id, err := queries.InsertPlanningSession(ctx, planningsql.InsertPlanningSessionParams{
			CreatorID: creator, GroupID: group, Mode: session.Mode, Request: request, Draft: draft, At: at,
		})
		if err != nil {
			return err
		}
		if err := queries.InsertPlanningEvent(ctx, planningsql.InsertPlanningEventParams{
			SessionID: id, SequenceNo: 1, Kind: eventPlanningStarted, OccurredAt: at,
			InputRevision: 1, DraftRevision: 1, Detail: []byte(`{}`),
		}); err != nil {
			return err
		}
		stored = planning.StoredSession{ID: id.String(), CreatorDisplayName: displayName}
		return nil
	})
	switch {
	case errors.Is(err, planning.ErrAccessDenied), errors.Is(err, planning.ErrOpenSessionLimit):
		return planning.StoredSession{}, err
	case err != nil:
		return planning.StoredSession{}, fmt.Errorf("start planning session: %w", err)
	}
	reportSessionEvents(ctx, s.OnEvent, planning.SessionEvent{
		SessionID: stored.ID, Mode: session.Mode, Kind: eventPlanningStarted, At: session.At, InputRevision: 1, DraftRevision: 1,
	})
	return stored, nil
}

// FindSession returns the creator's session, or planning.ErrSessionNotFound
// for any other session and a missing one alike.
func (s PlanningSessions) FindSession(ctx context.Context, creatorID, sessionID string) (planning.SessionRecord, error) {
	return s.find(ctx, planningsql.New(s.Pool), creatorID, sessionID)
}

func (s PlanningSessions) find(ctx context.Context, queries *planningsql.Queries, creatorID, sessionID string) (planning.SessionRecord, error) {
	creator, err := parseUUID(creatorID)
	if err != nil {
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	}
	id, err := parseUUID(sessionID)
	if err != nil {
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	}
	row, err := queries.FindPlanningSession(ctx, planningsql.FindPlanningSessionParams{
		SessionID: id, CreatorID: creator, IncludeAgent: s.AgentModeEnabled,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	}
	if err != nil {
		return planning.SessionRecord{}, fmt.Errorf("find planning session: %w", err)
	}
	record := planning.SessionRecord{
		ID: row.ID.String(), CreatorID: row.CreatorID.String(), CreatorDisplayName: row.CreatorDisplayName,
		Mode: row.Mode, State: row.State, InputRevision: row.InputRevision, DraftRevision: row.DraftRevision,
		CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
	}
	if row.GroupID.Valid {
		group := row.GroupID.String()
		record.GroupID = &group
	}
	if row.ScheduleID.Valid {
		schedule := row.ScheduleID.String()
		record.ScheduleID = &schedule
	}
	if row.CurrentRunID.Valid {
		run := row.CurrentRunID.String()
		record.CurrentRunID = &run
	}
	if row.DraftRunID.Valid {
		run := row.DraftRunID.String()
		record.DraftRunID = &run
	}
	if err := json.Unmarshal(row.Request, &record.Request); err != nil {
		return planning.SessionRecord{}, fmt.Errorf("decode the request of session %s: %w", record.ID, err)
	}
	record.Draft = planning.DraftDocument{V: 1, Itinerary: []planning.DraftDate{}}
	if row.Draft != nil {
		if err := json.Unmarshal(row.Draft, &record.Draft); err != nil {
			return planning.SessionRecord{}, fmt.Errorf("decode the draft of session %s: %w", record.ID, err)
		}
	}
	return record, nil
}

// ListOpenSessions returns up to limit of the creator's open sessions after a
// position, most recently updated first and then by identifier.
func (s PlanningSessions) ListOpenSessions(ctx context.Context, creatorID string, after *planning.ListPosition, limit int) ([]planning.SessionListItem, error) {
	creator, err := parseUUID(creatorID)
	if err != nil {
		return nil, fmt.Errorf("creator of the list: %w", err)
	}
	params := planningsql.ListOpenPlanningSessionsParams{
		CreatorID: creator, PageSize: int32(limit), IncludeAgent: s.AgentModeEnabled,
	}
	if s.AgentModeEnabled {
		groupIDs, err := (TravelGroups{Pool: s.Pool}).MemberGroupIDs(ctx, creatorID)
		if err != nil {
			return nil, err
		}
		for _, groupID := range groupIDs {
			id, err := parseUUID(groupID)
			if err != nil {
				return nil, err
			}
			params.AgentGroupIds = append(params.AgentGroupIds, id)
		}
	}
	if after != nil {
		if params.AfterID, err = parseUUID(after.ID); err != nil {
			return nil, fmt.Errorf("position of the list: %w", err)
		}
		params.AfterUpdatedAt = pgtype.Timestamptz{Time: after.UpdatedAt, Valid: true}
	}
	rows, err := planningsql.New(s.Pool).ListOpenPlanningSessions(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list open planning sessions: %w", err)
	}
	items := make([]planning.SessionListItem, len(rows))
	for i, row := range rows {
		items[i] = planning.SessionListItem{ID: row.ID.String(), Mode: row.Mode, StartDate: row.StartDate, EndDate: row.EndDate, UpdatedAt: row.UpdatedAt.Time}
		if row.GroupID.Valid && row.GroupName != nil {
			items[i].Group = &planning.StartedGroup{ID: row.GroupID.String(), Name: *row.GroupName}
		}
	}
	return items, nil
}

// CancelSession cancels the creator's open session in one conditional update
// and returns it. When the update changes nothing, a read tells a session that
// is not the creator's or does not exist (planning.ErrSessionNotFound) from
// one that is not open (*planning.SessionClosedError).
func (s PlanningSessions) CancelSession(ctx context.Context, creatorID, sessionID string, at time.Time) (planning.SessionRecord, error) {
	creator, err := parseUUID(creatorID)
	if err != nil {
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	}
	id, err := parseUUID(sessionID)
	if err != nil {
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	}
	var record planning.SessionRecord
	var cancelled []planning.AgentRunEvidence
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := planningsql.New(tx)
		var agent bool
		if s.AgentModeEnabled {
			before, err := s.find(ctx, queries, creatorID, sessionID)
			if err != nil {
				return err
			}
			agent = before.Mode == planning.AgentMode
			if agent {
				if err := lockAgentWorkspaceWriter(ctx, tx, queries, before, creator); err != nil {
					return err
				}
			}
		}
		_, err := queries.CancelPlanningSession(ctx, planningsql.CancelPlanningSessionParams{SessionID: id, CreatorID: creator})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		found, findErr := s.find(ctx, queries, creatorID, sessionID)
		if findErr != nil {
			return findErr
		}
		if errors.Is(err, pgx.ErrNoRows) {
			if found.State == planning.StateOpen {
				return fmt.Errorf("planning session %s is open but was not cancelled", found.ID)
			}
			return &planning.SessionClosedError{State: found.State, ScheduleID: found.ScheduleID}
		}
		if agent {
			if cancelled, err = cancelPendingAgentRuns(ctx, queries, id, pgtype.UUID{},
				pgtype.Timestamptz{Time: at, Valid: true}, "cancelled"); err != nil {
				return err
			}
		}
		record = found
		return nil
	})
	var closed *planning.SessionClosedError
	switch {
	case errors.Is(err, planning.ErrSessionNotFound), errors.Is(err, planning.ErrAccessDenied), errors.As(err, &closed):
		return planning.SessionRecord{}, err
	case err != nil:
		return planning.SessionRecord{}, fmt.Errorf("cancel planning session: %w", err)
	}
	reportCancelledRuns(ctx, s.OnAgentRunCancelled, cancelled)
	return record, nil
}

// EditSession applies an accepted change of an open session in one
// transaction. One conditional update on the revision the client edited
// advances the revisions and replaces the documents, and the row stays locked,
// so the events that follow take consecutive sequence numbers. A change that
// names the draft revision it was evaluated against also needs that one to be
// current. When the update
// changes nothing, a read tells a session that is not the creator's or does not
// exist (planning.ErrSessionNotFound) from one that is not open
// (*planning.SessionClosedError) and from a revision that is no longer current
// (planning.ErrRevisionStale, with the current record).
func (s PlanningSessions) EditSession(ctx context.Context, edit planning.SessionEdit) (planning.SessionRecord, error) {
	creator, err := parseUUID(edit.CreatorID)
	if err != nil {
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	}
	id, err := parseUUID(edit.SessionID)
	if err != nil {
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	}
	params := planningsql.EditPlanningSessionParams{
		SessionID: id, CreatorID: creator, Basis: string(edit.Basis), Expected: edit.ExpectedRevision,
		At: pgtype.Timestamptz{Time: edit.At, Valid: true},
	}
	if edit.ExpectedDraftRevision != 0 {
		params.ExpectedDraft = &edit.ExpectedDraftRevision
	}
	if edit.ExpectedInputRevision != 0 {
		params.ExpectedInput = &edit.ExpectedInputRevision
	}
	if edit.Request != nil {
		if params.Request, err = json.Marshal(edit.Request); err != nil {
			return planning.SessionRecord{}, fmt.Errorf("encode session request: %w", err)
		}
	}
	if edit.Draft != nil {
		if params.Draft, err = json.Marshal(edit.Draft); err != nil {
			return planning.SessionRecord{}, fmt.Errorf("encode session draft: %w", err)
		}
	}
	if edit.AdvanceInput {
		params.InputStep = 1
	}
	if edit.AdvanceDraft {
		params.DraftStep = 1
	}

	var events []planning.SessionEvent
	var record planning.SessionRecord
	var current *planning.SessionRecord
	var cancelled []planning.AgentRunEvidence
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := planningsql.New(tx)
		agentEdit := false
		if s.AgentModeEnabled {
			before, err := s.find(ctx, queries, edit.CreatorID, edit.SessionID)
			if err != nil {
				return err
			}
			agentEdit = before.Mode == planning.AgentMode
			if agentEdit {
				if err := lockAgentWorkspaceWriter(ctx, tx, queries, before, creator); err != nil {
					return err
				}
			}
		}
		revisions, err := queries.EditPlanningSession(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			found, findErr := s.find(ctx, queries, edit.CreatorID, edit.SessionID)
			if findErr != nil {
				return findErr
			}
			if found.State != planning.StateOpen {
				return &planning.SessionClosedError{State: found.State, ScheduleID: found.ScheduleID}
			}
			current = &found
			return planning.ErrRevisionStale
		}
		if err != nil {
			return err
		}
		if agentEdit && edit.AdvanceInput {
			if cancelled, err = cancelPendingAgentRuns(ctx, queries, id, pgtype.UUID{}, params.At, "inputsChanged"); err != nil {
				return err
			}
		}
		if record, err = s.find(ctx, queries, edit.CreatorID, edit.SessionID); err != nil {
			return err
		}
		events, err = appendEditEvents(ctx, queries, id, record.Mode, edit, revisions.InputRevision, revisions.DraftRevision)
		return err
	})
	var closed *planning.SessionClosedError
	switch {
	case errors.Is(err, planning.ErrRevisionStale):
		return *current, planning.ErrRevisionStale
	case errors.Is(err, planning.ErrSessionNotFound), errors.As(err, &closed):
		return planning.SessionRecord{}, err
	case err != nil:
		return planning.SessionRecord{}, fmt.Errorf("edit planning session: %w", err)
	}
	reportSessionEvents(ctx, s.OnEvent, events...)
	reportCancelledRuns(ctx, s.OnAgentRunCancelled, cancelled)
	return record, nil
}

// lockAgentWorkspaceWriter checks current account and group authority in the
// shared write order, before the workspace row is locked.
func lockAgentWorkspaceWriter(ctx context.Context, tx pgx.Tx, q *planningsql.Queries, session planning.SessionRecord, creator pgtype.UUID) error {
	if _, err := q.LockEligibleCreator(ctx, creator); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return planning.ErrAccessDenied
		}
		return err
	}
	if session.GroupID == nil {
		return nil
	}
	_, err := LockedGroupPlanningInputs(ctx, tx, *session.GroupID, session.CreatorID)
	if errors.Is(err, groups.ErrGroupNotFound) {
		return planning.ErrSessionNotFound
	}
	return err
}
