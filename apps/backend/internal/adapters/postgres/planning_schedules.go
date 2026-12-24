package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var _ planning.ScheduleStore = PlanningSchedules{}

// SavePoint names a place in a Save transaction where a test can pause it or
// make it fail.
type SavePoint string

const (
	// SavePointAfterValidation is reached when a Save, whose submission was
	// evaluated and found valid, is about to start its transaction.
	SavePointAfterValidation SavePoint = "after-validation"
	// SavePointAfterReplayCheck is reached once a Save's replay pre-check found
	// no mapping for its key, before the transaction starts.
	SavePointAfterReplayCheck SavePoint = "after-replay-check"
	// SavePointAfterCommit is reached when a Save's transaction has committed and
	// the response is still to be built. The hook's error is ignored here: there
	// is nothing left to fail.
	SavePointAfterCommit SavePoint = "after-commit"
	// SavePointAfterLocks is reached once the Save holds all of its locks.
	SavePointAfterLocks SavePoint = "after-locks"
	// SavePointBeforeReplayMapping is reached after the schedule rows are
	// written and before the replay mapping is.
	SavePointBeforeReplayMapping SavePoint = "before-replay-mapping"
	// SavePointBeforePointerAdvance is reached after successor revision rows
	// are inserted and before schedules.current_revision_no is advanced.
	SavePointBeforePointerAdvance SavePoint = "before-pointer-advance"
)

// The kinds of event a Save records.
const (
	eventSaveAccepted = "save_accepted"
	eventSaveRejected = "save_rejected"
)

// publicationScopeChecked is the publication lock scope of the checked data.
// A holiday calendar's scope is its year.
const publicationScopeChecked = 0

const (
	// maxKeyRetries is how often a Save transaction runs again when a concurrent
	// Save binds its key first: once, which resolves to a replay or a refusal.
	maxKeyRetries = 1
	// maxTransientRetries is how often a Save transaction runs again after a
	// deadlock or a serialization failure, with a growing pause between runs
	// (transientPause, twice and three times that). The retries are bounded by
	// this count and stop when the request's context is cancelled. No operation
	// deadline is configured for the request, so the count is the bound.
	maxTransientRetries = 3
	// transientPause is the pause before the first such retry.
	transientPause = 20 * time.Millisecond
)

// Retryable SQLSTATE classes of a transaction that lost to another one.
const (
	sqlStateDeadlock             = "40P01"
	sqlStateSerializationFailure = "40001"
)

// retryable reports a transaction that failed because it lost to another one and
// can run again from the start.
func retryable(err error) bool {
	var failure *pgconn.PgError
	return errors.As(err, &failure) && (failure.Code == sqlStateDeadlock || failure.Code == sqlStateSerializationFailure)
}

// errSaveKeyLost reports that a concurrent Save bound the key between this
// transaction's check and its insert. The transaction rolls back and runs again.
var errSaveKeyLost = errors.New("a concurrent Save bound the key first")

// PlanningSchedules persists accepted schedules.
type PlanningSchedules struct {
	Pool *pgxpool.Pool
	// Hook is called at each SavePoint of a Save transaction, and a non-nil
	// error from it fails the transaction. It exists for tests, has no route and
	// no setting, and the composition root never sets it.
	Hook func(ctx context.Context, point SavePoint) error
	// OnAgentRunCancelled receives the evidence of each Agent run that a
	// committed Save ends.
	OnAgentRunCancelled func(context.Context, planning.AgentRunEvidence)
	// OnEvent receives each planning event after its transaction commits.
	OnEvent func(context.Context, planning.SessionEvent)
}

func (s PlanningSchedules) reach(ctx context.Context, point SavePoint) error {
	if s.Hook == nil {
		return nil
	}
	return s.Hook(ctx, point)
}

