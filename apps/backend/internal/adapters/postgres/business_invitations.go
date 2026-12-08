package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/accountsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// BusinessInvitations implements accounts.BusinessInvitationStore against PostgreSQL.
type BusinessInvitations struct {
	Pool *pgxpool.Pool
}

// CreateBusinessInvitation inserts a pending_activation business account and its initial
// invitation in one transaction, mapping email uniqueness violations to ErrBusinessEmailAlreadyInUse.
func (s BusinessInvitations) CreateBusinessInvitation(ctx context.Context, record accounts.CreateBusinessInvitationRecord) (accounts.BusinessInvitationSummary, error) {
	var summary accounts.BusinessInvitationSummary
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := accountsql.New(tx)
		acc, err := q.InsertBusinessAccount(ctx, accountsql.InsertBusinessAccountParams{
			ID:          pgtype.UUID{Bytes: record.AccountID, Valid: true},
			Email:       record.Email,
			DisplayName: record.DisplayName,
			CreatedAt:   pgtype.Timestamptz{Time: record.IssuedAt.UTC(), Valid: true},
		})
		if err != nil {
			return err
		}

		inv, err := q.InsertBusinessInvitation(ctx, accountsql.InsertBusinessInvitationParams{
			ID:          pgtype.UUID{Bytes: record.InvitationID, Valid: true},
			AccountID:   pgtype.UUID{Bytes: record.AccountID, Valid: true},
			AdminID:     pgtype.UUID{Bytes: record.AdminID, Valid: true},
			TokenDigest: record.TokenDigest,
			CreatedAt:   pgtype.Timestamptz{Time: record.IssuedAt.UTC(), Valid: true},
			ExpiresAt:   pgtype.Timestamptz{Time: record.ExpiresAt.UTC(), Valid: true},
		})
		if err != nil {
			return err
		}

		summary = accounts.BusinessInvitationSummary{
			AccountID:     record.AccountID,
			DisplayName:   acc.DisplayName,
			Email:         acc.Email,
			AccountStatus: acc.Status,
			CreatedAt:     acc.CreatedAt.Time.UTC(),
			ActivatedAt:   optionalTime(acc.ActivatedAt),
			LatestInvitation: accounts.BusinessInvitationDetail{
				ID:                uuid.UUID(inv.ID.Bytes),
				Status:            effectiveInvitationStatus(inv.ConsumedAt, inv.RevokedAt, inv.ExpiresAt.Time.UTC(), record.IssuedAt.UTC()),
				IssuedAt:          inv.CreatedAt.Time.UTC(),
				ExpiresAt:         inv.ExpiresAt.Time.UTC(),
				ConsumedAt:        optionalTime(inv.ConsumedAt),
				RevokedAt:         optionalTime(inv.RevokedAt),
				DeliveryState:     inv.DeliveryState,
				DeliveryErrorCode: inv.DeliveryErrorCode,
				IssuedByAdminID:   uuid.UUID(inv.AdminID.Bytes),
			},
		}
		return nil
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "accounts_email_key" {
			return accounts.BusinessInvitationSummary{}, accounts.ErrBusinessEmailAlreadyInUse
		}
		return accounts.BusinessInvitationSummary{}, err
	}
	return summary, nil
}

// UpdateBusinessInvitationDelivery records the post-commit email delivery outcome.
func (s BusinessInvitations) UpdateBusinessInvitationDelivery(ctx context.Context, invitationID uuid.UUID, state string, errorCode *string) (accounts.BusinessInvitationDetail, error) {
	q := accountsql.New(s.Pool)
	inv, err := q.UpdateBusinessInvitationDelivery(ctx, accountsql.UpdateBusinessInvitationDeliveryParams{
		ID:                pgtype.UUID{Bytes: invitationID, Valid: true},
		DeliveryState:     state,
		DeliveryErrorCode: errorCode,
	})
	if err != nil {
		return accounts.BusinessInvitationDetail{}, err
	}
	return mapBusinessInvitationDetail(inv, time.Now().UTC()), nil
}

