package accountsapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const adminActorContextKey = "accountsapi.adminActor"

// BusinessInvitationProvisionerService provisions pending business accounts.
type BusinessInvitationProvisionerService interface {
	Provision(ctx context.Context, adminID uuid.UUID, rawDisplayName string, rawEmail string) (accounts.BusinessInvitationSummary, error)
}

// BusinessInvitationListerService lists provisioned business accounts and their latest invitations.
type BusinessInvitationListerService interface {
	List(ctx context.Context, input accounts.ListBusinessInvitationsInput) (accounts.ListBusinessInvitationsResult, error)
}

// BusinessInvitationReissuerService reissues invitations for pending business accounts.
type BusinessInvitationReissuerService interface {
	Reissue(ctx context.Context, adminID uuid.UUID, accountID uuid.UUID) (accounts.BusinessInvitationSummary, error)
}

// BusinessInvitationRevokerService explicitly revokes open invitations for pending business accounts.
type BusinessInvitationRevokerService interface {
	Revoke(ctx context.Context, accountID uuid.UUID) (accounts.BusinessInvitationSummary, error)
}

type businessInvitationDetailResponse struct {
	ID                string  `json:"id"`
	Status            string  `json:"status"`
	IssuedAt          string  `json:"issuedAt"`
	ExpiresAt         string  `json:"expiresAt"`
	ConsumedAt        *string `json:"consumedAt"`
	RevokedAt         *string `json:"revokedAt"`
	DeliveryState     string  `json:"deliveryState"`
	DeliveryErrorCode *string `json:"deliveryErrorCode"`
	IssuedByAdminID   string  `json:"issuedByAdminId"`
}

type businessInvitationSummaryResponse struct {
	AccountID          string                           `json:"accountId"`
	DisplayName        string                           `json:"displayName"`
	Email              string                           `json:"email"`
	AccountStatus      string                           `json:"accountStatus"`
	CreatedAt          string                           `json:"createdAt"`
	ActivatedAt        *string                          `json:"activatedAt"`
	ReissueAvailableAt *string                          `json:"reissueAvailableAt"`
	LatestInvitation   businessInvitationDetailResponse `json:"latestInvitation"`
}

type listBusinessInvitationsResponse struct {
	Items      []businessInvitationSummaryResponse `json:"items"`
	NextCursor *string                             `json:"nextCursor"`
}

func requireAdmin(auth accounts.Authorization, contextKey string) gin.HandlerFunc {
	return httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		if authority.Role != accounts.RoleAdmin {
			return false
		}
		c.Set(contextKey, authority)
		return true
	})
}

func registerBusinessInvitations(
	router *gin.Engine,
	auth accounts.Authorization,
	provisioner BusinessInvitationProvisionerService,
	lister BusinessInvitationListerService,
	reissuer BusinessInvitationReissuerService,
	revoker BusinessInvitationRevokerService,
) {
	if provisioner == nil || lister == nil || reissuer == nil || revoker == nil {
		return
	}
	adminOnly := requireAdmin(auth, adminActorContextKey)
	router.GET("/admin/business-invitations", adminOnly, handleListBusinessInvitations(lister))
	router.POST("/admin/business-invitations", adminOnly, handleCreateBusinessInvitation(provisioner))
	router.POST("/admin/business-invitations/:accountId/reissue", adminOnly, handleReissueBusinessInvitation(reissuer))
	router.POST("/admin/business-invitations/:accountId/revocation", adminOnly, handleRevokeBusinessInvitation(revoker))
}

func handleReissueBusinessInvitation(reissuer BusinessInvitationReissuerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := memberActorFromContext(c, adminActorContextKey)
		if !ok {
			httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "An active administrator account is required.")
			return
		}
		adminID, err := uuid.Parse(actor.AccountID)
		if err != nil {
			httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "An active administrator account is required.")
			return
		}
		accountID, err := uuid.Parse(c.Param("accountId"))
		if err != nil {
			httpapi.WriteProblemKind(c, http.StatusNotFound, "business-account-not-found", "Business account not found", "The requested business account does not exist.")
			return
		}

		summary, err := reissuer.Reissue(c.Request.Context(), adminID, accountID)
		if err != nil {
			var rateErr *accounts.BusinessInvitationRateLimitError
			switch {
			case errors.Is(err, accounts.ErrBusinessAccountNotFound):
				httpapi.WriteProblemKind(c, http.StatusNotFound, "business-account-not-found", "Business account not found", "The requested business account does not exist.")
			case errors.Is(err, accounts.ErrBusinessAccountNotPending):
				httpapi.WriteProblemKind(c, http.StatusConflict, "business-account-not-pending", "Business account is not pending activation", "Invitations can only be reissued for pending business accounts.")
			case errors.As(err, &rateErr):
				c.Header("Cache-Control", "no-store")
				c.Header("Retry-After", strconv.FormatInt(rateErr.RetryAfterSeconds, 10))
				payload, _ := json.Marshal(gin.H{
					"type":             "urn:tripmind:problem:reissue-rate-limited",
					"title":            "Wait before reissuing this invitation",
					"status":           http.StatusTooManyRequests,
					"detail":           "Another invitation cannot be issued for this account yet. Wait until the listed time and try again.",
					"retryAvailableAt": rateErr.RetryAvailableAt.UTC().Format(time.RFC3339),
				})
				c.Data(http.StatusTooManyRequests, "application/problem+json", payload)
			default:
				httpapi.WriteInternalError(c)
			}
			return
		}

		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, mapBusinessInvitationSummary(summary))
	}
}

