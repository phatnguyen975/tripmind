package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	BusinessInvitationLifetime         = 72 * time.Hour
	BusinessInvitationCooldown         = 60 * time.Second
	BusinessInvitationWindow           = 24 * time.Hour
	BusinessInvitationWindowMax        = 5
	BusinessDisplayNameMaxLength       = 120
	BusinessInvitationListDefaultLimit = 20
	BusinessInvitationListMaxLimit     = 50
)

const (
	InvitationStatusOpen     = "open"
	InvitationStatusExpired  = "expired"
	InvitationStatusRevoked  = "revoked"
	InvitationStatusConsumed = "consumed"

	DeliveryStatePending = "pending"
	DeliveryStateSent    = "sent"
	DeliveryStateFailed  = "failed"

	DeliveryErrorProviderUnavailable = "provider_unavailable"
)

var (
	ErrBusinessEmailAlreadyInUse      = errors.New("business email already in use")
	ErrInvalidBusinessInvitationQuery = errors.New("invalid business invitation query")
	ErrBusinessAccountNotFound        = errors.New("business account not found")
	ErrBusinessAccountNotPending      = errors.New("business account is not pending activation")
	ErrBusinessInvitationNotOpen      = errors.New("business invitation is not open")
)

// BusinessInvitationRateLimitError describes a 60-second cooldown or 5-per-24-hour cap violation.
type BusinessInvitationRateLimitError struct {
	RetryAfterSeconds int64
	RetryAvailableAt  time.Time
}

func (e *BusinessInvitationRateLimitError) Error() string {
	return "business invitation reissue rate limited"
}

// BusinessInvitationFieldError describes a field-level validation failure.
type BusinessInvitationFieldError struct {
	Pointer string
	Code    string
	Message string
}

// BusinessInvitationValidationError collects field-level validation failures.
type BusinessInvitationValidationError struct {
	Fields []BusinessInvitationFieldError
}

func (e *BusinessInvitationValidationError) Error() string {
	return "invalid business invitation input"
}

// BusinessInvitationDetail is the non-secret metadata of a business invitation.
type BusinessInvitationDetail struct {
	ID                uuid.UUID
	Status            string
	IssuedAt          time.Time
	ExpiresAt         time.Time
	ConsumedAt        *time.Time
	RevokedAt         *time.Time
	DeliveryState     string
	DeliveryErrorCode *string
	IssuedByAdminID   uuid.UUID
}

// BusinessInvitationSummary represents a provisioned business account and its latest invitation.
type BusinessInvitationSummary struct {
	AccountID          uuid.UUID
	DisplayName        string
	Email              string
	AccountStatus      string
	CreatedAt          time.Time
	ActivatedAt        *time.Time
	ReissueAvailableAt *time.Time
	LatestInvitation   BusinessInvitationDetail
}

// CreateBusinessInvitationRecord is the persistence payload for provisioning a business account.
type CreateBusinessInvitationRecord struct {
	AccountID    uuid.UUID
	InvitationID uuid.UUID
	AdminID      uuid.UUID
	DisplayName  string
	Email        string
	TokenDigest  []byte
	IssuedAt     time.Time
	ExpiresAt    time.Time
}

// ListBusinessInvitationsFilter holds validated filter and pagination inputs.
type ListBusinessInvitationsFilter struct {
	AccountStatus    *string
	InvitationStatus *string
	DeliveryState    *string
	Limit            int32
	CursorCreatedAt  *time.Time
	CursorAccountID  *uuid.UUID
	Now              time.Time
	WindowStart      time.Time
}

// ListBusinessInvitationsRow is the raw store row used to compute summary fields.
type ListBusinessInvitationsRow struct {
	AccountID         uuid.UUID
	DisplayName       string
	Email             string
	AccountStatus     string
	CreatedAt         time.Time
	ActivatedAt       *time.Time
	LatestInvitation  BusinessInvitationDetail
	Trailing24hCount  int32
	Oldest24hIssuedAt *time.Time
}

// ListBusinessInvitationsResult is one page of provisioned business accounts.
type ListBusinessInvitationsResult struct {
	Items      []BusinessInvitationSummary
	NextCursor *string
}

// ReissueBusinessInvitationRecord is the persistence payload for reissuing an invitation.
type ReissueBusinessInvitationRecord struct {
	AccountID    uuid.UUID
	InvitationID uuid.UUID
	AdminID      uuid.UUID
	TokenDigest  []byte
	IssuedAt     time.Time
	ExpiresAt    time.Time
	WindowStart  time.Time
}

