package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/matchingsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

// EnsureConsent verifies the actor is an active member with matching consent.
func (m Matching) EnsureConsent(ctx context.Context, actor matching.Actor) error {
	actorUUID, err := parseUUID(actor.AccountID)
	if err != nil {
		return matching.ErrAccessDenied
	}
	rec, err := matchingsql.New(m.Pool).ReadAccountRoleStatusConsent(ctx, actorUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return matching.ErrAccessDenied
		}
		return fmt.Errorf("read actor consent: %w", err)
	}
	if rec.Role != "member" || rec.Status != "active" {
		return matching.ErrAccessDenied
	}
	if !rec.MatchingOptedInAt.Valid {
		return matching.ErrConsentRequired
	}
	return nil
}

// CreateReport stores an immutable member report with atomic Idempotency-Key replay and conflict detection.
func (m Matching) CreateReport(ctx context.Context, params matching.CreateReportParams) (matching.SubmitReportResult, error) {
	actorUUID, err := parseUUID(params.Actor.AccountID)
	if err != nil {
		return matching.SubmitReportResult{}, matching.ErrAccessDenied
	}
	reportUUID, err := parseUUID(params.ReportID)
	if err != nil {
		return matching.SubmitReportResult{}, fmt.Errorf("parse report id: %w", err)
	}
	targetUUID, err := parseUUID(params.ReportedMemberID)
	if err != nil {
		return matching.SubmitReportResult{}, matching.ErrInvalidInput
	}

	var result matching.SubmitReportResult
	err = pgx.BeginFunc(ctx, m.Pool, func(tx pgx.Tx) error {
		q := matchingsql.New(tx)
		actorRec, err := q.ReadAccountRoleStatusConsent(ctx, actorUUID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return matching.ErrAccessDenied
			}
			return fmt.Errorf("read reporter account: %w", err)
		}
		if actorRec.Role != "member" || actorRec.Status != "active" {
			return matching.ErrAccessDenied
		}
		if !actorRec.MatchingOptedInAt.Valid {
			return matching.ErrConsentRequired
		}

		// Check replay/conflict before target lookup so a valid key replay does not
		// leak or re-evaluate later target changes.
		existing, err := q.ReadMemberReportByCreateKey(ctx, matchingsql.ReadMemberReportByCreateKeyParams{
			ReporterID: actorUUID,
			CreateKey:  params.IdempotencyKey,
		})
		if err == nil {
			if !bytes.Equal(existing.CreateDigest, params.CreateDigest) {
				return matching.ErrIdempotencyKeyReused
			}
			result = matching.SubmitReportResult{
				Report:  mapMemberReport(existing),
				Created: false,
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read report by create key: %w", err)
		}

		targetRec, err := q.ReadAccountRoleStatusConsent(ctx, targetUUID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return matching.ErrMemberNotFound
			}
			return fmt.Errorf("read reported account: %w", err)
		}
		if targetRec.Role != "member" {
			return matching.ErrMemberNotFound
		}

		inserted, err := q.InsertMemberReport(ctx, matchingsql.InsertMemberReportParams{
			ID:                reportUUID,
			ReporterID:        actorUUID,
			ReportedAccountID: targetUUID,
			Reason:            params.Reason,
			ReportedAt:        pgtype.Timestamptz{Time: params.ReportedAt.UTC(), Valid: true},
			CreateKey:         params.IdempotencyKey,
			CreateDigest:      params.CreateDigest,
		})
		if err == nil {
			result = matching.SubmitReportResult{
				Report:  mapMemberReport(inserted),
				Created: true,
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("insert member report: %w", err)
		}

		// Concurrent request won the race on (reporter_id, create_key).
		winner, err := q.ReadMemberReportByCreateKey(ctx, matchingsql.ReadMemberReportByCreateKeyParams{
			ReporterID: actorUUID,
			CreateKey:  params.IdempotencyKey,
		})
		if err != nil {
			return fmt.Errorf("read winning report: %w", err)
		}
		if !bytes.Equal(winner.CreateDigest, params.CreateDigest) {
			return matching.ErrIdempotencyKeyReused
		}
		result = matching.SubmitReportResult{
			Report:  mapMemberReport(winner),
			Created: false,
		}
		return nil
	})
	if err != nil {
		return matching.SubmitReportResult{}, err
	}
	return result, nil
}

func mapMemberReport(r matchingsql.MemberReport) matching.MemberReport {
	return matching.MemberReport{
		ReportID:         formatUUID(r.ID),
		ReportedMemberID: formatUUID(r.ReportedAccountID),
		Reason:           r.Reason,
		ReportedAt:       r.ReportedAt.Time.UTC(),
	}
}
