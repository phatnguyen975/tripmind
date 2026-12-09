package accountsapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// ManagedAccountListerService defines the list operation consumed by the HTTP layer.
type ManagedAccountListerService interface {
	List(ctx context.Context, input accounts.ListManagedAccountsInput) (accounts.ManagedAccountPage, error)
}

// ManagedAccountInspectorService defines the inspect operation consumed by the HTTP layer.
type ManagedAccountInspectorService interface {
	Get(ctx context.Context, accountID uuid.UUID) (accounts.ManagedAccountDetail, error)
}

// ManagedAccountSuspenderService defines the suspend operation consumed by the HTTP layer.
type ManagedAccountSuspenderService interface {
	Suspend(ctx context.Context, input accounts.SuspendManagedAccountInput) (accounts.ManagedAccountDetail, error)
}

// ManagedAccountReactivatorService defines the reactivate operation consumed by the HTTP layer.
type ManagedAccountReactivatorService interface {
	Reactivate(ctx context.Context, input accounts.ReactivateManagedAccountInput) (accounts.ManagedAccountDetail, error)
}

type managedAccountSummaryWire struct {
	AccountID   string  `json:"accountId"`
	DisplayName string  `json:"displayName"`
	Email       string  `json:"email"`
	AvatarURL   *string `json:"avatarUrl"`
	Role        string  `json:"role"`
	Status      string  `json:"status"`
	CreatedAt   string  `json:"createdAt"`
	ActivatedAt *string `json:"activatedAt"`
}

type managedAccountListWire struct {
	Items      []managedAccountSummaryWire `json:"items"`
	NextCursor *string                     `json:"nextCursor"`
}

type signInMethodsWire struct {
	HasLocalPassword bool     `json:"hasLocalPassword"`
	LinkedProviders  []string `json:"linkedProviders"`
}

type statusActionActorWire struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
}

type statusActionEntryWire struct {
	ActionID          string                `json:"actionId"`
	Action            string                `json:"action"`
	Reason            *string               `json:"reason"`
	ActedAt           string                `json:"actedAt"`
	Actor             statusActionActorWire `json:"actor"`
	DeliveryState     string                `json:"deliveryState"`
	DeliveryErrorCode *string               `json:"deliveryErrorCode"`
}

type managedAccountDetailWire struct {
	AccountID          string                  `json:"accountId"`
	DisplayName        string                  `json:"displayName"`
	Email              string                  `json:"email"`
	AvatarURL          *string                 `json:"avatarUrl"`
	Role               string                  `json:"role"`
	Status             string                  `json:"status"`
	CreatedAt          string                  `json:"createdAt"`
	ActivatedAt        *string                 `json:"activatedAt"`
	SignInMethods      signInMethodsWire       `json:"signInMethods"`
	ActiveSessionCount int64                   `json:"activeSessionCount"`
	StatusHistory      []statusActionEntryWire `json:"statusHistory"`
}

func registerManagedAccounts(
	router *gin.Engine,
	auth accounts.Authorization,
	lister ManagedAccountListerService,
	inspector ManagedAccountInspectorService,
	suspender ManagedAccountSuspenderService,
	reactivator ManagedAccountReactivatorService,
) {
	adminOnly := requireAdmin(auth, "managedAccountsAdmin")
	router.GET("/admin/accounts", adminOnly, listManagedAccountsHandler(lister))
	router.GET("/admin/accounts/:accountId", adminOnly, getManagedAccountHandler(inspector))
	router.POST("/admin/accounts/:accountId/suspension", adminOnly, suspendManagedAccountHandler(suspender))
	router.POST("/admin/accounts/:accountId/reactivation", adminOnly, reactivateManagedAccountHandler(reactivator))
}