// BusinessInvitationStore persists and queries business accounts and invitations.
type BusinessInvitationStore interface {
	CreateBusinessInvitation(ctx context.Context, record CreateBusinessInvitationRecord) (BusinessInvitationSummary, error)
	UpdateBusinessInvitationDelivery(ctx context.Context, invitationID uuid.UUID, state string, errorCode *string) (BusinessInvitationDetail, error)
	ListBusinessInvitations(ctx context.Context, filter ListBusinessInvitationsFilter) ([]ListBusinessInvitationsRow, error)
	ReissueBusinessInvitation(ctx context.Context, record ReissueBusinessInvitationRecord) (BusinessInvitationSummary, error)
	RevokeBusinessInvitation(ctx context.Context, accountID uuid.UUID, now time.Time) (BusinessInvitationSummary, error)
}

// BusinessInvitationDelivery sends an activation link to a business recipient.
type BusinessInvitationDelivery interface {
	SendBusinessInvitation(ctx context.Context, email string, displayName string, rawToken string, expiresAt time.Time) error
}

// BusinessInvitationProvisioner provisions pending business accounts and sends initial invitations.
type BusinessInvitationProvisioner struct {
	store    BusinessInvitationStore
	delivery BusinessInvitationDelivery
	now      func() time.Time
}

// NewBusinessInvitationProvisioner constructs a BusinessInvitationProvisioner.
func NewBusinessInvitationProvisioner(store BusinessInvitationStore, delivery BusinessInvitationDelivery, now func() time.Time) *BusinessInvitationProvisioner {
	if now == nil {
		now = time.Now
	}
	return &BusinessInvitationProvisioner{
		store:    store,
		delivery: delivery,
		now:      now,
	}
}

// Provision creates a pending_activation business account, commits its 72-hour invitation,
// and delivers the raw token via the email provider.
func (p *BusinessInvitationProvisioner) Provision(ctx context.Context, adminID uuid.UUID, rawDisplayName string, rawEmail string) (BusinessInvitationSummary, error) {
	displayName, email, err := validateProvisionInput(rawDisplayName, rawEmail)
	if err != nil {
		return BusinessInvitationSummary{}, err
	}

	rawToken, digest, err := generateInvitationToken()
	if err != nil {
		return BusinessInvitationSummary{}, err
	}

	now := p.now().UTC()
	expiresAt := now.Add(BusinessInvitationLifetime)
	record := CreateBusinessInvitationRecord{
		AccountID:    uuid.New(),
		InvitationID: uuid.New(),
		AdminID:      adminID,
		DisplayName:  displayName,
		Email:        email,
		TokenDigest:  digest,
		IssuedAt:     now,
		ExpiresAt:    expiresAt,
	}

	summary, err := p.store.CreateBusinessInvitation(ctx, record)
	if err != nil {
		return BusinessInvitationSummary{}, err
	}

	reissueAt := now.Add(BusinessInvitationCooldown)
	summary.ReissueAvailableAt = &reissueAt

	deliveryState := DeliveryStateSent
	var deliveryErrCode *string
	if sendErr := p.delivery.SendBusinessInvitation(ctx, email, displayName, rawToken, expiresAt); sendErr != nil {
		deliveryState = DeliveryStateFailed
		code := DeliveryErrorProviderUnavailable
		deliveryErrCode = &code
	}

	updated, updateErr := p.store.UpdateBusinessInvitationDelivery(ctx, record.InvitationID, deliveryState, deliveryErrCode)
	if updateErr == nil {
		summary.LatestInvitation = updated
	}
	return summary, nil
}

// BusinessInvitationReissuer reissues 72-hour invitations for pending business accounts.
type BusinessInvitationReissuer struct {
	store    BusinessInvitationStore
	delivery BusinessInvitationDelivery
	now      func() time.Time
}

// NewBusinessInvitationReissuer constructs a BusinessInvitationReissuer.
func NewBusinessInvitationReissuer(store BusinessInvitationStore, delivery BusinessInvitationDelivery, now func() time.Time) *BusinessInvitationReissuer {
	if now == nil {
		now = time.Now
	}
	return &BusinessInvitationReissuer{
		store:    store,
		delivery: delivery,
		now:      now,
	}
}