// SaveSchedule runs one Save in a single transaction. It takes the shared
// publication locks for the checked data and for every civil year the trip
// covers, in ascending order. It then takes the account rows of the creator and
// every participant FOR SHARE, ordered by ID, which also rechecks that the
// creator is still an active member, and, for a group trip, the group row FOR
// UPDATE through the Travel Groups locked read, and last the session row FOR
// UPDATE. With those held it reads the session and hands it, with the release
// facts and calendars and the group's limits read on this transaction, to
// decide.
// What decide returns is inserted: the schedule and its first revision, the
// participants, the stops, the options, the calendar uses and the replay
// mapping. The session moves to saved and the save_accepted event is recorded
// in the same transaction, so a failure anywhere leaves nothing.
func (s PlanningSchedules) SaveSchedule(ctx context.Context, command planning.SaveCommand, decide planning.DecideSave) (planning.SavedSchedule, error) {
	creator, err := parseUUID(command.CreatorID)
	if err != nil {
		return planning.SavedSchedule{}, planning.ErrAccessDenied
	}
	session, err := parseUUID(command.SessionID)
	if err != nil {
		return planning.SavedSchedule{}, planning.ErrSessionNotFound
	}
	accounts := make([]pgtype.UUID, len(command.AccountIDs))
	for i, id := range command.AccountIDs {
		if accounts[i], err = parseUUID(id); err != nil {
			return planning.SavedSchedule{}, fmt.Errorf("account identifier: %w", err)
		}
	}
	if err := s.reach(ctx, SavePointAfterValidation); err != nil {
		return planning.SavedSchedule{}, err
	}
	keyRetries, transientRetries := 0, 0
	for {
		saved, err := s.saveOnce(ctx, command, decide, creator, session, accounts)
		switch {
		case errors.Is(err, errSaveKeyLost) && keyRetries < maxKeyRetries:
			keyRetries++
		case retryable(err) && transientRetries < maxTransientRetries:
			transientRetries++
			select {
			case <-time.After(time.Duration(transientRetries) * transientPause):
			case <-ctx.Done():
				return planning.SavedSchedule{}, err
			}
		default:
			return saved, err
		}
	}
}

// saveOnce runs one attempt of the Save transaction.
func (s PlanningSchedules) saveOnce(ctx context.Context, command planning.SaveCommand, decide planning.DecideSave, creator, session pgtype.UUID, accounts []pgtype.UUID) (planning.SavedSchedule, error) {
	var saved planning.SavedSchedule
	var committed saveEvidence
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := planningsql.New(tx)
		if err := lockPlanningPublications(ctx, queries, command.CoveredYears); err != nil {
			return err
		}
		locked, err := queries.LockPlanningAccounts(ctx, accounts)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(locked, func(row planningsql.LockPlanningAccountsRow) bool { return row.ID == creator && row.Eligible }) {
			return planning.ErrAccessDenied
		}
		var group *planning.GroupInputs
		if command.GroupID != nil {
			inputs, err := LockedGroupPlanningInputs(ctx, tx, *command.GroupID, command.CreatorID)
			if errors.Is(err, groups.ErrGroupNotFound) {
				return planning.ErrGroupNotFound
			} else if err != nil {
				return err
			}
			group = planningGroupInputs(inputs)
		}
		if _, err := queries.LockPlanningSession(ctx, planningsql.LockPlanningSessionParams{SessionID: session, CreatorID: creator}); errors.Is(err, pgx.ErrNoRows) {
			return planning.ErrSessionNotFound
		} else if err != nil {
			return err
		}
		record, err := s.find(ctx, queries, command.CreatorID, command.SessionID)
		if err != nil {
			return err
		}
		if err := s.reach(ctx, SavePointAfterLocks); err != nil {
			return err
		}
		// The key is resolved again under the session lock: a Save that committed
		// while this one waited has bound it.
		mapping, err := queries.GetScheduleSaveRequest(ctx, planningsql.GetScheduleSaveRequestParams{ActorID: creator, SaveKey: command.SaveKey})
		if err == nil {
			if !saveMapping(mapping).Matches(command.RequestDigest) {
				return &planning.KeyReusedError{Session: record}
			}
			saved = planning.SavedSchedule{ScheduleID: mapping.ScheduleID.String(), RevisionNo: int64(mapping.RevisionNo), Replayed: true}
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		confirmed, err := suppliedSelectionConfirmed(ctx, queries, record)
		if err != nil {
			return err
		}
		accepted, err := decide(ctx, planning.LockedSave{
			Session: record, SuppliedSelectionConfirmed: confirmed,
			Evidence: planning.Evidence{
				Releases:  places.PlanningFacts{Store: PlaceCatalog{tx: tx}},
				Calendars: PlanningCalendars{tx: tx},
			},
			Group: group,
		})
		if err != nil {
			return err
		}
		if err := s.insertAccepted(ctx, tx, command, creator, session, accepted, &committed); err != nil {
			return err
		}
		saved = planning.SavedSchedule{ScheduleID: accepted.ScheduleID}
		return nil
	})
	if err != nil {
		switch {
		case errors.Is(err, planning.ErrAccessDenied), errors.Is(err, planning.ErrSessionNotFound), errors.Is(err, planning.ErrGroupNotFound), errors.Is(err, errSaveKeyLost):
			return planning.SavedSchedule{}, err
		}
		return planning.SavedSchedule{}, fmt.Errorf("save schedule: %w", err)
	}
	reportSessionEvents(ctx, s.OnEvent, committed.events...)
	reportCancelledRuns(ctx, s.OnAgentRunCancelled, committed.cancelled)
	_ = s.reach(ctx, SavePointAfterCommit)
	return saved, nil
}