func listManagedAccountsHandler(lister ManagedAccountListerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if lister == nil {
			httpapi.WriteInternalError(c)
			return
		}

		query := c.Request.URL.Query()
		var invalid []accounts.InvalidQueryParameter
		allowed := map[string]bool{"q": true, "role": true, "status": true, "limit": true, "cursor": true}
		for key, vals := range query {
			if !allowed[key] {
				invalid = append(invalid, accounts.InvalidQueryParameter{
					Name:    key,
					Code:    "unknownParameter",
					Message: "Unknown query parameter.",
				})
				continue
			}
			if len(vals) > 1 {
				invalid = append(invalid, accounts.InvalidQueryParameter{
					Name:    key,
					Code:    "repeatedParameter",
					Message: "Parameter must not be repeated.",
				})
			}
		}

		limit := accounts.DefaultManagedAccountsLimit
		if rawLimit, ok := query["limit"]; ok && len(rawLimit) == 1 {
			parsed, err := strconv.Atoi(rawLimit[0])
			if err != nil {
				invalid = append(invalid, accounts.InvalidQueryParameter{
					Name:    "limit",
					Code:    "invalidValue",
					Message: "Limit must be an integer.",
				})
			} else {
				limit = parsed
			}
		}

		if len(invalid) > 0 {
			writeInvalidManagedAccountQuery(c, invalid)
			return
		}

		page, err := lister.List(c.Request.Context(), accounts.ListManagedAccountsInput{
			Q:      c.Query("q"),
			Role:   c.Query("role"),
			Status: c.Query("status"),
			Limit:  limit,
			Cursor: c.Query("cursor"),
		})
		if err != nil {
			var qErr *accounts.InvalidManagedAccountQueryError
			if errors.As(err, &qErr) {
				writeInvalidManagedAccountQuery(c, qErr.InvalidParameters)
				return
			}
			httpapi.WriteInternalError(c)
			return
		}

		items := make([]managedAccountSummaryWire, len(page.Items))
		for i, item := range page.Items {
			items[i] = managedAccountSummaryWire{
				AccountID:   item.AccountID.String(),
				DisplayName: item.DisplayName,
				Email:       item.Email,
				AvatarURL:   item.AvatarURL,
				Role:        item.Role,
				Status:      item.Status,
				CreatedAt:   item.CreatedAt.UTC().Format(time.RFC3339),
				ActivatedAt: formatOptionalRFC3339(item.ActivatedAt),
			}
		}

		c.JSON(http.StatusOK, managedAccountListWire{
			Items:      items,
			NextCursor: page.NextCursor,
		})
	}
}

func getManagedAccountHandler(inspector ManagedAccountInspectorService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if inspector == nil {
			httpapi.WriteInternalError(c)
			return
		}

		accountID, err := uuid.Parse(c.Param("accountId"))
		if err != nil {
			writeManagedAccountNotFound(c)
			return
		}

		detail, err := inspector.Get(c.Request.Context(), accountID)
		if err != nil {
			if errors.Is(err, accounts.ErrManagedAccountNotFound) {
				writeManagedAccountNotFound(c)
				return
			}
			httpapi.WriteInternalError(c)
			return
		}

		history := make([]statusActionEntryWire, len(detail.StatusHistory))
		for i, h := range detail.StatusHistory {
			history[i] = statusActionEntryWire{
				ActionID: h.ActionID.String(),
				Action:   h.Action,
				Reason:   h.Reason,
				ActedAt:  h.ActedAt.UTC().Format(time.RFC3339),
				Actor: statusActionActorWire{
					AccountID:   h.Actor.AccountID.String(),
					DisplayName: h.Actor.DisplayName,
					Email:       h.Actor.Email,
				},
				DeliveryState:     h.DeliveryState,
				DeliveryErrorCode: h.DeliveryErrorCode,
			}
		}

		providers := detail.SignInMethods.LinkedProviders
		if providers == nil {
			providers = []string{}
		}

		c.JSON(http.StatusOK, managedAccountDetailWire{
			AccountID:   detail.AccountID.String(),
			DisplayName: detail.DisplayName,
			Email:       detail.Email,
			AvatarURL:   detail.AvatarURL,
			Role:        detail.Role,
			Status:      detail.Status,
			CreatedAt:   detail.CreatedAt.UTC().Format(time.RFC3339),
			ActivatedAt: formatOptionalRFC3339(detail.ActivatedAt),
			SignInMethods: signInMethodsWire{
				HasLocalPassword: detail.SignInMethods.HasLocalPassword,
				LinkedProviders:  providers,
			},
			ActiveSessionCount: detail.ActiveSessionCount,
			StatusHistory:      history,
		})
	}
}

