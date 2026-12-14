package planning

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	// DefaultIndividualDailyLimit is the product default for individual Agent Mode runs.
	DefaultIndividualDailyLimit = 5
	// DefaultGroupDailyLimit is the product default for group Agent Mode runs.
	DefaultGroupDailyLimit = 10
	// MaxAgentDailyLimit is the maximum configurable daily limit.
	MaxAgentDailyLimit = 100
	// DefaultAgentUsageLimitChangesLimit is the default page size for change history.
	DefaultAgentUsageLimitChangesLimit = 20
	// MaxAgentUsageLimitChangesLimit is the maximum page size for change history.
	MaxAgentUsageLimitChangesLimit = 50
)

var (
	// ErrAgentUsageLimitNotFound indicates an unknown daily usage limit scope.
	ErrAgentUsageLimitNotFound = errors.New("agent usage limit not found")
	// ErrInvalidAgentUsageLimit indicates a dailyLimit outside 0..100.
	ErrInvalidAgentUsageLimit = errors.New("invalid agent usage limit")
	// ErrInvalidAgentUsageLimitRevision indicates a non-positive revision.
	ErrInvalidAgentUsageLimitRevision = errors.New("invalid agent usage limit revision")
	// ErrAgentUsageLimitRevisionStale indicates the provided revision is no longer current.
	ErrAgentUsageLimitRevisionStale = errors.New("agent usage limit revision stale")
)

// AgentUsageLimitRevisionStaleError reports a stale revision conflict with the current setting.
type AgentUsageLimitRevisionStaleError struct {
	CurrentLimit AgentUsageLimit
}

func (e *AgentUsageLimitRevisionStaleError) Error() string {
	return ErrAgentUsageLimitRevisionStale.Error()
}

func (e *AgentUsageLimitRevisionStaleError) Is(target error) bool {
	return target == ErrAgentUsageLimitRevisionStale
}

// AgentUsageLimit represents the current administrator setting for one daily allowance scope.
type AgentUsageLimit struct {
	Scope         AgentUsageScope
	DailyLimit    int
	DefaultLimit  int
	IsDefault     bool
	Revision      int64
	LastChangedAt *time.Time
}

// AgentUsageLimits holds both global daily Agent Mode settings.
type AgentUsageLimits struct {
	Individual AgentUsageLimit
	Group      AgentUsageLimit
}

// AgentUsageLimitActor identifies the administrator who changed a limit.
type AgentUsageLimitActor struct {
	AccountID   string
	DisplayName string
}

// AgentUsageLimitChange represents one append-only limit change record.
type AgentUsageLimitChange struct {
	ChangeID      string
	Scope         AgentUsageScope
	PreviousLimit int
	NewLimit      int
	Revision      int64
	ChangedAt     time.Time
	ChangedBy     AgentUsageLimitActor
}

// AgentUsageLimitChangeFilter selects a page of limit changes.
type AgentUsageLimitChangeFilter struct {
	Scope    *AgentUsageScope
	Limit    int
	CursorAt *time.Time
	CursorID string
}

// AgentUsageLimitChangePage is one cursor-paginated page of limit changes.
type AgentUsageLimitChangePage struct {
	Items      []AgentUsageLimitChange
	NextCursor *string
}

// AgentUsageLimitChangedEvent is emitted when an administrator commits a limit change.
type AgentUsageLimitChangedEvent struct {
	Scope         AgentUsageScope
	PreviousLimit int
	NewLimit      int
	ChangedAt     time.Time
}

// AgentUsageLimitStore persists and queries administrator daily usage limits.
type AgentUsageLimitStore interface {
	ReadUsageLimits(ctx context.Context) (AgentUsageLimits, error)
	ChangeUsageLimit(ctx context.Context, scope AgentUsageScope, dailyLimit int, expectedRevision int64, adminID string, changedAt time.Time) (AgentUsageLimit, *AgentUsageLimitChangedEvent, error)
	ListUsageLimitChanges(ctx context.Context, filter AgentUsageLimitChangeFilter) (AgentUsageLimitChangePage, error)
}

// AgentUsageLimitsService coordinates administrator reads, revision-checked updates, and history.
type AgentUsageLimitsService struct {
	Store          AgentUsageLimitStore
	Now            func() time.Time
	OnLimitChanged func(context.Context, AgentUsageLimitChangedEvent)
}

// Get returns both global daily Agent Mode limits.
func (s AgentUsageLimitsService) Get(ctx context.Context) (AgentUsageLimits, error) {
	return s.Store.ReadUsageLimits(ctx)
}

// Change updates one scope's daily limit if the expected revision matches.
func (s AgentUsageLimitsService) Change(ctx context.Context, adminID string, scope AgentUsageScope, dailyLimit int, revision int64) (AgentUsageLimit, error) {
	if !ValidAgentUsageScope(scope) {
		return AgentUsageLimit{}, ErrAgentUsageLimitNotFound
	}
	if dailyLimit < 0 || dailyLimit > MaxAgentDailyLimit {
		return AgentUsageLimit{}, ErrInvalidAgentUsageLimit
	}
	if revision <= 0 {
		return AgentUsageLimit{}, ErrInvalidAgentUsageLimitRevision
	}
	now := time.Now().UTC()
	if s.Now != nil {
		now = s.Now().UTC()
	}
	updated, event, err := s.Store.ChangeUsageLimit(ctx, scope, dailyLimit, revision, adminID, now)
	if err != nil {
		return AgentUsageLimit{}, err
	}
	if event != nil && s.OnLimitChanged != nil {
		s.OnLimitChanged(ctx, *event)
	}
	return updated, nil
}

// ListChanges returns a newest-first, cursor-paginated page of limit changes.
func (s AgentUsageLimitsService) ListChanges(ctx context.Context, filter AgentUsageLimitChangeFilter) (AgentUsageLimitChangePage, error) {
	if filter.Limit <= 0 {
		filter.Limit = DefaultAgentUsageLimitChangesLimit
	}
	return s.Store.ListUsageLimitChanges(ctx, filter)
}

// ValidAgentUsageScope reports whether scope is a supported daily allowance scope.
func ValidAgentUsageScope(scope AgentUsageScope) bool {
	return scope == AgentUsageScopeIndividual || scope == AgentUsageScopeGroup
}

// DefaultLimitForScope returns the product default daily limit for scope.
func DefaultLimitForScope(scope AgentUsageScope) int {
	if scope == AgentUsageScopeGroup {
		return DefaultGroupDailyLimit
	}
	return DefaultIndividualDailyLimit
}

// EncodeAgentUsageLimitChangeCursor encodes a stable (changedAt, changeID) cursor.
func EncodeAgentUsageLimitChangeCursor(changedAt time.Time, changeID string) string {
	raw := fmt.Sprintf("%s|%s", changedAt.UTC().Format(time.RFC3339Nano), changeID)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeAgentUsageLimitChangeCursor decodes a cursor produced by EncodeAgentUsageLimitChangeCursor.
func DecodeAgentUsageLimitChangeCursor(cursor string) (time.Time, string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", errors.New("invalid cursor encoding")
	}
	parts := strings.Split(string(decoded), "|")
	if len(parts) != 2 {
		return time.Time{}, "", errors.New("invalid cursor format")
	}
	at, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", errors.New("invalid cursor timestamp")
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return time.Time{}, "", errors.New("invalid cursor id")
	}
	return at.UTC(), id.String(), nil
}
