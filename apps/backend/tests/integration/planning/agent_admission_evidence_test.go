//go:build integration

package planningintegration

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func admissionWindow() (planning.RequestDocument, time.Time) {
	return planning.RequestDocument{
		V: 1, StartingPlaceID: "p017",
		Days: []planning.DayDocument{{Date: "2026-12-31", OpensAtMinute: 1260, ClosesAtMinute: 1560}},
	}, time.Date(2026, time.December, 31, 15, 0, 0, 0, time.UTC)
}

func TestAgentAdmissionLocksAndPinsPublishedEvidence(t *testing.T) {
	s := newStartServer(t)
	request, now := admissionWindow()
	request.ParticipantIDs = []string{minhID}
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 500000 WHERE group_id = $1 AND account_id = $2`, groupID, minhID)
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	s.insert(sessionRow{id: readOne, group: groupID, request: string(raw), updated: "2026-12-07T03:00:00Z"})
	s.exec(`UPDATE planning_sessions SET mode = 'agent' WHERE id = $1`, readOne)
	session, err := (postgres.PlanningSessions{Pool: s.pool, AgentModeEnabled: true}).FindSession(s.ctx, linhID, readOne)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := config.Settings(func(key string) string {
		if key == "AGENT_MODEL_PROFILE_VERSION" {
			return "test-profile-v1"
		}
		return ""
	}).AgentModelProfileVersion()
	if err != nil {
		t.Fatal(err)
	}

	var original planning.AgentPublicationPins
	const runID = "00000000-0000-0000-0000-0000000000b2"
	err = pgx.BeginFunc(s.ctx, s.pool, func(tx pgx.Tx) error {
		pins, err := postgres.LockAgentAdmissionPublications(s.ctx, tx, session.Request, now)
		if err != nil {
			return err
		}
		original = pins
		if pins.CheckedReleaseID != s.releaseID("hcm-r1") || !pins.StartingPlaceAvailable ||
			len(pins.Calendars) != 2 || pins.Calendars[0].Year != 2026 || pins.Calendars[1].Year != 2027 {
			t.Fatalf("cross-year publication pins = %+v", pins)
		}
		for _, scope := range []int{0, 2026, 2027} {
			// A separate transaction observes each shared lock.
			var acquired bool
			err := s.conn.QueryRow(s.ctx, `SELECT pg_try_advisory_xact_lock($1, $2)`, publicationLockClass, scope).Scan(&acquired)
			if err != nil || acquired {
				t.Fatalf("scope %d exclusively acquired = %t, error %v", scope, acquired, err)
			}
		}
		party, err := postgres.LockAgentAdmissionParty(s.ctx, tx, session)
		if err != nil {
			return err
		}
		for _, account := range []string{linhID, minhID} {
			_, err := s.conn.Exec(s.ctx, `SELECT id FROM accounts WHERE id = $1 FOR UPDATE NOWAIT`, account)
			requireState(t, err, "55P03", "")
		}
		_, err = s.conn.Exec(s.ctx, `SELECT id FROM travel_groups WHERE id = $1 FOR UPDATE NOWAIT`, groupID)
		requireState(t, err, "55P03", "")
		snapshot, err := planning.BuildAgentAdmissionSnapshot(planning.AgentAdmissionSource{
			Session: session, Party: party, Publications: pins, InputRevision: 1, ProfileVersion: profile, AdmittedAt: now,
		})
		if err != nil {
			return err
		}
		if snapshot.BudgetVnd != 3_000_000 || len(party.Participants) != 1 || len(snapshot.Participants) != 1 ||
			snapshot.Participants[0].AccountID != minhID || snapshot.Participants[0].PersonalCapVnd == nil ||
			*snapshot.Participants[0].PersonalCapVnd != 500_000 {
			t.Fatalf("locked authorized snapshot = %+v", snapshot)
		}
		doc, err := json.Marshal(snapshot)
		if err != nil {
			return err
		}
		// Store a fixture using the same foreign keys the next task will write.
		if _, err := tx.Exec(s.ctx, `INSERT INTO agent_runs (
			id, session_id, actor_id, start_key, start_digest, input_revision, input_snapshot, checked_release_id,
			model_profile_version, stage, state, stage_revision, progress_revision, queued_at, admitted_at)
			VALUES ($1, $2, $3, 'fixture-key', sha256('fixture'::bytea), 1, $4::jsonb, $5, $6,
				'proposal', 'queued', 1, 1, $7, $7)`, runID, readOne, linhID, doc, pins.CheckedReleaseID, profile, now); err != nil {
			return err
		}
		for _, calendar := range pins.Calendars {
			if _, err := tx.Exec(s.ctx, `INSERT INTO planning_calendar_uses (id, run_id, calendar_release_id, calendar_year)
				VALUES (gen_random_uuid(), $1, $2, $3)`, runID, calendar.ReleaseID, calendar.Year); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	s.publishRelease(*releaseR2(30_000))
	s.exec(`UPDATE checked_releases SET is_active = false WHERE version = 'hcm-r2'`)
	s.exec(`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r1'`)
	var replacementCalendar string
	err = s.conn.QueryRow(s.ctx, `INSERT INTO holiday_calendar_releases (id, calendar_year, version, coverage_start, coverage_end, sources, content_digest, published_at, is_active)
		SELECT gen_random_uuid(), calendar_year, 'VN-2027-r2', coverage_start, coverage_end, sources, sha256('replacement'::bytea), now(), false
		FROM holiday_calendar_releases WHERE id = $1 RETURNING id::text`, original.Calendars[1].ReleaseID).Scan(&replacementCalendar)
	if err != nil {
		t.Fatal(err)
	}

	publisher := s.holdPublicationLock(t, 0)
	t.Cleanup(func() { _ = publisher.tx.Rollback(s.ctx); publisher.conn.Release() })
	if _, err := publisher.tx.Exec(s.ctx, `SELECT pg_advisory_xact_lock($1, 2027)`, publicationLockClass); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		pins planning.AgentPublicationPins
		err  error
	}
	read := make(chan outcome, 1)
	go func() {
		var pins planning.AgentPublicationPins
		err := pgx.BeginFunc(s.ctx, s.pool, func(tx pgx.Tx) error {
			var err error
			pins, err = postgres.LockAgentAdmissionPublications(s.ctx, tx, request, now)
			return err
		})
		read <- outcome{pins, err}
	}()
	s.waitForLockWaiter(t)
	for _, statement := range []string{
		`UPDATE checked_releases SET is_active = false WHERE version = 'hcm-r1'`,
		`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r2'`,
		`UPDATE holiday_calendar_releases SET is_active = false WHERE calendar_year = 2027 AND is_active`,
		`UPDATE holiday_calendar_releases SET is_active = true WHERE version = 'VN-2027-r2'`,
	} {
		if _, err := publisher.tx.Exec(s.ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	publisher.release(t, s.ctx)
	select {
	case result := <-read:
		if result.err != nil || result.pins.CheckedReleaseID != s.releaseID("hcm-r2") || len(result.pins.Calendars) != 2 ||
			result.pins.Calendars[0] != original.Calendars[0] ||
			result.pins.Calendars[1] != (planning.AgentCalendarPin{Year: 2027, ReleaseID: replacementCalendar}) {
			t.Fatalf("publication race returned mixed facts: %+v, %v", result.pins, result.err)
		}
	case <-s.ctx.Done():
		t.Fatal(s.ctx.Err())
	}
	var oldRelease, oldCalendar, oldProfile string
	err = s.conn.QueryRow(s.ctx, `SELECT r.checked_release_id::text, c.calendar_release_id::text, r.model_profile_version
		FROM agent_runs r JOIN planning_calendar_uses c ON c.run_id = r.id WHERE r.id = $1 AND c.calendar_year = 2027`,
		runID).Scan(&oldRelease, &oldCalendar, &oldProfile)
	if err != nil || oldRelease != original.CheckedReleaseID || oldCalendar != original.Calendars[1].ReleaseID || oldProfile != profile {
		t.Fatalf("saved evidence after publication = %s, %s, %s, %v", oldRelease, oldCalendar, oldProfile, err)
	}
}

func TestAgentAdmissionMissingPublicationAndParticipantEligibility(t *testing.T) {
	s := newStartServer(t)
	request, now := admissionWindow()
	request.ParticipantIDs = []string{minhID}
	s.exec(`UPDATE holiday_calendar_releases SET is_active = false WHERE calendar_year = 2027`)
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, minhID)
	err := pgx.BeginFunc(s.ctx, s.pool, func(tx pgx.Tx) error {
		pins, err := postgres.LockAgentAdmissionPublications(s.ctx, tx, request, now)
		if err != nil {
			return err
		}
		if len(pins.Calendars) != 1 || pins.Calendars[0].Year != 2026 {
			t.Fatalf("uncovered year must have no pin: %+v", pins)
		}
		session := planning.SessionRecord{CreatorID: linhID, GroupID: new(groupID), InputRevision: 1, Request: request}
		party, err := postgres.LockAgentAdmissionParty(s.ctx, tx, session)
		if err != nil {
			return err
		}
		_, err = planning.BuildAgentAdmissionSnapshot(planning.AgentAdmissionSource{
			Session: session, Party: party, Publications: pins, InputRevision: 1, ProfileVersion: "test-v1", AdmittedAt: now,
		})
		if !errors.Is(err, planning.ErrAgentTripInputs) {
			t.Fatalf("suspended selected participant: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE checked_releases SET is_active = false WHERE is_active`)
	err = pgx.BeginFunc(s.ctx, s.pool, func(tx pgx.Tx) error {
		_, err := postgres.LockAgentAdmissionPublications(s.ctx, tx, request, now)
		return err
	})
	if !errors.Is(err, planning.ErrReleaseUnavailable) || s.count("agent_runs") != 0 {
		t.Fatalf("unavailable release returned %v or created an admission", err)
	}
}
