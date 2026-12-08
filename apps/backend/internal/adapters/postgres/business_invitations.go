package postgres

import (
	"context"
	"errors"
	"math"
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

// ReissueBusinessInvitation locks the target business account, enforces cooldown and
// trailing 24-hour issuance limits, revokes any open prior invitation, and inserts a
// replacement 72-hour invitation.
func (s BusinessInvitations) ReissueBusinessInvitation(ctx context.Context, record accounts.ReissueBusinessInvitationRecord) (accounts.BusinessInvitationSummary, error) {
	var summary accounts.BusinessInvitationSummary
	now := record.IssuedAt.UTC()

	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := accountsql.New(tx)
		acc, err := q.LockBusinessAccountForInvitation(ctx, pgtype.UUID{Bytes: record.AccountID, Valid: true})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return accounts.ErrBusinessAccountNotFound
			}
			return err
		}
		if acc.Role != accounts.RoleBusiness {
			return accounts.ErrBusinessAccountNotFound
		}
		if acc.Status != accounts.StatusPendingActivation {
			return accounts.ErrBusinessAccountNotPending
		}

		stats, err := q.GetBusinessInvitationIssuanceStats(ctx, accountsql.GetBusinessInvitationIssuanceStatsParams{
			AccountID: pgtype.UUID{Bytes: record.AccountID, Valid: true},
			CreatedAt: pgtype.Timestamptz{Time: record.WindowStart.UTC(), Valid: true},
		})
		if err != nil {
			return err
		}

		latestIssuedAt := optionalAnyTime(stats.LatestIssuedAt)
		oldest24hIssuedAt := optionalAnyTime(stats.Oldest24hIssuedAt)

		var retryAvailableAt time.Time
		if latestIssuedAt != nil {
			cooldownEnd := latestIssuedAt.Add(accounts.BusinessInvitationCooldown)
			if now.Before(cooldownEnd) {
				retryAvailableAt = cooldownEnd
			}
		}
		if stats.Trailing24hCount >= accounts.BusinessInvitationWindowMax && oldest24hIssuedAt != nil {
			windowEnd := oldest24hIssuedAt.Add(accounts.BusinessInvitationWindow)
			if now.Before(windowEnd) && windowEnd.After(retryAvailableAt) {
				retryAvailableAt = windowEnd
			}
		}
		if !retryAvailableAt.IsZero() {
			seconds := int64(math.Ceil(retryAvailableAt.Sub(now).Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			return &accounts.BusinessInvitationRateLimitError{
				RetryAfterSeconds: seconds,
				RetryAvailableAt:  retryAvailableAt,
			}
		}

		if err := q.RevokeOpenBusinessInvitationsForAccount(ctx, accountsql.RevokeOpenBusinessInvitationsForAccountParams{
			AccountID: pgtype.UUID{Bytes: record.AccountID, Valid: true},
			RevokedAt: pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return err
		}

		inv, err := q.InsertBusinessInvitation(ctx, accountsql.InsertBusinessInvitationParams{
			ID:          pgtype.UUID{Bytes: record.InvitationID, Valid: true},
			AccountID:   pgtype.UUID{Bytes: record.AccountID, Valid: true},
			AdminID:     pgtype.UUID{Bytes: record.AdminID, Valid: true},
			TokenDigest: record.TokenDigest,
			CreatedAt:   pgtype.Timestamptz{Time: now, Valid: true},
			ExpiresAt:   pgtype.Timestamptz{Time: record.ExpiresAt.UTC(), Valid: true},
		})
		if err != nil {
			return err
		}

		newCount := stats.Trailing24hCount + 1
		reissueAvailable := now.Add(accounts.BusinessInvitationCooldown)
		if newCount >= accounts.BusinessInvitationWindowMax {
			firstInWindow := now
			if oldest24hIssuedAt != nil {
				firstInWindow = *oldest24hIssuedAt
			}
			windowUnlock := firstInWindow.Add(accounts.BusinessInvitationWindow)
			if windowUnlock.After(reissueAvailable) {
				reissueAvailable = windowUnlock
			}
		}

		summary = accounts.BusinessInvitationSummary{
			AccountID:          uuid.UUID(acc.ID.Bytes),
			DisplayName:        acc.DisplayName,
			Email:              acc.Email,
			AccountStatus:      acc.Status,
			CreatedAt:          acc.CreatedAt.Time.UTC(),
			ActivatedAt:        optionalTime(acc.ActivatedAt),
			ReissueAvailableAt: &reissueAvailable,
			LatestInvitation: accounts.BusinessInvitationDetail{
				ID:                uuid.UUID(inv.ID.Bytes),
				Status:            effectiveInvitationStatus(inv.ConsumedAt, inv.RevokedAt, inv.ExpiresAt.Time.UTC(), now),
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
		return accounts.BusinessInvitationSummary{}, err
	}
	return summary, nil
}

// RevokeBusinessInvitation locks the target business account and marks its open
// unexpired invitation as revoked while keeping the account in pending_activation.
func (s BusinessInvitations) RevokeBusinessInvitation(ctx context.Context, accountID uuid.UUID, now time.Time) (accounts.BusinessInvitationSummary, error) {
	var summary accounts.BusinessInvitationSummary
	now = now.UTC()

	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := accountsql.New(tx)
		acc, err := q.LockBusinessAccountForInvitation(ctx, pgtype.UUID{Bytes: accountID, Valid: true})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return accounts.ErrBusinessAccountNotFound
			}
			return err
		}
		if acc.Role != accounts.RoleBusiness {
			return accounts.ErrBusinessAccountNotFound
		}
		if acc.Status != accounts.StatusPendingActivation {
			return accounts.ErrBusinessInvitationNotOpen
		}

		inv, err := q.RevokeOpenBusinessInvitation(ctx, accountsql.RevokeOpenBusinessInvitationParams{
			AccountID: pgtype.UUID{Bytes: accountID, Valid: true},
			RevokedAt: pgtype.Timestamptz{Time: now, Valid: true},
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return accounts.ErrBusinessInvitationNotOpen
			}
			return err
		}

		stats, err := q.GetBusinessInvitationIssuanceStats(ctx, accountsql.GetBusinessInvitationIssuanceStatsParams{
			AccountID: pgtype.UUID{Bytes: accountID, Valid: true},
			CreatedAt: pgtype.Timestamptz{Time: now.Add(-accounts.BusinessInvitationWindow), Valid: true},
		})
		if err != nil {
			return err
		}

		oldest24hIssuedAt := optionalAnyTime(stats.Oldest24hIssuedAt)
		reissueAvailable := inv.CreatedAt.Time.UTC().Add(accounts.BusinessInvitationCooldown)
		if stats.Trailing24hCount >= accounts.BusinessInvitationWindowMax && oldest24hIssuedAt != nil {
			windowUnlock := oldest24hIssuedAt.Add(accounts.BusinessInvitationWindow)
			if windowUnlock.After(reissueAvailable) {
				reissueAvailable = windowUnlock
			}
		}

		summary = accounts.BusinessInvitationSummary{
			AccountID:          uuid.UUID(acc.ID.Bytes),
			DisplayName:        acc.DisplayName,
			Email:              acc.Email,
			AccountStatus:      acc.Status,
			CreatedAt:          acc.CreatedAt.Time.UTC(),
			ActivatedAt:        optionalTime(acc.ActivatedAt),
			ReissueAvailableAt: &reissueAvailable,
			LatestInvitation: accounts.BusinessInvitationDetail{
				ID:                uuid.UUID(inv.ID.Bytes),
				Status:            effectiveInvitationStatus(inv.ConsumedAt, inv.RevokedAt, inv.ExpiresAt.Time.UTC(), now),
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
		return accounts.BusinessInvitationSummary{}, err
	}
	return summary, nil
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

// GetBusinessInvitationPreview returns non-consuming invitation and account metadata for a token digest.
func (s BusinessInvitations) GetBusinessInvitationPreview(ctx context.Context, tokenDigest []byte) (accounts.BusinessInvitationPreviewRecord, error) {
	q := accountsql.New(s.Pool)
	row, err := q.GetBusinessInvitationByTokenDigest(ctx, tokenDigest)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return accounts.BusinessInvitationPreviewRecord{}, accounts.ErrBusinessInvitationUnusable
		}
		return accounts.BusinessInvitationPreviewRecord{}, err
	}
	return accounts.BusinessInvitationPreviewRecord{
		InvitationID:  uuid.UUID(row.ID.Bytes),
		AccountID:     uuid.UUID(row.AccountID.Bytes),
		DisplayName:   row.DisplayName,
		Email:         row.Email,
		AccountRole:   row.AccountRole,
		AccountStatus: row.AccountStatus,
		ExpiresAt:     row.ExpiresAt.Time.UTC(),
		ConsumedAt:    optionalTime(row.ConsumedAt),
		RevokedAt:     optionalTime(row.RevokedAt),
	}, nil
}

// ActivateBusinessAccount locks the target account then invitation, reverifies eligibility
// and expiry, activates the account, consumes the invitation, and issues a refresh grant.
func (s BusinessInvitations) ActivateBusinessAccount(ctx context.Context, record accounts.ActivateBusinessAccountRecord) (accounts.SessionAccount, error) {
	var sessionAccount accounts.SessionAccount
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := accountsql.New(tx)
		accountID, err := q.GetBusinessInvitationAccountIDByTokenDigest(ctx, record.TokenDigest)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return accounts.ErrBusinessInvitationUnusable
			}
			return err
		}

		acc, err := q.LockBusinessAccountForInvitation(ctx, accountID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return accounts.ErrBusinessInvitationUnusable
			}
			return err
		}
		if acc.Role != accounts.RoleBusiness || acc.Status != accounts.StatusPendingActivation {
			return accounts.ErrBusinessInvitationUnusable
		}

		inv, err := q.LockBusinessInvitationByTokenDigest(ctx, record.TokenDigest)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return accounts.ErrBusinessInvitationUnusable
			}
			return err
		}
		if inv.ConsumedAt.Valid || inv.RevokedAt.Valid {
			return accounts.ErrBusinessInvitationUnusable
		}
		if !record.Now.Before(inv.ExpiresAt.Time) {
			return accounts.ErrBusinessInvitationExpired
		}

		nowTS := pgtype.Timestamptz{Time: record.Now.UTC(), Valid: true}
		activated, err := q.ActivateBusinessAccount(ctx, accountsql.ActivateBusinessAccountParams{
			ID:           accountID,
			PasswordHash: &record.PasswordHash,
			AvatarUrl:    record.AvatarURL,
			ActivatedAt:  nowTS,
		})
		if err != nil {
			return err
		}

		if err := q.ConsumeBusinessInvitation(ctx, accountsql.ConsumeBusinessInvitationParams{
			ID:         inv.ID,
			ConsumedAt: nowTS,
		}); err != nil {
			return err
		}

		deadline := pgtype.Timestamptz{Time: record.RefreshExpiresAt.UTC(), Valid: true}
		grantID, err := q.InsertRefreshGrant(ctx, accountsql.InsertRefreshGrantParams{
			AccountID: accountID,
			ExpiresAt: deadline,
		})
		if err != nil {
			return err
		}
		if err := q.InsertRefreshToken(ctx, accountsql.InsertRefreshTokenParams{
			TokenDigest: record.RefreshDigest[:],
			GrantID:     grantID,
			ExpiresAt:   deadline,
		}); err != nil {
			return err
		}

		sessionAccount = accounts.SessionAccount{
			ID:          uuid.UUID(activated.ID.Bytes).String(),
			Role:        activated.Role,
			DisplayName: activated.DisplayName,
			Email:       activated.Email,
			AvatarURL:   activated.AvatarUrl,
		}
		return nil
	})
	if err != nil {
		return accounts.SessionAccount{}, err
	}
	return sessionAccount, nil
}