// FindSaveRequest returns the accepted Save the creator's key is bound to. A key
// that is not bound is the replay pre-check passing.
func (s PlanningSchedules) FindSaveRequest(ctx context.Context, creatorID, key string) (planning.SaveMapping, bool, error) {
	creator, err := parseUUID(creatorID)
	if err != nil {
		return planning.SaveMapping{}, false, planning.ErrAccessDenied
	}
	row, err := planningsql.New(s.Pool).GetScheduleSaveRequest(ctx, planningsql.GetScheduleSaveRequestParams{ActorID: creator, SaveKey: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return planning.SaveMapping{}, false, s.reach(ctx, SavePointAfterReplayCheck)
	} else if err != nil {
		return planning.SaveMapping{}, false, fmt.Errorf("read the save key: %w", err)
	}
	return saveMapping(row), true, nil
}

// saveMapping is the stored binding of a key as the module sees it. The column
// holds exactly 32 bytes.
func saveMapping(row planningsql.GetScheduleSaveRequestRow) planning.SaveMapping {
	mapping := planning.SaveMapping{ScheduleID: row.ScheduleID.String(), RevisionNo: int64(row.RevisionNo)}
	copy(mapping.RequestDigest[:], row.RequestDigest)
	return mapping
}

// RecordRejectedSave records a rejected Save in a transaction of its own. It
// takes the session row FOR UPDATE, which orders its sequence number after the
// session's other writers, and writes nothing unless the session is still open.
// The session row itself is not changed. A violation the Save observed is
// recorded once for its revision pair.
func (s PlanningSchedules) RecordRejectedSave(ctx context.Context, rejected planning.RejectedSave) error {
	creator, err := parseUUID(rejected.CreatorID)
	if err != nil {
		return fmt.Errorf("creator identifier: %w", err)
	}
	session, err := parseUUID(rejected.SessionID)
	if err != nil {
		return fmt.Errorf("session identifier: %w", err)
	}
	detail := map[string]any{"reason": rejected.Reason}
	if rejected.Codes != nil {
		detail["codes"] = rejected.Codes
	}
	rejection, err := json.Marshal(detail)
	if err != nil {
		return fmt.Errorf("encode the rejection: %w", err)
	}
	at := pgtype.Timestamptz{Time: rejected.At, Valid: true}
	var events []planning.SessionEvent
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := planningsql.New(tx)
		state, err := queries.LockPlanningSession(ctx, planningsql.LockPlanningSessionParams{SessionID: session, CreatorID: creator})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && state != string(planning.StateOpen)) {
			return nil
		} else if err != nil {
			return err
		}
		if err := queries.AppendPlanningEvent(ctx, planningsql.AppendPlanningEventParams{
			SessionID: session, Kind: eventSaveRejected, OccurredAt: at,
			InputRevision: rejected.InputRevision, DraftRevision: rejected.DraftRevision, Detail: rejection,
		}); err != nil {
			return err
		}
		event := planning.SessionEvent{
			SessionID: session.String(), Kind: eventSaveRejected, At: rejected.At,
			InputRevision: rejected.InputRevision, DraftRevision: rejected.DraftRevision,
			Reason: rejected.Reason, Codes: rejected.Codes,
		}
		events = append(events, event)
		observed, err := appendViolationsObserved(ctx, queries, session, event, rejected.ObservedCodes)
		if observed != nil {
			events = append(events, *observed)
		}
		return err
	})
	if err != nil {
		return err
	}
	reportSessionEvents(ctx, s.OnEvent, events...)
	return nil
}

// planningGroupInputs maps the locked Travel Groups read to the group inputs of
// Itinerary Planning.
func planningGroupInputs(inputs groups.PlanningInputs) *planning.GroupInputs {
	out := &planning.GroupInputs{GroupBudgetVnd: inputs.GroupBudgetVnd, Members: make([]planning.GroupMember, len(inputs.Members))}
	for i, member := range inputs.Members {
		out.Members[i] = planning.GroupMember{
			AccountID: member.AccountID, DisplayName: member.DisplayName, Eligible: member.Eligible, PersonalCapVnd: member.PersonalCapVnd,
		}
	}
	return out
}

// find reads the creator's session on the queries' connection. It reads a
// session of either mode: the caller decided who may reach it before the
// transaction started.
func (s PlanningSchedules) find(ctx context.Context, queries *planningsql.Queries, creatorID, sessionID string) (planning.SessionRecord, error) {
	return PlanningSessions{Pool: s.Pool, AgentModeEnabled: true}.find(ctx, queries, creatorID, sessionID)
}