func writeInvalidManagedAccountQuery(c *gin.Context, invalid []accounts.InvalidQueryParameter) {
	wireParams := make([]map[string]string, len(invalid))
	for i, p := range invalid {
		wireParams[i] = map[string]string{
			"name":    p.Name,
			"code":    p.Code,
			"message": p.Message,
		}
	}
	httpapi.WriteProblem(c, http.StatusBadRequest, gin.H{
		"type":              "urn:tripmind:problem:invalid-managed-account-query",
		"title":             "Managed account list parameters could not be accepted",
		"status":            http.StatusBadRequest,
		"detail":            "Correct the listed parameters and try again.",
		"invalidParameters": wireParams,
	})
}

func writeManagedAccountNotFound(c *gin.Context) {
	httpapi.WriteProblem(c, http.StatusNotFound, gin.H{
		"type":   "urn:tripmind:problem:managed-account-not-found",
		"title":  "Managed account not found",
		"status": http.StatusNotFound,
		"detail": "The requested managed account could not be found.",
	})
}

func suspendManagedAccountHandler(suspender ManagedAccountSuspenderService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		accountID, err := uuid.Parse(c.Param("accountId"))
		if err != nil {
			writeManagedAccountNotFound(c)
			return
		}
		admin, ok := memberActorFromContext(c, "managedAccountsAdmin")
		if !ok {
			httpapi.WriteProblem(c, http.StatusForbidden, gin.H{
				"type":   "urn:tripmind:problem:access-denied",
				"title":  "Access denied",
				"status": http.StatusForbidden,
				"detail": "An active administrator account is required.",
			})
			return
		}
		req, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		req.RejectUnknown("reason")
		reason, ok := req.String("reason", 500, "Enter a suspension reason between 1 and 500 characters.")
		trimmed := strings.TrimSpace(reason)
		if ok && trimmed == "" {
			req.AddIssue("/reason", httpapi.FieldRequired, "Enter a suspension reason between 1 and 500 characters.")
		}
		if req.WriteInvalidIfAny(c) {
			return
		}

		adminID, err := uuid.Parse(admin.AccountID)
		if err != nil {
			httpapi.WriteInternalError(c)
			return
		}
		detail, err := suspender.Suspend(c.Request.Context(), accounts.SuspendManagedAccountInput{
			AccountID: accountID,
			AdminID:   adminID,
			Reason:    trimmed,
		})
		if err != nil {
			switch {
			case errors.Is(err, accounts.ErrManagedAccountNotFound):
				writeManagedAccountNotFound(c)
			case errors.Is(err, accounts.ErrAccountAlreadySuspended):
				httpapi.WriteProblem(c, http.StatusConflict, gin.H{
					"type":   "urn:tripmind:problem:account-already-suspended",
					"title":  "Account is already suspended",
					"status": http.StatusConflict,
					"detail": "This account is already suspended.",
				})
			case errors.Is(err, accounts.ErrInvalidSuspensionReason):
				httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{Pointer: "/reason", Code: httpapi.FieldInvalid, Message: "Enter a suspension reason between 1 and 500 characters."}})
			default:
				httpapi.WriteInternalError(c)
			}
			return
		}
		c.JSON(http.StatusOK, toManagedAccountDetailWire(detail))
	}
}