// ListBusinessInvitations returns filtered, keyset-paginated business accounts and their latest invitations.
func (s BusinessInvitations) ListBusinessInvitations(ctx context.Context, filter accounts.ListBusinessInvitationsFilter) ([]accounts.ListBusinessInvitationsRow, error) {
	q := accountsql.New(s.Pool)
	var cursorCreated pgtype.Timestamptz
	if filter.CursorCreatedAt != nil {
		cursorCreated = pgtype.Timestamptz{Time: filter.CursorCreatedAt.UTC(), Valid: true}
	}
	var cursorAccount pgtype.UUID
	if filter.CursorAccountID != nil {
		cursorAccount = pgtype.UUID{Bytes: *filter.CursorAccountID, Valid: true}
	}

	rows, err := q.ListBusinessInvitations(ctx, accountsql.ListBusinessInvitationsParams{
		WindowStart:      pgtype.Timestamptz{Time: filter.WindowStart.UTC(), Valid: true},
		AccountStatus:    filter.AccountStatus,
		DeliveryState:    filter.DeliveryState,
		InvitationStatus: filter.InvitationStatus,
		Now:              pgtype.Timestamptz{Time: filter.Now.UTC(), Valid: true},
		CursorCreatedAt:  cursorCreated,
		CursorAccountID:  cursorAccount,
		PageLimit:        filter.Limit,
	})
	if err != nil {
		return nil, err
	}

	out := make([]accounts.ListBusinessInvitationsRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, accounts.ListBusinessInvitationsRow{
			AccountID:         uuid.UUID(r.AccountID.Bytes),
			DisplayName:       r.DisplayName,
			Email:             r.Email,
			AccountStatus:     r.AccountStatus,
			CreatedAt:         r.AccountCreatedAt.Time.UTC(),
			ActivatedAt:       optionalTime(r.ActivatedAt),
			Trailing24hCount:  r.Trailing24hCount,
			Oldest24hIssuedAt: optionalAnyTime(r.Oldest24hIssuedAt),
			LatestInvitation: accounts.BusinessInvitationDetail{
				ID:                uuid.UUID(r.InvitationID.Bytes),
				Status:            effectiveInvitationStatus(r.InvitationConsumedAt, r.InvitationRevokedAt, r.InvitationExpiresAt.Time.UTC(), filter.Now.UTC()),
				IssuedAt:          r.InvitationIssuedAt.Time.UTC(),
				ExpiresAt:         r.InvitationExpiresAt.Time.UTC(),
				ConsumedAt:        optionalTime(r.InvitationConsumedAt),
				RevokedAt:         optionalTime(r.InvitationRevokedAt),
				DeliveryState:     r.DeliveryState,
				DeliveryErrorCode: r.DeliveryErrorCode,
				IssuedByAdminID:   uuid.UUID(r.IssuedByAdminID.Bytes),
			},
		})
	}
	return out, nil
}

func mapBusinessInvitationDetail(inv accountsql.UpdateBusinessInvitationDeliveryRow, now time.Time) accounts.BusinessInvitationDetail {
	return accounts.BusinessInvitationDetail{
		ID:                uuid.UUID(inv.ID.Bytes),
		Status:            effectiveInvitationStatus(inv.ConsumedAt, inv.RevokedAt, inv.ExpiresAt.Time.UTC(), now),
		IssuedAt:          inv.CreatedAt.Time.UTC(),
		ExpiresAt:         inv.ExpiresAt.Time.UTC(),
		ConsumedAt:        optionalTime(inv.ConsumedAt),
		RevokedAt:         optionalTime(inv.RevokedAt),
		DeliveryState:     inv.DeliveryState,
		DeliveryErrorCode: inv.DeliveryErrorCode,
		IssuedByAdminID:   uuid.UUID(inv.AdminID.Bytes),
	}
}

func effectiveInvitationStatus(consumedAt, revokedAt pgtype.Timestamptz, expiresAt, now time.Time) string {
	if consumedAt.Valid {
		return accounts.InvitationStatusConsumed
	}
	if revokedAt.Valid {
		return accounts.InvitationStatusRevoked
	}
	if !expiresAt.After(now) {
		return accounts.InvitationStatusExpired
	}
	return accounts.InvitationStatusOpen
}

func optionalTime(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	t := ts.Time.UTC()
	return &t
}

func optionalAnyTime(v any) *time.Time {
	switch t := v.(type) {
	case time.Time:
		utc := t.UTC()
		return &utc
	case pgtype.Timestamptz:
		return optionalTime(t)
	default:
		return nil
	}
}