// suppliedSelectionConfirmed reports whether the selection revision that the
// draft's provenance names is confirmed for the session's draft run. A confirmed
// revision never changes, so it is read without a lock of its own.
func suppliedSelectionConfirmed(ctx context.Context, queries *planningsql.Queries, record planning.SessionRecord) (bool, error) {
	provenance := record.Draft.Provenance
	if provenance == nil || record.DraftRunID == nil {
		return false, nil
	}
	run, err := parseUUID(*record.DraftRunID)
	if err != nil {
		return false, fmt.Errorf("draft run identifier: %w", err)
	}
	selection, err := queries.ReadAgentCandidateSelection(ctx, planningsql.ReadAgentCandidateSelectionParams{
		RunID: run, SelectionRevision: provenance.SelectionRevision,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return selection.Confirmed, err
}

// saveEvidence is what a Save reports once it commits: its planning events and
// the Agent runs it ended.
type saveEvidence struct {
	events    []planning.SessionEvent
	cancelled []planning.AgentRunEvidence
}

// insertAccepted stores an accepted Save and sets evidence to what it reports.
func (s PlanningSchedules) insertAccepted(ctx context.Context, tx pgx.Tx, command planning.SaveCommand, creator, session pgtype.UUID, accepted planning.AcceptedSchedule, evidence *saveEvidence) error {
	queries := planningsql.New(tx)
	schedule, err := parseUUID(accepted.ScheduleID)
	if err != nil {
		return fmt.Errorf("schedule identifier: %w", err)
	}
	var group pgtype.UUID
	if accepted.GroupID != nil {
		if group, err = parseUUID(*accepted.GroupID); err != nil {
			return fmt.Errorf("group identifier: %w", err)
		}
	}
	at := pgtype.Timestamptz{Time: accepted.AcceptedAt, Valid: true}
	if err := queries.InsertSchedule(ctx, planningsql.InsertScheduleParams{ID: schedule, SessionID: session, CreatorID: creator, GroupID: group, Mode: accepted.Mode, At: at}); err != nil {
		return err
	}
	if err := insertRevisionContent(ctx, queries, schedule, 1, creator, revisionContent{
		AcceptedAt: accepted.AcceptedAt, ReleaseID: accepted.ReleaseID, OriginPlaceID: accepted.StartingPlaceID,
		StartDate: accepted.StartDate, EndDate: accepted.EndDate, Days: accepted.Days, BudgetVnd: accepted.BudgetVnd,
		Warnings: accepted.Warnings, Weather: accepted.Weather, OriginatingRunID: accepted.OriginatingRunID,
		Participants: accepted.Participants, Stops: accepted.Stops, CalendarVersions: accepted.CalendarVersions,
	}); err != nil {
		return err
	}

	if err := s.reach(ctx, SavePointBeforeReplayMapping); err != nil {
		return err
	}
	bound, err := queries.InsertScheduleSaveRequest(ctx, planningsql.InsertScheduleSaveRequestParams{
		ActorID: creator, SaveKey: command.SaveKey, RequestDigest: command.RequestDigest[:], ScheduleID: schedule,
	})
	if err != nil {
		return err
	}
	if bound == 0 {
		return errSaveKeyLost
	}
	revisions, err := queries.MarkPlanningSessionSaved(ctx, planningsql.MarkPlanningSessionSavedParams{SessionID: session, CreatorID: creator})
	if err != nil {
		return fmt.Errorf("mark the session saved: %w", err)
	}
	// A closed session takes no more run work, so its pending runs end with it.
	// Their rows are locked after the session, as every workspace writer does.
	if accepted.Mode == planning.AgentMode {
		ended, err := cancelPendingAgentRuns(ctx, queries, session, pgtype.UUID{}, at, "cancelled")
		if err != nil {
			return fmt.Errorf("cancel the pending Agent runs: %w", err)
		}
		evidence.cancelled = ended
	}
	evidence.events = []planning.SessionEvent{{
		SessionID: session.String(), Mode: accepted.Mode, Kind: eventSaveAccepted, At: accepted.AcceptedAt,
		InputRevision: revisions.InputRevision, DraftRevision: revisions.DraftRevision,
	}}
	return queries.AppendPlanningEvent(ctx, planningsql.AppendPlanningEventParams{
		SessionID: session, Kind: eventSaveAccepted, OccurredAt: at,
		InputRevision: revisions.InputRevision, DraftRevision: revisions.DraftRevision, Detail: []byte(`{}`),
	})
}

// revisionContent holds the revision-scoped rows shared by initial Save and
// shared schedule updates.
type revisionContent struct {
	AcceptedAt       time.Time
	ReleaseID        string
	OriginPlaceID    string
	StartDate        planning.LocalDate
	EndDate          planning.LocalDate
	Days             []planning.DayDocument
	BudgetVnd        int64
	Warnings         []planning.StoredWarning
	Weather          planning.WeatherEvidence
	OriginatingRunID *string
	Participants     []planning.AcceptedParticipant
	Stops            []planning.AcceptedStop
	CalendarVersions []string
}

func insertRevisionContent(ctx context.Context, queries *planningsql.Queries, schedule pgtype.UUID, revisionNo int64, acceptedBy pgtype.UUID, content revisionContent) error {
	release, err := parseUUID(content.ReleaseID)
	if err != nil {
		return fmt.Errorf("release identifier: %w", err)
	}
	var run pgtype.UUID
	if content.OriginatingRunID != nil {
		if run, err = parseUUID(*content.OriginatingRunID); err != nil {
			return fmt.Errorf("originating run identifier: %w", err)
		}
	}
	at := pgtype.Timestamptz{Time: content.AcceptedAt, Valid: true}
	windows, err := json.Marshal(content.Days)
	if err != nil {
		return fmt.Errorf("encode day windows: %w", err)
	}
	warnings, err := json.Marshal(nonNil(content.Warnings))
	if err != nil {
		return fmt.Errorf("encode warnings: %w", err)
	}
	weather, err := json.Marshal(content.Weather)
	if err != nil {
		return fmt.Errorf("encode weather evidence: %w", err)
	}
	if err := queries.InsertScheduleRevision(ctx, planningsql.InsertScheduleRevisionParams{
		ScheduleID: schedule, RevisionNo: revisionNo, AcceptedBy: acceptedBy, At: at, CheckedReleaseID: release, OriginPlaceID: content.OriginPlaceID,
		StartDate: pgDate(content.StartDate.String()), EndDate: pgDate(content.EndDate.String()), DayWindows: windows,
		BudgetVnd: content.BudgetVnd, Warnings: warnings, WeatherEvidence: weather, OriginatingRunID: run,
	}); err != nil {
		return err
	}
	for _, participant := range content.Participants {
		account, err := parseUUID(participant.AccountID)
		if err != nil {
			return fmt.Errorf("participant identifier: %w", err)
		}
		if err := queries.InsertScheduleParticipant(ctx, planningsql.InsertScheduleParticipantParams{
			ScheduleID: schedule, RevisionNo: revisionNo, AccountID: account, CapAtAcceptance: participant.CapVnd, EstimatedSpendVnd: participant.EstimateVnd,
		}); err != nil {
			return err
		}
	}
	for _, stop := range content.Stops {
		stopID, err := parseUUID(stop.StopID)
		if err != nil {
			return fmt.Errorf("stop identifier: %w", err)
		}
		if err := queries.InsertScheduleStop(ctx, planningsql.InsertScheduleStopParams{
			ScheduleID: schedule, RevisionNo: revisionNo, StopID: stopID, DayDate: pgDate(stop.Date.String()), Position: int32(stop.Position),
			StartsAt: pgtype.Timestamptz{Time: stop.StartsAt, Valid: true}, EndsAt: pgtype.Timestamptz{Time: stop.EndsAt, Valid: true},
			CheckedReleaseID: release, PlaceID: stop.PlaceID,
		}); err != nil {
			return err
		}
		for _, option := range stop.Options {
			account, err := parseUUID(option.AccountID)
			if err != nil {
				return fmt.Errorf("option chooser identifier: %w", err)
			}
			if err := queries.InsertScheduleStopOption(ctx, planningsql.InsertScheduleStopOptionParams{
				ScheduleID: schedule, RevisionNo: revisionNo, StopID: stopID, AccountID: account, OptionID: option.OptionID,
				CheckedReleaseID: release, PlaceID: stop.PlaceID, Quantity: option.Quantity,
			}); err != nil {
				return err
			}
		}
	}
	if len(content.CalendarVersions) > 0 {
		if err := queries.InsertPlanningCalendarUses(ctx, planningsql.InsertPlanningCalendarUsesParams{
			ScheduleID: schedule, RevisionNo: &revisionNo, Versions: content.CalendarVersions,
		}); err != nil {
			return err
		}
	}
	return nil
}

// UpdateSharedSchedule runs one conditional revision write in a single
// transaction using the ordered publication, account, group, and schedule
// locks, inserting the successor revision and advancing current_revision_no.
func (s PlanningSchedules) UpdateSharedSchedule(ctx context.Context, command planning.SharedScheduleUpdateCommand, decide planning.DecideSharedScheduleUpdate) (planning.StoredSchedule, error) {
	if command.ExpectedRevision < 1 || command.ExpectedRevision >= math.MaxInt32 {
		return planning.StoredSchedule{}, planning.ErrSharedScheduleRevisionStale
	}
	schedule, err := parseUUID(command.ScheduleID)
	if err != nil {
		return planning.StoredSchedule{}, planning.ErrScheduleNotFound
	}
	groupUUID, err := parseUUID(command.GroupID)
	if err != nil {
		return planning.StoredSchedule{}, planning.ErrScheduleNotFound
	}
	editor, err := parseUUID(command.EditorID)
	if err != nil {
		return planning.StoredSchedule{}, planning.ErrAccessDenied
	}
	accounts := make([]pgtype.UUID, len(command.AccountIDs))
	for i, id := range command.AccountIDs {
		if accounts[i], err = parseUUID(id); err != nil {
			return planning.StoredSchedule{}, fmt.Errorf("account identifier: %w", err)
		}
	}
	for transientRetries := 0; ; {
		updated, err := s.updateOnce(ctx, command, decide, schedule, groupUUID, editor, accounts)
		if retryable(err) && transientRetries < maxTransientRetries {
			transientRetries++
			select {
			case <-time.After(time.Duration(transientRetries) * transientPause):
			case <-ctx.Done():
				return planning.StoredSchedule{}, err
			}
			continue
		}
		return updated, err
	}
}

func (s PlanningSchedules) updateOnce(ctx context.Context, command planning.SharedScheduleUpdateCommand, decide planning.DecideSharedScheduleUpdate, schedule, groupUUID, editor pgtype.UUID, accounts []pgtype.UUID) (planning.StoredSchedule, error) {
	var updated planning.StoredSchedule
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := planningsql.New(tx)
		if err := lockPlanningPublications(ctx, queries, command.CoveredYears); err != nil {
			return err
		}
		lockedAccounts, err := queries.LockPlanningAccounts(ctx, accounts)
		if err != nil {
			return err
		}
		eligibility := make(map[string]bool, len(lockedAccounts))
		for _, row := range lockedAccounts {
			eligibility[row.ID.String()] = row.Eligible
		}
		if !eligibility[command.EditorID] {
			return planning.ErrAccessDenied
		}
		inputs, err := LockedGroupPlanningInputs(ctx, tx, command.GroupID, command.EditorID)
		if errors.Is(err, groups.ErrGroupNotFound) {
			return planning.ErrScheduleNotFound
		} else if err != nil {
			return err
		}
		group := planningGroupInputs(inputs)

		header, err := queries.LockScheduleForUpdate(ctx, schedule)
		if errors.Is(err, pgx.ErrNoRows) {
			return planning.ErrScheduleNotFound
		} else if err != nil {
			return err
		}
		if !header.GroupID.Valid {
			return planning.ErrSharedScheduleRequired
		}
		if header.GroupID != groupUUID {
			return planning.ErrScheduleNotFound
		}
		if int64(header.CurrentRevisionNo) != command.ExpectedRevision {
			return planning.ErrSharedScheduleRevisionStale
		}
		currentRow, err := queries.GetScheduleRevision(ctx, planningsql.GetScheduleRevisionParams{
			ScheduleID: schedule, RevisionNo: int64(header.CurrentRevisionNo),
		})
		if err != nil {
			return err
		}
		currentStored, err := readScheduleDetail(ctx, queries, command.ScheduleID, schedule, planningsql.GetScheduleRow(currentRow))
		if err != nil {
			return err
		}
		if err := s.reach(ctx, SavePointAfterLocks); err != nil {
			return err
		}
		accepted, err := decide(ctx, planning.LockedSharedScheduleUpdate{
			Current:            currentStored,
			Evidence:           planning.Evidence{Releases: places.PlanningFacts{Store: PlaceCatalog{tx: tx}}, Calendars: PlanningCalendars{tx: tx}},
			Group:              group,
			AccountEligibility: eligibility,
		})
		if err != nil {
			return err
		}
		nextRevision := accepted.NextRevisionNo
		acceptedBy := editor
		if accepted.AcceptedBy != "" && accepted.AcceptedBy != command.EditorID {
			if acceptedBy, err = parseUUID(accepted.AcceptedBy); err != nil {
				return fmt.Errorf("editor identifier: %w", err)
			}
		}
		if err := insertRevisionContent(ctx, queries, schedule, nextRevision, acceptedBy, revisionContent{
			AcceptedAt: accepted.AcceptedAt, ReleaseID: accepted.ReleaseID, OriginPlaceID: accepted.OriginPlaceID,
			StartDate: accepted.StartDate, EndDate: accepted.EndDate, Days: accepted.Days, BudgetVnd: accepted.BudgetVnd,
			Warnings: accepted.Warnings, Weather: accepted.Weather, OriginatingRunID: accepted.OriginatingRunID,
			Participants: accepted.Participants, Stops: accepted.Stops, CalendarVersions: accepted.CalendarVersions,
		}); err != nil {
			return err
		}
		if err := s.reach(ctx, SavePointBeforePointerAdvance); err != nil {
			return err
		}
		advanced, err := queries.AdvanceScheduleRevision(ctx, planningsql.AdvanceScheduleRevisionParams{
			ScheduleID: schedule, ExpectedRevisionNo: command.ExpectedRevision, NextRevisionNo: nextRevision,
			At: pgtype.Timestamptz{Time: accepted.AcceptedAt, Valid: true},
		})
		if err != nil {
			return err
		}
		if advanced != 1 {
			return planning.ErrSharedScheduleRevisionStale
		}
		committedRow, err := queries.GetScheduleRevision(ctx, planningsql.GetScheduleRevisionParams{
			ScheduleID: schedule, RevisionNo: nextRevision,
		})
		if err != nil {
			return err
		}
		updated, err = readScheduleDetail(ctx, queries, command.ScheduleID, schedule, planningsql.GetScheduleRow(committedRow))
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, planning.ErrAccessDenied), errors.Is(err, planning.ErrScheduleNotFound),
			errors.Is(err, planning.ErrSharedScheduleRequired), errors.Is(err, planning.ErrSharedScheduleRevisionStale):
			return planning.StoredSchedule{}, err
		}
		return planning.StoredSchedule{}, fmt.Errorf("update shared schedule: %w", err)
	}
	_ = s.reach(ctx, SavePointAfterCommit)
	return updated, nil
}