func handleRevokeBusinessInvitation(revoker BusinessInvitationRevokerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		accountID, err := uuid.Parse(c.Param("accountId"))
		if err != nil {
			httpapi.WriteProblemKind(c, http.StatusNotFound, "business-account-not-found", "Business account not found", "The requested business account does not exist.")
			return
		}

		summary, err := revoker.Revoke(c.Request.Context(), accountID)
		if err != nil {
			switch {
			case errors.Is(err, accounts.ErrBusinessAccountNotFound):
				httpapi.WriteProblemKind(c, http.StatusNotFound, "business-account-not-found", "Business account not found", "The requested business account does not exist.")
			case errors.Is(err, accounts.ErrBusinessInvitationNotOpen):
				httpapi.WriteProblemKind(c, http.StatusConflict, "business-invitation-not-open", "Invitation is not open", "There is no open invitation to revoke for this business account.")
			default:
				httpapi.WriteInternalError(c)
			}
			return
		}

		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, mapBusinessInvitationSummary(summary))
	}
}

func handleCreateBusinessInvitation(provisioner BusinessInvitationProvisionerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := memberActorFromContext(c, adminActorContextKey)
		if !ok {
			httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "An active administrator account is required.")
			return
		}
		adminID, err := uuid.Parse(actor.AccountID)
		if err != nil {
			httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "An active administrator account is required.")
			return
		}

		obj, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		displayName, _ := obj.String("displayName", accounts.BusinessDisplayNameMaxLength, "Display name is required.")
		email, _ := obj.String("email", accounts.EmailMaxLength, "Enter a valid email address.")
		obj.RejectUnknown("displayName", "email")
		if obj.WriteInvalidIfAny(c) {
			return
		}

		summary, err := provisioner.Provision(c.Request.Context(), adminID, displayName, email)
		if err != nil {
			var valErr *accounts.BusinessInvitationValidationError
			if errors.As(err, &valErr) {
				for _, f := range valErr.Fields {
					obj.AddIssue(f.Pointer, f.Code, f.Message)
				}
				obj.WriteInvalidIfAny(c)
				return
			}
			if errors.Is(err, accounts.ErrBusinessEmailAlreadyInUse) {
				httpapi.WriteProblemKind(c, http.StatusConflict, "email-already-in-use", "Email address is already in use", "An account with this email address already exists. If it is a pending business account, reissue its invitation from the list.")
				return
			}
			httpapi.WriteInternalError(c)
			return
		}

		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, mapBusinessInvitationSummary(summary))
	}
}

func handleListBusinessInvitations(lister BusinessInvitationListerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		input, ok := parseListBusinessInvitationsQuery(c)
		if !ok {
			httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-business-invitation-query", "Business invitation list parameters could not be accepted", "Correct the listed parameters and try again.")
			return
		}

		res, err := lister.List(c.Request.Context(), input)
		if err != nil {
			if errors.Is(err, accounts.ErrInvalidBusinessInvitationQuery) {
				httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-business-invitation-query", "Business invitation list parameters could not be accepted", "Correct the listed parameters and try again.")
				return
			}
			httpapi.WriteInternalError(c)
			return
		}

		items := make([]businessInvitationSummaryResponse, 0, len(res.Items))
		for _, item := range res.Items {
			items = append(items, mapBusinessInvitationSummary(item))
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, listBusinessInvitationsResponse{
			Items:      items,
			NextCursor: res.NextCursor,
		})
	}
}

func parseListBusinessInvitationsQuery(c *gin.Context) (accounts.ListBusinessInvitationsInput, bool) {
	query := c.Request.URL.Query()
	var input accounts.ListBusinessInvitationsInput
	for key, values := range query {
		if len(values) != 1 {
			return input, false
		}
		val := values[0]
		switch key {
		case "accountStatus":
			input.AccountStatus = &val
		case "invitationStatus":
			input.InvitationStatus = &val
		case "deliveryState":
			input.DeliveryState = &val
		case "limit":
			parsed, err := strconv.ParseInt(val, 10, 32)
			if err != nil {
				return input, false
			}
			lim := int32(parsed)
			input.Limit = &lim
		case "cursor":
			input.Cursor = &val
		default:
			return input, false
		}
	}
	return input, true
}

func mapBusinessInvitationSummary(s accounts.BusinessInvitationSummary) businessInvitationSummaryResponse {
	return businessInvitationSummaryResponse{
		AccountID:          s.AccountID.String(),
		DisplayName:        s.DisplayName,
		Email:              s.Email,
		AccountStatus:      s.AccountStatus,
		CreatedAt:          s.CreatedAt.UTC().Format(time.RFC3339),
		ActivatedAt:        formatOptionalRFC3339(s.ActivatedAt),
		ReissueAvailableAt: formatOptionalRFC3339(s.ReissueAvailableAt),
		LatestInvitation: businessInvitationDetailResponse{
			ID:                s.LatestInvitation.ID.String(),
			Status:            s.LatestInvitation.Status,
			IssuedAt:          s.LatestInvitation.IssuedAt.UTC().Format(time.RFC3339),
			ExpiresAt:         s.LatestInvitation.ExpiresAt.UTC().Format(time.RFC3339),
			ConsumedAt:        formatOptionalRFC3339(s.LatestInvitation.ConsumedAt),
			RevokedAt:         formatOptionalRFC3339(s.LatestInvitation.RevokedAt),
			DeliveryState:     s.LatestInvitation.DeliveryState,
			DeliveryErrorCode: s.LatestInvitation.DeliveryErrorCode,
			IssuedByAdminID:   s.LatestInvitation.IssuedByAdminID.String(),
		},
	}
}

func formatOptionalRFC3339(t *time.Time) *string {
	if t == nil {
		return nil
	}
	formatted := t.UTC().Format(time.RFC3339)
	return &formatted
}
