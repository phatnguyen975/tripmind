package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/accountsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// ManagedAccountStore implements accounts.ManagedAccountListStore and accounts.ManagedAccountInspectStore.
type ManagedAccountStore struct {
	pool    *pgxpool.Pool
	queries *accountsql.Queries
}

// NewManagedAccountStore constructs a ManagedAccountStore.
func NewManagedAccountStore(pool *pgxpool.Pool) *ManagedAccountStore {
	return &ManagedAccountStore{
		pool:    pool,
		queries: accountsql.New(pool),
	}
}

// ListManagedAccountsBrowse returns a keyset-paginated page of managed accounts ordered by (created_at DESC, id DESC).
func (s *ManagedAccountStore) ListManagedAccountsBrowse(ctx context.Context, query accounts.ManagedAccountBrowseQuery) ([]accounts.ManagedAccountSummary, error) {
	var cursorCreatedAt pgtype.Timestamptz
	if query.CursorCreatedAt != nil {
		cursorCreatedAt = pgtype.Timestamptz{Time: query.CursorCreatedAt.UTC(), Valid: true}
	}
	var cursorID pgtype.UUID
	if query.CursorID != nil {
		cursorID = pgtype.UUID{Bytes: *query.CursorID, Valid: true}
	}

	rows, err := s.queries.ListManagedAccountsBrowse(ctx, accountsql.ListManagedAccountsBrowseParams{
		Role:            query.Role,
		Status:          query.Status,
		CursorCreatedAt: cursorCreatedAt,
		CursorID:        cursorID,
		LimitRows:       int32(query.Limit),
	})
	if err != nil {
		return nil, err
	}

	items := make([]accounts.ManagedAccountSummary, len(rows))
	for i, r := range rows {
		items[i] = accounts.ManagedAccountSummary{
			AccountID:   uuid.UUID(r.ID.Bytes),
			DisplayName: r.DisplayName,
			Email:       r.Email,
			AvatarURL:   r.AvatarUrl,
			Role:        r.Role,
			Status:      r.Status,
			CreatedAt:   r.CreatedAt.Time.UTC(),
			ActivatedAt: optionalTime(r.ActivatedAt),
		}
	}
	return items, nil
}

// ListManagedAccountsSearch returns a keyset-paginated page of managed accounts matching q.
func (s *ManagedAccountStore) ListManagedAccountsSearch(ctx context.Context, query accounts.ManagedAccountSearchQuery) ([]accounts.ManagedAccountSearchRow, error) {
	var cursorID pgtype.UUID
	if query.CursorID != nil {
		cursorID = pgtype.UUID{Bytes: *query.CursorID, Valid: true}
	}

	rows, err := s.queries.ListManagedAccountsSearch(ctx, accountsql.ListManagedAccountsSearchParams{
		Q:           query.Q,
		Role:        query.Role,
		Status:      query.Status,
		CursorExact: query.CursorExact,
		CursorRank:  query.CursorRank,
		CursorID:    cursorID,
		LimitRows:   int32(query.Limit),
	})
	if err != nil {
		return nil, err
	}

	items := make([]accounts.ManagedAccountSearchRow, len(rows))
	for i, r := range rows {
		items[i] = accounts.ManagedAccountSearchRow{
			Summary: accounts.ManagedAccountSummary{
				AccountID:   uuid.UUID(r.ID.Bytes),
				DisplayName: r.DisplayName,
				Email:       r.Email,
				AvatarURL:   r.AvatarUrl,
				Role:        r.Role,
				Status:      r.Status,
				CreatedAt:   r.CreatedAt.Time.UTC(),
				ActivatedAt: optionalTime(r.ActivatedAt),
			},
			IsExactEmail: r.IsExactEmail,
			Rank:         r.Rank,
		}
	}
	return items, nil
}

// GetManagedAccount returns administrative details, sign-in methods, active session count, and status history.
func (s *ManagedAccountStore) GetManagedAccount(ctx context.Context, accountID uuid.UUID) (accounts.ManagedAccountDetail, error) {
	pgAccountID := pgtype.UUID{Bytes: accountID, Valid: true}
	row, err := s.queries.GetManagedAccountByID(ctx, pgAccountID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return accounts.ManagedAccountDetail{}, accounts.ErrManagedAccountNotFound
		}
		return accounts.ManagedAccountDetail{}, err
	}

	providers, err := s.queries.ListManagedAccountProviders(ctx, pgAccountID)
	if err != nil {
		return accounts.ManagedAccountDetail{}, err
	}
	if providers == nil {
		providers = []string{}
	}

	activeCount, err := s.queries.CountActiveRefreshGrantsByAccount(ctx, pgAccountID)
	if err != nil {
		return accounts.ManagedAccountDetail{}, err
	}

	historyRows, err := s.queries.ListAccountStatusActions(ctx, pgAccountID)
	if err != nil {
		return accounts.ManagedAccountDetail{}, err
	}

	history := make([]accounts.StatusActionEntry, len(historyRows))
	for i, h := range historyRows {
		history[i] = accounts.StatusActionEntry{
			ActionID: uuid.UUID(h.ID.Bytes),
			Action:   h.Action,
			Reason:   h.Reason,
			ActedAt:  h.ActedAt.Time.UTC(),
			Actor: accounts.StatusActionActor{
				AccountID:   uuid.UUID(h.AdminID.Bytes),
				DisplayName: h.AdminDisplayName,
				Email:       h.AdminEmail,
			},
			DeliveryState:     h.DeliveryState,
			DeliveryErrorCode: h.DeliveryErrorCode,
		}
	}

	hasLocalPassword, _ := row.HasLocalPassword.(bool)
	return accounts.ManagedAccountDetail{
		AccountID:   uuid.UUID(row.ID.Bytes),
		DisplayName: row.DisplayName,
		Email:       row.Email,
		AvatarURL:   row.AvatarUrl,
		Role:        row.Role,
		Status:      row.Status,
		CreatedAt:   row.CreatedAt.Time.UTC(),
		ActivatedAt: optionalTime(row.ActivatedAt),
		SignInMethods: accounts.SignInMethods{
			HasLocalPassword: hasLocalPassword,
			LinkedProviders:  providers,
		},
		ActiveSessionCount: activeCount,
		StatusHistory:      history,
	}, nil
}