// nonNil keeps an empty list a JSON array and not null.
func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

// ReadSchedule returns the stored schedule at its current revision. A missing
// schedule is planning.ErrScheduleNotFound, not a value.
func (s PlanningSchedules) ReadSchedule(ctx context.Context, scheduleID string) (planning.StoredSchedule, error) {
	id, err := parseUUID(scheduleID)
	if err != nil {
		return planning.StoredSchedule{}, fmt.Errorf("schedule identifier: %w", err)
	}
	queries := planningsql.New(s.Pool)
	row, err := queries.GetSchedule(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return planning.StoredSchedule{}, planning.ErrScheduleNotFound
	}
	if err != nil {
		return planning.StoredSchedule{}, fmt.Errorf("read schedule %s: %w", scheduleID, err)
	}
	return readScheduleDetail(ctx, queries, scheduleID, id, row)
}

// ReadScheduleRevision returns the stored schedule at an explicit accepted
// revision. A missing schedule or revision is planning.ErrScheduleNotFound.
func (s PlanningSchedules) ReadScheduleRevision(ctx context.Context, scheduleID string, revisionNo int64) (planning.StoredSchedule, error) {
	if revisionNo < 1 || revisionNo > math.MaxInt32 {
		return planning.StoredSchedule{}, planning.ErrScheduleNotFound
	}
	id, err := parseUUID(scheduleID)
	if err != nil {
		return planning.StoredSchedule{}, fmt.Errorf("schedule identifier: %w", err)
	}
	queries := planningsql.New(s.Pool)
	row, err := queries.GetScheduleRevision(ctx, planningsql.GetScheduleRevisionParams{
		ScheduleID: id, RevisionNo: revisionNo,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return planning.StoredSchedule{}, planning.ErrScheduleNotFound
	}
	if err != nil {
		return planning.StoredSchedule{}, fmt.Errorf("read schedule %s revision %d: %w", scheduleID, revisionNo, err)
	}
	return readScheduleDetail(ctx, queries, scheduleID, id, planningsql.GetScheduleRow(row))
}

func readScheduleDetail(ctx context.Context, queries *planningsql.Queries, scheduleID string, id pgtype.UUID, row planningsql.GetScheduleRow) (planning.StoredSchedule, error) {
	stored := planning.StoredSchedule{
		ID: row.ID.String(), RevisionNo: int64(row.RevisionNo), CreatorID: row.CreatorID.String(), CreatorDisplayName: row.CreatorDisplayName, Mode: row.Mode,
		SavedAt: row.CreatedAt.Time, ReleaseID: row.CheckedReleaseID.String(), ReleaseVersion: row.ReleaseVersion,
		StartingPlaceID: row.OriginPlaceID, BudgetVnd: row.BudgetVnd,
	}
	if row.GroupID.Valid {
		group := row.GroupID.String()
		stored.GroupID = &group
	}
	if row.OriginatingRunID.Valid {
		run := row.OriginatingRunID.String()
		stored.OriginatingRunID = &run
	}
	if err := json.Unmarshal(row.DayWindows, &stored.Days); err != nil {
		return planning.StoredSchedule{}, fmt.Errorf("decode the day windows of schedule %s: %w", scheduleID, err)
	}
	if err := json.Unmarshal(row.Warnings, &stored.Warnings); err != nil {
		return planning.StoredSchedule{}, fmt.Errorf("decode the warnings of schedule %s: %w", scheduleID, err)
	}
	participants, err := queries.ListScheduleParticipants(ctx, planningsql.ListScheduleParticipantsParams{
		ScheduleID: id, RevisionNo: row.RevisionNo,
	})
	if err != nil {
		return planning.StoredSchedule{}, fmt.Errorf("read participants of schedule %s: %w", scheduleID, err)
	}
	for _, participant := range participants {
		stored.Participants = append(stored.Participants, planning.StoredParticipant{
			AccountID: participant.AccountID.String(), DisplayName: participant.DisplayName, EstimateVnd: participant.EstimatedSpendVnd,
		})
	}
	stops, err := queries.ListScheduleStops(ctx, planningsql.ListScheduleStopsParams{
		ScheduleID: id, RevisionNo: row.RevisionNo,
	})
	if err != nil {
		return planning.StoredSchedule{}, fmt.Errorf("read stops of schedule %s: %w", scheduleID, err)
	}
	options, err := queries.ListScheduleStopOptions(ctx, planningsql.ListScheduleStopOptionsParams{
		ScheduleID: id, RevisionNo: row.RevisionNo,
	})
	if err != nil {
		return planning.StoredSchedule{}, fmt.Errorf("read options of schedule %s: %w", scheduleID, err)
	}
	for _, stop := range stops {
		accepted := planning.AcceptedStop{
			StopID: stop.StopID.String(), Date: localDate(stop.DayDate), Position: int(stop.Position),
			StartsAt: stop.StartsAt.Time, EndsAt: stop.EndsAt.Time, PlaceID: stop.PlaceID,
		}
		for _, option := range options {
			if option.StopID == stop.StopID {
				accepted.Options = append(accepted.Options, planning.AcceptedOption{
					AccountID: option.AccountID.String(), OptionID: option.OptionID, Quantity: option.Quantity,
				})
			}
		}
		stored.Stops = append(stored.Stops, accepted)
	}
	return stored, nil
}

// ListSchedules returns up to request.Limit schedules of the list, in list order,
// with the travelers of each. The groups come from the caller, who read them
// from Travel Groups, so this read never touches group memberships. It never
// reads a checked release and never selects a cap.
func (s PlanningSchedules) ListSchedules(ctx context.Context, request planning.ScheduleListRequest) ([]planning.ScheduleListRow, error) {
	account, err := parseUUID(request.AccountID)
	if err != nil {
		return nil, fmt.Errorf("account of the list: %w", err)
	}
	groupIDs := make([]pgtype.UUID, len(request.GroupIDs))
	for i, id := range request.GroupIDs {
		if groupIDs[i], err = parseUUID(id); err != nil {
			return nil, fmt.Errorf("group of the list: %w", err)
		}
	}
	queries := planningsql.New(s.Pool)
	var rows []planningsql.ListReadableSchedulesFirstPageRow
	if request.After == nil {
		rows, err = queries.ListReadableSchedulesFirstPage(ctx, planningsql.ListReadableSchedulesFirstPageParams{
			IncludeIndividual: request.IncludeIndividual, AccountID: account, GroupIds: groupIDs, PageSize: int32(request.Limit),
		})
	} else {
		var afterID pgtype.UUID
		if afterID, err = parseUUID(request.After.ID); err != nil {
			return nil, fmt.Errorf("position of the list: %w", err)
		}
		var after []planningsql.ListReadableSchedulesAfterRow
		after, err = queries.ListReadableSchedulesAfter(ctx, planningsql.ListReadableSchedulesAfterParams{
			IncludeIndividual: request.IncludeIndividual, AccountID: account, GroupIds: groupIDs, PageSize: int32(request.Limit),
			AfterCreatedAt: pgtype.Timestamptz{Time: request.After.UpdatedAt, Valid: true}, AfterID: afterID,
		})
		for _, row := range after {
			rows = append(rows, planningsql.ListReadableSchedulesFirstPageRow(row))
		}
	}
	if err != nil {
		return nil, fmt.Errorf("list schedules: %w", err)
	}

	items := make([]planning.ScheduleListRow, len(rows))
	ids := make([]pgtype.UUID, len(rows))
	revisions := make([]int32, len(rows))
	position := make(map[string]int, len(rows))
	for i, row := range rows {
		items[i] = planning.ScheduleListRow{
			ID: row.ID.String(), Mode: row.Mode, SavedAt: row.CreatedAt.Time, CreatorDisplayName: row.CreatorDisplayName,
			StartDate: row.StartDate.Time.Format(time.DateOnly), EndDate: row.EndDate.Time.Format(time.DateOnly), BudgetVnd: row.BudgetVnd,
		}
		if row.GroupID.Valid {
			group := row.GroupID.String()
			items[i].GroupID = &group
		}
		ids[i], revisions[i], position[items[i].ID] = row.ID, int32(row.CurrentRevisionNo), i
	}
	if len(ids) == 0 {
		return items, nil
	}
	participants, err := queries.ListSchedulesParticipants(ctx, planningsql.ListSchedulesParticipantsParams{
		ScheduleIds: ids, RevisionNos: revisions,
	})
	if err != nil {
		return nil, fmt.Errorf("read the travelers of the list: %w", err)
	}
	for _, participant := range participants {
		i := position[participant.ScheduleID.String()]
		items[i].Participants = append(items[i].Participants, planning.StoredParticipant{
			AccountID: participant.AccountID.String(), DisplayName: participant.DisplayName, EstimateVnd: participant.EstimatedSpendVnd,
		})
	}
	return items, nil
}
