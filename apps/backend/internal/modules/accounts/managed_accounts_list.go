package accounts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	DefaultManagedAccountsLimit = 20
	MaxManagedAccountsLimit     = 50
	MaxManagedAccountsQueryLen  = 254
	MaxManagedAccountsCursorLen = 512
)

// InvalidQueryParameter describes one rejected query parameter for GET /admin/accounts.
type InvalidQueryParameter struct {
	Name    string
	Code    string
	Message string
}

// InvalidManagedAccountQueryError is returned when list query parameters fail validation.
type InvalidManagedAccountQueryError struct {
	InvalidParameters []InvalidQueryParameter
}

func (e *InvalidManagedAccountQueryError) Error() string {
	return "invalid managed account query"
}

// ManagedAccountSummary represents one managed account item in GET /admin/accounts.
type ManagedAccountSummary struct {
	AccountID   uuid.UUID
	DisplayName string
	Email       string
	AvatarURL   *string
	Role        string
	Status      string
	CreatedAt   time.Time
	ActivatedAt *time.Time
}

// ManagedAccountSearchRow extends ManagedAccountSummary with search ranking keys for cursor pagination.
type ManagedAccountSearchRow struct {
	Summary      ManagedAccountSummary
	IsExactEmail bool
	Rank         float64
}

// ManagedAccountBrowseQuery is the validated persistence query for browse mode (blank q).
type ManagedAccountBrowseQuery struct {
	Role            *string
	Status          *string
	CursorCreatedAt *time.Time
	CursorID        *uuid.UUID
	Limit           int
}

// ManagedAccountSearchQuery is the validated persistence query for search mode (nonblank q).
type ManagedAccountSearchQuery struct {
	Q           string
	Role        *string
	Status      *string
	CursorExact *bool
	CursorRank  *float64
	CursorID    *uuid.UUID
	Limit       int
}

// ListManagedAccountsInput holds raw caller inputs for listing managed accounts.
type ListManagedAccountsInput struct {
	Q      string
	Role   string
	Status string
	Limit  int
	Cursor string
}

// ManagedAccountPage is the paginated result of ListManagedAccounts.
type ManagedAccountPage struct {
	Items      []ManagedAccountSummary
	NextCursor *string
}

// ManagedAccountListStore defines the persistence port for listing managed accounts.
type ManagedAccountListStore interface {
	ListManagedAccountsBrowse(ctx context.Context, query ManagedAccountBrowseQuery) ([]ManagedAccountSummary, error)
	ListManagedAccountsSearch(ctx context.Context, query ManagedAccountSearchQuery) ([]ManagedAccountSearchRow, error)
}

// ManagedAccountListService validates list parameters and orchestrates keyset pagination.
type ManagedAccountListService struct {
	store ManagedAccountListStore
}

// NewManagedAccountListService constructs a ManagedAccountListService.
func NewManagedAccountListService(store ManagedAccountListStore) *ManagedAccountListService {
	return &ManagedAccountListService{store: store}
}

type managedAccountBrowseCursor struct {
	C  time.Time `json:"c"`
	ID uuid.UUID `json:"id"`
}

type managedAccountSearchCursor struct {
	E  bool      `json:"e"`
	R  float64   `json:"r"`
	ID uuid.UUID `json:"id"`
}