// SuspendManagedAccount atomically suspends a managed account, revokes sessions/invitations, and logs the action.
func (r *ManagedAccountStore) SuspendManagedAccount(
	ctx context.Context,
	input accounts.SuspendManagedAccountInput,
	actionID uuid.UUID,
	actedAt time.Time,
) (accounts.ManagedAccountDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return accounts.ManagedAccountDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)
	pgAccountID := pgtype.UUID{Bytes: input.AccountID, Valid: true}
	locked, err := q.LockManagedAccountForUpdate(ctx, pgAccountID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return accounts.ManagedAccountDetail{}, accounts.ErrManagedAccountNotFound
		}
		return accounts.ManagedAccountDetail{}, err
	}
	if locked.Status == accounts.StatusSuspended {
		return accounts.ManagedAccountDetail{}, accounts.ErrAccountAlreadySuspended
	}

	if err := q.SuspendManagedAccount(ctx, pgAccountID); err != nil {
		return accounts.ManagedAccountDetail{}, err
	}
	if err := q.RevokeAccountRefreshGrants(ctx, pgAccountID); err != nil {
		return accounts.ManagedAccountDetail{}, err
	}
	if locked.Status == accounts.StatusPendingActivation {
		if err := q.RevokeOpenBusinessInvitations(ctx, pgAccountID); err != nil {
			return accounts.ManagedAccountDetail{}, err
		}
		if err := q.RevokeOpenMemberActivationChallenges(ctx, pgAccountID); err != nil {
			return accounts.ManagedAccountDetail{}, err
		}
	}
	reason := input.Reason
	if err := q.InsertAccountStatusAction(ctx, accountsql.InsertAccountStatusActionParams{
		ID:        pgtype.UUID{Bytes: actionID, Valid: true},
		AccountID: pgAccountID,
		AdminID:   pgtype.UUID{Bytes: input.AdminID, Valid: true},
		Action:    "suspend",
		Reason:    &reason,
		ActedAt:   pgtype.Timestamptz{Time: actedAt.UTC(), Valid: true},
	}); err != nil {
		return accounts.ManagedAccountDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return accounts.ManagedAccountDetail{}, err
	}
	return r.GetManagedAccount(ctx, input.AccountID)
}

// UpdateStatusActionDelivery records the post-commit email delivery outcome for a status action.
func (r *ManagedAccountStore) UpdateStatusActionDelivery(ctx context.Context, actionID uuid.UUID, state string, errorCode *string) error {
	return r.queries.UpdateAccountStatusActionDelivery(ctx, accountsql.UpdateAccountStatusActionDeliveryParams{
		ID:                pgtype.UUID{Bytes: actionID, Valid: true},
		DeliveryState:     state,
		DeliveryErrorCode: errorCode,
	})
}

// ReactivateManagedAccount atomically reactivates a suspended managed account and logs the action.
func (r *ManagedAccountStore) ReactivateManagedAccount(
	ctx context.Context,
	input accounts.ReactivateManagedAccountInput,
	actionID uuid.UUID,
	actedAt time.Time,
) (accounts.ManagedAccountDetail, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return accounts.ManagedAccountDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)
	pgAccountID := pgtype.UUID{Bytes: input.AccountID, Valid: true}
	locked, err := q.LockManagedAccountForUpdate(ctx, pgAccountID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return accounts.ManagedAccountDetail{}, accounts.ErrManagedAccountNotFound
		}
		return accounts.ManagedAccountDetail{}, err
	}
	if locked.Status != accounts.StatusSuspended {
		return accounts.ManagedAccountDetail{}, accounts.ErrAccountNotSuspended
	}

	if _, err := q.ReactivateManagedAccount(ctx, pgAccountID); err != nil {
		return accounts.ManagedAccountDetail{}, err
	}
	if err := q.InsertAccountStatusAction(ctx, accountsql.InsertAccountStatusActionParams{
		ID:        pgtype.UUID{Bytes: actionID, Valid: true},
		AccountID: pgAccountID,
		AdminID:   pgtype.UUID{Bytes: input.AdminID, Valid: true},
		Action:    "reactivate",
		Reason:    input.Reason,
		ActedAt:   pgtype.Timestamptz{Time: actedAt.UTC(), Valid: true},
	}); err != nil {
		return accounts.ManagedAccountDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return accounts.ManagedAccountDetail{}, err
	}
	return r.GetManagedAccount(ctx, input.AccountID)
}
