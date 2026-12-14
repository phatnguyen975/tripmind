package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningAgentUsageLimits persists and queries administrator daily Agent Mode limits.
type PlanningAgentUsageLimits struct {
	Pool *pgxpool.Pool
}

// ReadUsageLimits returns both global daily Agent Mode limits.
func (a PlanningAgentUsageLimits) ReadUsageLimits(ctx context.Context) (planning.AgentUsageLimits, error) {
	rows, err := planningsql.New(a.Pool).ReadAgentUsageLimits(ctx)
	if err != nil {
		return planning.AgentUsageLimits{}, fmt.Errorf("read agent usage limits: %w", err)
	}
	var result planning.AgentUsageLimits
	for _, row := range rows {
		limit := mapAgentUsageLimit(row)
		switch limit.Scope {
		case planning.AgentUsageScopeIndividual:
			result.Individual = limit
		case planning.AgentUsageScopeGroup:
			result.Group = limit
		}
	}
	if result.Individual.Scope == "" || result.Group.Scope == "" {
		return planning.AgentUsageLimits{}, errors.New("agent quota settings missing required scopes")
	}
	return result, nil
}

// ChangeUsageLimit atomically updates one scope's daily limit when expectedRevision matches.
func (a PlanningAgentUsageLimits) ChangeUsageLimit(
	ctx context.Context,
	scope planning.AgentUsageScope,
	dailyLimit int,
	expectedRevision int64,
	adminID string,
	changedAt time.Time,
) (planning.AgentUsageLimit, *planning.AgentUsageLimitChangedEvent, error) {
	adminUUID, err := parseUUID(adminID)
	if err != nil {
		return planning.AgentUsageLimit{}, nil, fmt.Errorf("parse admin id: %w", err)
	}

	tx, err := a.Pool.Begin(ctx)
	if err != nil {
		return planning.AgentUsageLimit{}, nil, fmt.Errorf("begin usage limit change tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := planningsql.New(tx)
	row, err := q.LockAgentUsageLimitForUpdate(ctx, string(scope))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return planning.AgentUsageLimit{}, nil, planning.ErrAgentUsageLimitNotFound
		}
		return planning.AgentUsageLimit{}, nil, fmt.Errorf("lock agent usage limit: %w", err)
	}

	current := mapAgentUsageLimit(row)
	if current.Revision != expectedRevision {
		return planning.AgentUsageLimit{}, nil, &planning.AgentUsageLimitRevisionStaleError{
			CurrentLimit: current,
		}
	}
	if current.DailyLimit == dailyLimit {
		return current, nil, nil
	}

	nextRevision := current.Revision + 1
	changedUTC := changedAt.UTC()
	ts := pgtype.Timestamptz{Time: changedUTC, Valid: true}

	updatedRow, err := q.UpdateAgentUsageLimit(ctx, planningsql.UpdateAgentUsageLimitParams{
		DailyLimit:    int32(dailyLimit),
		Revision:      nextRevision,
		LastChangedAt: ts,
		Scope:         string(scope),
	})
	if err != nil {
		return planning.AgentUsageLimit{}, nil, fmt.Errorf("update agent usage limit: %w", err)
	}

	changeUUID := pgtype.UUID{Bytes: uuid.New(), Valid: true}
	if _, err := q.InsertAgentUsageLimitChange(ctx, planningsql.InsertAgentUsageLimitChangeParams{
		ID:            changeUUID,
		Scope:         string(scope),
		PreviousLimit: int32(current.DailyLimit),
		NewLimit:      int32(dailyLimit),
		Revision:      nextRevision,
		AdminID:       adminUUID,
		ChangedAt:     ts,
	}); err != nil {
		return planning.AgentUsageLimit{}, nil, fmt.Errorf("insert agent usage limit change: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return planning.AgentUsageLimit{}, nil, fmt.Errorf("commit agent usage limit change: %w", err)
	}

	event := &planning.AgentUsageLimitChangedEvent{
		Scope:         scope,
		PreviousLimit: current.DailyLimit,
		NewLimit:      dailyLimit,
		ChangedAt:     changedUTC,
	}
	return mapAgentUsageLimit(updatedRow), event, nil
}

// ListUsageLimitChanges returns a newest-first, cursor-paginated page of limit changes.
func (a PlanningAgentUsageLimits) ListUsageLimitChanges(
	ctx context.Context,
	filter planning.AgentUsageLimitChangeFilter,
) (planning.AgentUsageLimitChangePage, error) {
	var scopeArg *string
	if filter.Scope != nil {
		s := string(*filter.Scope)
		scopeArg = &s
	}
	var cursorAt pgtype.Timestamptz
	var cursorID pgtype.UUID
	if filter.CursorAt != nil && filter.CursorID != "" {
		parsedID, err := parseUUID(filter.CursorID)
		if err != nil {
			return planning.AgentUsageLimitChangePage{}, fmt.Errorf("parse cursor id: %w", err)
		}
		cursorAt = pgtype.Timestamptz{Time: filter.CursorAt.UTC(), Valid: true}
		cursorID = parsedID
	}

	rows, err := planningsql.New(a.Pool).ListAgentUsageLimitChanges(ctx, planningsql.ListAgentUsageLimitChangesParams{
		Scope:           scopeArg,
		CursorChangedAt: cursorAt,
		CursorID:        cursorID,
		PageLimit:       int32(filter.Limit + 1),
	})
	if err != nil {
		return planning.AgentUsageLimitChangePage{}, fmt.Errorf("list agent usage limit changes: %w", err)
	}

	hasMore := len(rows) > filter.Limit
	if hasMore {
		rows = rows[:filter.Limit]
	}

	items := make([]planning.AgentUsageLimitChange, 0, len(rows))
	for _, row := range rows {
		items = append(items, planning.AgentUsageLimitChange{
			ChangeID:      uuid.UUID(row.ID.Bytes).String(),
			Scope:         planning.AgentUsageScope(row.Scope),
			PreviousLimit: int(row.PreviousLimit),
			NewLimit:      int(row.NewLimit),
			Revision:      row.Revision,
			ChangedAt:     row.ChangedAt.Time.UTC(),
			ChangedBy: planning.AgentUsageLimitActor{
				AccountID:   uuid.UUID(row.AdminID.Bytes).String(),
				DisplayName: row.DisplayName,
			},
		})
	}

	var nextCursor *string
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		encoded := planning.EncodeAgentUsageLimitChangeCursor(last.ChangedAt, last.ChangeID)
		nextCursor = &encoded
	}

	return planning.AgentUsageLimitChangePage{
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

func mapAgentUsageLimit(row planningsql.AgentQuotaSetting) planning.AgentUsageLimit {
	scope := planning.AgentUsageScope(row.Scope)
	var lastChanged *time.Time
	if row.LastChangedAt.Valid {
		t := row.LastChangedAt.Time.UTC()
		lastChanged = &t
	}
	return planning.AgentUsageLimit{
		Scope:         scope,
		DailyLimit:    int(row.DailyLimit),
		DefaultLimit:  planning.DefaultLimitForScope(scope),
		IsDefault:     row.Revision == 1 && lastChanged == nil,
		Revision:      row.Revision,
		LastChangedAt: lastChanged,
	}
}
