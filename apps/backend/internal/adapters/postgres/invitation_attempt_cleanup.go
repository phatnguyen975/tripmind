package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/groupsql"
)

const maxInvitationAttemptCleanupBatchSize = 1000

// InvitationAttemptCleaner purges ended invitation attempt windows. Window is
// the configured window length, the same one the attempt counting uses.
type InvitationAttemptCleaner struct {
	Pool   *pgxpool.Pool
	Window time.Duration
}

// PurgeEndedInvitationAttemptWindows deletes at most batchSize windows that
// have ended at the instant now, that is whose start plus the window length is
// at or before now, and returns how many it deleted. A window still running
// is never touched. A batch size outside 1 to 1000, or a missing window length,
// is refused without deleting anything.
func (s InvitationAttemptCleaner) PurgeEndedInvitationAttemptWindows(ctx context.Context, now time.Time, batchSize int) (int, error) {
	if batchSize < 1 || batchSize > maxInvitationAttemptCleanupBatchSize {
		return 0, errors.New("invitation attempt cleanup batch size is outside the allowed range")
	}
	if s.Window < time.Second {
		return 0, errors.New("invitation attempt cleanup window is not configured")
	}
	if s.Pool == nil {
		return 0, errors.New("invitation attempt cleanup store is not configured")
	}
	deleted, err := groupsql.New(s.Pool).DeleteEndedInvitationAttemptWindows(ctx, groupsql.DeleteEndedInvitationAttemptWindowsParams{
		WindowStartedAt: pgtype.Timestamptz{Time: now.UTC().Add(-s.Window), Valid: true},
		Limit:           int32(batchSize),
	})
	if err != nil {
		return 0, fmt.Errorf("purge ended invitation attempt windows: %w", err)
	}
	return int(deleted), nil
}
