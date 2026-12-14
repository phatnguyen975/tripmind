package planningapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	adminAgentUsageLimitsPath       = "/admin/agent-usage-limits"
	adminAgentUsageLimitChangesPath = "/admin/agent-usage-limit-changes"
	maxUsageLimitCursorLength       = 512
)

// AgentUsageLimitsManager reads, updates, and lists administrator daily Agent Mode limits.
type AgentUsageLimitsManager interface {
	Get(ctx context.Context) (planning.AgentUsageLimits, error)
	Change(ctx context.Context, adminID string, scope planning.AgentUsageScope, dailyLimit int, revision int64) (planning.AgentUsageLimit, error)
	ListChanges(ctx context.Context, filter planning.AgentUsageLimitChangeFilter) (planning.AgentUsageLimitChangePage, error)
}

type agentUsageLimitBody struct {
	Scope         string  `json:"scope"`
	DailyLimit    int     `json:"dailyLimit"`
	DefaultLimit  int     `json:"defaultLimit"`
	IsDefault     bool    `json:"isDefault"`
	Revision      int64   `json:"revision"`
	LastChangedAt *string `json:"lastChangedAt"`
}

type agentUsageLimitsBody struct {
	Individual agentUsageLimitBody `json:"individual"`
	Group      agentUsageLimitBody `json:"group"`
}

type agentUsageLimitChangeActorBody struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
}

type agentUsageLimitChangeBody struct {
	ChangeID      string                         `json:"changeId"`
	Scope         string                         `json:"scope"`
	PreviousLimit int                            `json:"previousLimit"`
	NewLimit      int                            `json:"newLimit"`
	Revision      int64                          `json:"revision"`
	ChangedAt     string                         `json:"changedAt"`
	ChangedBy     agentUsageLimitChangeActorBody `json:"changedBy"`
}

type agentUsageLimitChangesPageBody struct {
	Items      []agentUsageLimitChangeBody `json:"items"`
	NextCursor *string                     `json:"nextCursor"`
}

func registerAdminAgentUsageLimits(router *gin.Engine, auth accounts.Authorization, manager AgentUsageLimitsManager) {
	adminOnly := requireActiveAdmin(auth)

	router.GET(adminAgentUsageLimitsPath, adminOnly, func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		limits, err := manager.Get(c.Request.Context())
		if err != nil {
			httpapi.WriteInternalError(c)
			return
		}
		c.JSON(http.StatusOK, agentUsageLimitsBody{
			Individual: toAgentUsageLimitBody(limits.Individual),
			Group:      toAgentUsageLimitBody(limits.Group),
		})
	})

	router.PUT(adminAgentUsageLimitsPath+"/:scope", adminOnly, func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		scope := planning.AgentUsageScope(c.Param("scope"))
		if !planning.ValidAgentUsageScope(scope) {
			httpapi.WriteProblemKind(c, http.StatusNotFound, "agent-usage-limit-not-found", "Limit not found", "Choose the individual or group limit.")
			return
		}
		if !strings.HasPrefix(strings.ToLower(c.ContentType()), "application/json") {
			httpapi.WriteProblemKind(c, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Send application/json.")
			return
		}
		dailyLimit, revision, fieldErrors, ok := decodeChangeAgentUsageLimitBody(c)
		if !ok {
			return
		}
		if len(fieldErrors) > 0 {
			httpapi.WriteInvalidInput(c, fieldErrors)
			return
		}

		updated, err := manager.Change(c.Request.Context(), actor.AccountID, scope, dailyLimit, revision)
		if err != nil {
			var stale *planning.AgentUsageLimitRevisionStaleError
			if errors.As(err, &stale) {
				c.Header("Content-Type", "application/problem+json")
				c.JSON(http.StatusConflict, gin.H{
					"type":         "urn:tripmind:problem:agent-usage-limit-revision-stale",
					"title":        "This limit changed elsewhere",
					"status":       http.StatusConflict,
					"detail":       "Review the current limit before changing it again.",
					"currentLimit": toAgentUsageLimitBody(stale.CurrentLimit),
				})
				return
			}
			if errors.Is(err, planning.ErrAgentUsageLimitNotFound) {
				httpapi.WriteProblemKind(c, http.StatusNotFound, "agent-usage-limit-not-found", "Limit not found", "Choose the individual or group limit.")
				return
			}
			httpapi.WriteInternalError(c)
			return
		}
		c.JSON(http.StatusOK, toAgentUsageLimitBody(updated))
	})

	router.GET(adminAgentUsageLimitChangesPath, adminOnly, func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		filter, queryErrors := parseAgentUsageLimitChangesQuery(c.Request.URL.Query())
		if len(queryErrors) > 0 {
			httpapi.WriteProblem(c, http.StatusBadRequest, gin.H{
				"type":              "urn:tripmind:problem:invalid-planning-query",
				"title":             "Invalid query parameters",
				"status":            http.StatusBadRequest,
				"detail":            "Check the scope, limit, and cursor parameters.",
				"invalidParameters": queryErrors,
			})
			return
		}

		page, err := manager.ListChanges(c.Request.Context(), filter)
		if err != nil {
			httpapi.WriteInternalError(c)
			return
		}
		items := make([]agentUsageLimitChangeBody, 0, len(page.Items))
		for _, item := range page.Items {
			items = append(items, agentUsageLimitChangeBody{
				ChangeID:      item.ChangeID,
				Scope:         string(item.Scope),
				PreviousLimit: item.PreviousLimit,
				NewLimit:      item.NewLimit,
				Revision:      item.Revision,
				ChangedAt:     item.ChangedAt.UTC().Format(time.RFC3339),
				ChangedBy: agentUsageLimitChangeActorBody{
					AccountID:   item.ChangedBy.AccountID,
					DisplayName: item.ChangedBy.DisplayName,
				},
			})
		}
		c.JSON(http.StatusOK, agentUsageLimitChangesPageBody{
			Items:      items,
			NextCursor: page.NextCursor,
		})
	})
}