func reactivateManagedAccountHandler(reactivator ManagedAccountReactivatorService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		accountID, err := uuid.Parse(c.Param("accountId"))
		if err != nil {
			writeManagedAccountNotFound(c)
			return
		}
		admin, ok := memberActorFromContext(c, "managedAccountsAdmin")
		if !ok {
			httpapi.WriteProblem(c, http.StatusForbidden, gin.H{
				"type":   "urn:tripmind:problem:access-denied",
				"title":  "Access denied",
				"status": http.StatusForbidden,
				"detail": "An active administrator account is required.",
			})
			return
		}
		req, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		req.RejectUnknown("reason")
		var reasonPtr *string
		if raw, ok := req.Raw("reason"); ok && string(bytes.TrimSpace(raw)) != "null" {
			reasonStr, ok := req.String("reason", 500, "Keep the reactivation reason within 500 characters.")
			if ok {
				trimmed := strings.TrimSpace(reasonStr)
				if utf8.RuneCountInString(trimmed) > 500 {
					req.AddIssue("/reason", httpapi.FieldTooLong, "Keep the reactivation reason within 500 characters.")
				} else if trimmed != "" {
					reasonPtr = &trimmed
				}
			}
		}
		if req.WriteInvalidIfAny(c) {
			return
		}

		adminID, err := uuid.Parse(admin.AccountID)
		if err != nil {
			httpapi.WriteInternalError(c)
			return
		}
		detail, err := reactivator.Reactivate(c.Request.Context(), accounts.ReactivateManagedAccountInput{
			AccountID: accountID,
			AdminID:   adminID,
			Reason:    reasonPtr,
		})
		if err != nil {
			switch {
			case errors.Is(err, accounts.ErrManagedAccountNotFound):
				writeManagedAccountNotFound(c)
			case errors.Is(err, accounts.ErrAccountNotSuspended):
				httpapi.WriteProblem(c, http.StatusConflict, gin.H{
					"type":   "urn:tripmind:problem:account-not-suspended",
					"title":  "Account is not suspended",
					"status": http.StatusConflict,
					"detail": "Only suspended accounts can be reactivated.",
				})
			case errors.Is(err, accounts.ErrInvalidReactivationReason):
				httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{Pointer: "/reason", Code: httpapi.FieldTooLong, Message: "Keep the reactivation reason within 500 characters."}})
			default:
				httpapi.WriteInternalError(c)
			}
			return
		}
		c.JSON(http.StatusOK, toManagedAccountDetailWire(detail))
	}
}

func toManagedAccountDetailWire(detail accounts.ManagedAccountDetail) managedAccountDetailWire {
	providers := detail.SignInMethods.LinkedProviders
	if providers == nil {
		providers = []string{}
	}
	history := make([]statusActionEntryWire, len(detail.StatusHistory))
	for i, h := range detail.StatusHistory {
		history[i] = statusActionEntryWire{
			ActionID: h.ActionID.String(),
			Action:   h.Action,
			Reason:   h.Reason,
			ActedAt:  h.ActedAt.UTC().Format(time.RFC3339),
			Actor: statusActionActorWire{
				AccountID:   h.Actor.AccountID.String(),
				DisplayName: h.Actor.DisplayName,
				Email:       h.Actor.Email,
			},
			DeliveryState:     h.DeliveryState,
			DeliveryErrorCode: h.DeliveryErrorCode,
		}
	}
	return managedAccountDetailWire{
		AccountID:   detail.AccountID.String(),
		DisplayName: detail.DisplayName,
		Email:       detail.Email,
		AvatarURL:   detail.AvatarURL,
		Role:        detail.Role,
		Status:      detail.Status,
		CreatedAt:   detail.CreatedAt.UTC().Format(time.RFC3339),
		ActivatedAt: formatOptionalRFC3339(detail.ActivatedAt),
		SignInMethods: signInMethodsWire{
			HasLocalPassword: detail.SignInMethods.HasLocalPassword,
			LinkedProviders:  providers,
		},
		ActiveSessionCount: detail.ActiveSessionCount,
		StatusHistory:      history,
	}
}