// List validates inputs, queries the store with limit+1, and builds the nextCursor.
func (s *ManagedAccountListService) List(ctx context.Context, input ListManagedAccountsInput) (ManagedAccountPage, error) {
	q := strings.TrimSpace(input.Q)
	var invalid []InvalidQueryParameter

	if utf8.RuneCountInString(q) > MaxManagedAccountsQueryLen {
		invalid = append(invalid, InvalidQueryParameter{
			Name:    "q",
			Code:    "tooLong",
			Message: fmt.Sprintf("Search query must be at most %d characters.", MaxManagedAccountsQueryLen),
		})
	}

	var rolePtr *string
	if input.Role != "" {
		if input.Role != RoleMember && input.Role != RoleBusiness {
			invalid = append(invalid, InvalidQueryParameter{
				Name:    "role",
				Code:    "invalidValue",
				Message: "Choose member or business.",
			})
		} else {
			r := input.Role
			rolePtr = &r
		}
	}

	var statusPtr *string
	if input.Status != "" {
		switch input.Status {
		case StatusPendingActivation, StatusActive, StatusSuspended:
			st := input.Status
			statusPtr = &st
		default:
			invalid = append(invalid, InvalidQueryParameter{
				Name:    "status",
				Code:    "invalidValue",
				Message: "Choose pending_activation, active, or suspended.",
			})
		}
	}

	if input.Limit < 1 || input.Limit > MaxManagedAccountsLimit {
		invalid = append(invalid, InvalidQueryParameter{
			Name:    "limit",
			Code:    "outOfRange",
			Message: fmt.Sprintf("Limit must be between 1 and %d.", MaxManagedAccountsLimit),
		})
	}

	if len(input.Cursor) > MaxManagedAccountsCursorLen {
		invalid = append(invalid, InvalidQueryParameter{
			Name:    "cursor",
			Code:    "invalidCursor",
			Message: "Cursor is malformed.",
		})
	}

	if q == "" {
		var cursorCreatedAt *time.Time
		var cursorID *uuid.UUID
		if input.Cursor != "" && len(input.Cursor) <= MaxManagedAccountsCursorLen {
			c, err := decodeBrowseCursor(input.Cursor)
			if err != nil {
				invalid = append(invalid, InvalidQueryParameter{
					Name:    "cursor",
					Code:    "invalidCursor",
					Message: "Cursor is malformed.",
				})
			} else {
				cursorCreatedAt = &c.C
				cursorID = &c.ID
			}
		}
		if len(invalid) > 0 {
			return ManagedAccountPage{}, &InvalidManagedAccountQueryError{InvalidParameters: invalid}
		}

		rows, err := s.store.ListManagedAccountsBrowse(ctx, ManagedAccountBrowseQuery{
			Role:            rolePtr,
			Status:          statusPtr,
			CursorCreatedAt: cursorCreatedAt,
			CursorID:        cursorID,
			Limit:           input.Limit + 1,
		})
		if err != nil {
			return ManagedAccountPage{}, err
		}
		var nextCursor *string
		if len(rows) > input.Limit {
			rows = rows[:input.Limit]
			last := rows[len(rows)-1]
			encoded := encodeBrowseCursor(last.CreatedAt, last.AccountID)
			nextCursor = &encoded
		}
		if rows == nil {
			rows = []ManagedAccountSummary{}
		}
		return ManagedAccountPage{Items: rows, NextCursor: nextCursor}, nil
	}

	var cursorExact *bool
	var cursorRank *float64
	var cursorID *uuid.UUID
	if input.Cursor != "" && len(input.Cursor) <= MaxManagedAccountsCursorLen {
		c, err := decodeSearchCursor(input.Cursor)
		if err != nil {
			invalid = append(invalid, InvalidQueryParameter{
				Name:    "cursor",
				Code:    "invalidCursor",
				Message: "Cursor is malformed.",
			})
		} else {
			cursorExact = &c.E
			cursorRank = &c.R
			cursorID = &c.ID
		}
	}
	if len(invalid) > 0 {
		return ManagedAccountPage{}, &InvalidManagedAccountQueryError{InvalidParameters: invalid}
	}

	rows, err := s.store.ListManagedAccountsSearch(ctx, ManagedAccountSearchQuery{
		Q:           q,
		Role:        rolePtr,
		Status:      statusPtr,
		CursorExact: cursorExact,
		CursorRank:  cursorRank,
		CursorID:    cursorID,
		Limit:       input.Limit + 1,
	})
	if err != nil {
		return ManagedAccountPage{}, err
	}

	var nextCursor *string
	if len(rows) > input.Limit {
		rows = rows[:input.Limit]
		last := rows[len(rows)-1]
		encoded := encodeSearchCursor(last.IsExactEmail, last.Rank, last.Summary.AccountID)
		nextCursor = &encoded
	}

	items := make([]ManagedAccountSummary, len(rows))
	for i, r := range rows {
		items[i] = r.Summary
	}
	return ManagedAccountPage{Items: items, NextCursor: nextCursor}, nil
}

func encodeBrowseCursor(createdAt time.Time, id uuid.UUID) string {
	raw, _ := json.Marshal(managedAccountBrowseCursor{C: createdAt.UTC(), ID: id})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeBrowseCursor(token string) (managedAccountBrowseCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return managedAccountBrowseCursor{}, err
	}
	var c managedAccountBrowseCursor
	if err := json.Unmarshal(raw, &c); err != nil {
		return managedAccountBrowseCursor{}, err
	}
	if c.C.IsZero() || c.ID == uuid.Nil {
		return managedAccountBrowseCursor{}, fmt.Errorf("incomplete cursor")
	}
	return c, nil
}

func encodeSearchCursor(exact bool, rank float64, id uuid.UUID) string {
	raw, _ := json.Marshal(managedAccountSearchCursor{E: exact, R: rank, ID: id})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeSearchCursor(token string) (managedAccountSearchCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return managedAccountSearchCursor{}, err
	}
	var c managedAccountSearchCursor
	if err := json.Unmarshal(raw, &c); err != nil {
		return managedAccountSearchCursor{}, err
	}
	if c.ID == uuid.Nil {
		return managedAccountSearchCursor{}, fmt.Errorf("incomplete cursor")
	}
	return c, nil
}