func requireActiveAdmin(auth accounts.Authorization) gin.HandlerFunc {
	return httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		c.Header("Cache-Control", "no-store")
		if authority.Role != "admin" || authority.Status != "active" {
			return false
		}
		c.Set(planningActorKey, planning.Actor{
			AccountID: authority.AccountID,
			Role:      authority.Role,
			Status:    authority.Status,
		})
		return true
	})
}

func decodeChangeAgentUsageLimitBody(c *gin.Context) (int, int64, []httpapi.RequestFieldIssue, bool) {
	var raw struct {
		DailyLimit *float64 `json:"dailyLimit"`
		Revision   *int64   `json:"revision"`
	}
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-json", "Invalid JSON", "Send a valid JSON object.")
		return 0, 0, nil, false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-json", "Invalid JSON", "Send a valid JSON object.")
		return 0, 0, nil, false
	}

	var errs []httpapi.RequestFieldIssue
	var dailyLimit int
	if raw.DailyLimit == nil {
		errs = append(errs, httpapi.RequestFieldIssue{
			Pointer: "/dailyLimit",
			Code:    "required",
			Message: "Enter a whole number from 0 to 100.",
		})
	} else {
		v := *raw.DailyLimit
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v || v < 0 || v > planning.MaxAgentDailyLimit {
			errs = append(errs, httpapi.RequestFieldIssue{
				Pointer: "/dailyLimit",
				Code:    "invalid",
				Message: "Enter a whole number from 0 to 100.",
			})
		} else {
			dailyLimit = int(v)
		}
	}

	var revision int64
	if raw.Revision == nil {
		errs = append(errs, httpapi.RequestFieldIssue{
			Pointer: "/revision",
			Code:    "required",
			Message: "Provide the current revision.",
		})
	} else if *raw.Revision <= 0 {
		errs = append(errs, httpapi.RequestFieldIssue{
			Pointer: "/revision",
			Code:    "invalid",
			Message: "Revision must be a positive integer.",
		})
	} else {
		revision = *raw.Revision
	}

	return dailyLimit, revision, errs, true
}

func parseAgentUsageLimitChangesQuery(values map[string][]string) (planning.AgentUsageLimitChangeFilter, []gin.H) {
	var filter planning.AgentUsageLimitChangeFilter
	var errs []gin.H

	for name, vals := range values {
		if name != "scope" && name != "limit" && name != "cursor" {
			errs = append(errs, gin.H{
				"name":    name,
				"code":    "unknownParameter",
				"message": "This query parameter is not supported.",
			})
			continue
		}
		if len(vals) > 1 {
			errs = append(errs, gin.H{
				"name":    name,
				"code":    "repeated",
				"message": "Provide this parameter at most once.",
			})
		}
	}

	if vals, ok := values["scope"]; ok && len(vals) == 1 {
		scope := planning.AgentUsageScope(strings.TrimSpace(vals[0]))
		if !planning.ValidAgentUsageScope(scope) {
			errs = append(errs, gin.H{
				"name":    "scope",
				"code":    "invalidFormat",
				"message": "Scope must be individual or group.",
			})
		} else {
			filter.Scope = &scope
		}
	}

	if vals, ok := values["limit"]; ok && len(vals) == 1 {
		n, err := strconv.Atoi(vals[0])
		if err != nil {
			errs = append(errs, gin.H{
				"name":    "limit",
				"code":    "invalidFormat",
				"message": "Limit must be a whole number from 1 to 50.",
			})
		} else if n < 1 || n > planning.MaxAgentUsageLimitChangesLimit {
			errs = append(errs, gin.H{
				"name":    "limit",
				"code":    "outOfRange",
				"message": "Limit must be between 1 and 50.",
			})
		} else {
			filter.Limit = n
		}
	}

	if vals, ok := values["cursor"]; ok && len(vals) == 1 {
		cur := vals[0]
		if cur == "" {
			errs = append(errs, gin.H{
				"name":    "cursor",
				"code":    "invalidFormat",
				"message": "Send the nextCursor from the previous page unchanged.",
			})
		} else if len(cur) > maxUsageLimitCursorLength {
			errs = append(errs, gin.H{
				"name":    "cursor",
				"code":    "outOfRange",
				"message": "Cursor exceeds maximum length.",
			})
		} else {
			at, id, err := planning.DecodeAgentUsageLimitChangeCursor(cur)
			if err != nil {
				errs = append(errs, gin.H{
					"name":    "cursor",
					"code":    "invalidFormat",
					"message": "Send the nextCursor from the previous page unchanged.",
				})
			} else {
				filter.CursorAt = &at
				filter.CursorID = id
			}
		}
	}

	return filter, errs
}

func toAgentUsageLimitBody(l planning.AgentUsageLimit) agentUsageLimitBody {
	var lastChanged *string
	if l.LastChangedAt != nil {
		formatted := l.LastChangedAt.UTC().Format(time.RFC3339)
		lastChanged = &formatted
	}
	return agentUsageLimitBody{
		Scope:         string(l.Scope),
		DailyLimit:    l.DailyLimit,
		DefaultLimit:  l.DefaultLimit,
		IsDefault:     l.IsDefault,
		Revision:      l.Revision,
		LastChangedAt: lastChanged,
	}
}