// Reissue revokes any open invitation, creates a replacement 72-hour invitation,
// and delivers the raw token via the email provider out of transaction.
func (r *BusinessInvitationReissuer) Reissue(ctx context.Context, adminID uuid.UUID, accountID uuid.UUID) (BusinessInvitationSummary, error) {
	rawToken, digest, err := generateInvitationToken()
	if err != nil {
		return BusinessInvitationSummary{}, err
	}

	now := r.now().UTC()
	expiresAt := now.Add(BusinessInvitationLifetime)
	record := ReissueBusinessInvitationRecord{
		AccountID:    accountID,
		InvitationID: uuid.New(),
		AdminID:      adminID,
		TokenDigest:  digest,
		IssuedAt:     now,
		ExpiresAt:    expiresAt,
		WindowStart:  now.Add(-BusinessInvitationWindow),
	}

	summary, err := r.store.ReissueBusinessInvitation(ctx, record)
	if err != nil {
		return BusinessInvitationSummary{}, err
	}

	deliveryState := DeliveryStateSent
	var deliveryErrCode *string
	if sendErr := r.delivery.SendBusinessInvitation(ctx, summary.Email, summary.DisplayName, rawToken, expiresAt); sendErr != nil {
		deliveryState = DeliveryStateFailed
		code := DeliveryErrorProviderUnavailable
		deliveryErrCode = &code
	}

	updated, updateErr := r.store.UpdateBusinessInvitationDelivery(ctx, record.InvitationID, deliveryState, deliveryErrCode)
	if updateErr == nil {
		summary.LatestInvitation = updated
	}
	return summary, nil
}

// BusinessInvitationRevoker explicitly revokes an open invitation for a pending business account.
type BusinessInvitationRevoker struct {
	store BusinessInvitationStore
	now   func() time.Time
}

// NewBusinessInvitationRevoker constructs a BusinessInvitationRevoker.
func NewBusinessInvitationRevoker(store BusinessInvitationStore, now func() time.Time) *BusinessInvitationRevoker {
	if now == nil {
		now = time.Now
	}
	return &BusinessInvitationRevoker{
		store: store,
		now:   now,
	}
}

// Revoke marks the target pending business account's open invitation as revoked
// without altering account status.
func (r *BusinessInvitationRevoker) Revoke(ctx context.Context, accountID uuid.UUID) (BusinessInvitationSummary, error) {
	return r.store.RevokeBusinessInvitation(ctx, accountID, r.now().UTC())
}

// BusinessInvitationLister lists provisioned business accounts with keyset pagination.
type BusinessInvitationLister struct {
	store BusinessInvitationStore
	now   func() time.Time
}

// NewBusinessInvitationLister constructs a BusinessInvitationLister.
func NewBusinessInvitationLister(store BusinessInvitationStore, now func() time.Time) *BusinessInvitationLister {
	if now == nil {
		now = time.Now
	}
	return &BusinessInvitationLister{
		store: store,
		now:   now,
	}
}

// ListInput holds raw query parameters for listing business invitations.
type ListBusinessInvitationsInput struct {
	AccountStatus    *string
	InvitationStatus *string
	DeliveryState    *string
	Limit            *int32
	Cursor           *string
}

type businessInvitationCursor struct {
	CreatedAt string `json:"c"`
	AccountID string `json:"id"`
}

// List returns a filtered, keyset-paginated page of provisioned business accounts.
func (l *BusinessInvitationLister) List(ctx context.Context, input ListBusinessInvitationsInput) (ListBusinessInvitationsResult, error) {
	if input.AccountStatus != nil {
		switch *input.AccountStatus {
		case StatusPendingActivation, StatusActive, StatusSuspended:
		default:
			return ListBusinessInvitationsResult{}, ErrInvalidBusinessInvitationQuery
		}
	}
	if input.InvitationStatus != nil {
		switch *input.InvitationStatus {
		case InvitationStatusOpen, InvitationStatusExpired, InvitationStatusRevoked, InvitationStatusConsumed:
		default:
			return ListBusinessInvitationsResult{}, ErrInvalidBusinessInvitationQuery
		}
	}
	if input.DeliveryState != nil {
		switch *input.DeliveryState {
		case DeliveryStatePending, DeliveryStateSent, DeliveryStateFailed:
		default:
			return ListBusinessInvitationsResult{}, ErrInvalidBusinessInvitationQuery
		}
	}

	limit := int32(BusinessInvitationListDefaultLimit)
	if input.Limit != nil {
		if *input.Limit < 1 || *input.Limit > BusinessInvitationListMaxLimit {
			return ListBusinessInvitationsResult{}, ErrInvalidBusinessInvitationQuery
		}
		limit = *input.Limit
	}

	var cursorCreatedAt *time.Time
	var cursorAccountID *uuid.UUID
	if input.Cursor != nil {
		if *input.Cursor == "" || len(*input.Cursor) > 512 {
			return ListBusinessInvitationsResult{}, ErrInvalidBusinessInvitationQuery
		}
		cTime, cID, err := decodeBusinessInvitationCursor(*input.Cursor)
		if err != nil {
			return ListBusinessInvitationsResult{}, ErrInvalidBusinessInvitationQuery
		}
		cursorCreatedAt = &cTime
		cursorAccountID = &cID
	}

	now := l.now().UTC()
	rows, err := l.store.ListBusinessInvitations(ctx, ListBusinessInvitationsFilter{
		AccountStatus:    input.AccountStatus,
		InvitationStatus: input.InvitationStatus,
		DeliveryState:    input.DeliveryState,
		Limit:            limit + 1,
		CursorCreatedAt:  cursorCreatedAt,
		CursorAccountID:  cursorAccountID,
		Now:              now,
		WindowStart:      now.Add(-BusinessInvitationWindow),
	})
	if err != nil {
		return ListBusinessInvitationsResult{}, err
	}

	var nextCursor *string
	if len(rows) > int(limit) {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		encoded := encodeBusinessInvitationCursor(last.CreatedAt, last.AccountID)
		nextCursor = &encoded
	}

	items := make([]BusinessInvitationSummary, 0, len(rows))
	for _, row := range rows {
		items = append(items, BusinessInvitationSummary{
			AccountID:          row.AccountID,
			DisplayName:        row.DisplayName,
			Email:              row.Email,
			AccountStatus:      row.AccountStatus,
			CreatedAt:          row.CreatedAt,
			ActivatedAt:        row.ActivatedAt,
			ReissueAvailableAt: computeReissueAvailableAt(row.AccountStatus, row.LatestInvitation.IssuedAt, row.Trailing24hCount, row.Oldest24hIssuedAt),
			LatestInvitation:   row.LatestInvitation,
		})
	}

	return ListBusinessInvitationsResult{
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

func validateProvisionInput(rawDisplayName string, rawEmail string) (string, string, error) {
	var fields []BusinessInvitationFieldError

	displayName := strings.TrimSpace(rawDisplayName)
	if displayName == "" {
		fields = append(fields, BusinessInvitationFieldError{
			Pointer: "/displayName",
			Code:    "required",
			Message: "Display name is required.",
		})
	} else if utf8.RuneCountInString(displayName) > BusinessDisplayNameMaxLength {
		fields = append(fields, BusinessInvitationFieldError{
			Pointer: "/displayName",
			Code:    "tooLong",
			Message: "Display name must be at most 120 characters.",
		})
	}

	trimmedEmail := strings.TrimSpace(rawEmail)
	email := CanonicalEmail(rawEmail)
	if trimmedEmail == "" {
		fields = append(fields, BusinessInvitationFieldError{
			Pointer: "/email",
			Code:    "required",
			Message: "Email is required.",
		})
	} else if utf8.RuneCountInString(trimmedEmail) > EmailMaxLength {
		fields = append(fields, BusinessInvitationFieldError{
			Pointer: "/email",
			Code:    "tooLong",
			Message: "Email must be at most 254 characters.",
		})
	} else if email == "" {
		fields = append(fields, BusinessInvitationFieldError{
			Pointer: "/email",
			Code:    "invalid",
			Message: "Enter a valid email address.",
		})
	}

	if len(fields) > 0 {
		return "", "", &BusinessInvitationValidationError{Fields: fields}
	}
	return displayName, email, nil
}

func generateInvitationToken() (string, []byte, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256([]byte(token))
	return token, digest[:], nil
}

func computeReissueAvailableAt(accountStatus string, latestIssuedAt time.Time, trailing24hCount int32, oldest24hIssuedAt *time.Time) *time.Time {
	if accountStatus != StatusPendingActivation {
		return nil
	}
	available := latestIssuedAt.UTC().Add(BusinessInvitationCooldown)
	if trailing24hCount >= BusinessInvitationWindowMax && oldest24hIssuedAt != nil {
		windowUnlock := oldest24hIssuedAt.UTC().Add(BusinessInvitationWindow)
		if windowUnlock.After(available) {
			available = windowUnlock
		}
	}
	return &available
}

func encodeBusinessInvitationCursor(createdAt time.Time, accountID uuid.UUID) string {
	payload, _ := json.Marshal(businessInvitationCursor{
		CreatedAt: createdAt.UTC().Format(time.RFC3339Nano),
		AccountID: accountID.String(),
	})
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeBusinessInvitationCursor(raw string) (time.Time, uuid.UUID, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	var cursor businessInvitationCursor
	if err := json.Unmarshal(decoded, &cursor); err != nil {
		return time.Time{}, uuid.Nil, err
	}
	createdAt, err := time.Parse(time.RFC3339Nano, cursor.CreatedAt)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	accountID, err := uuid.Parse(cursor.AccountID)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	return createdAt.UTC(), accountID, nil
}
