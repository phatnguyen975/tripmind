package accountsapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const memberInterestsPath = "/accounts/me/interests"

type MemberInterestService interface {
	Get(context.Context, accounts.Authority) ([]string, error)
	Replace(context.Context, accounts.Authority, []string) ([]string, error)
}

type memberInterestsResponse struct {
	InterestTags []string `json:"interestTags"`
}

func registerMemberInterests(router *gin.Engine, auth accounts.Authorization, service MemberInterestService) {
	member := httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		if authority.Role != accounts.RoleMember {
			return false
		}
		c.Set("memberInterestActor", authority)
		return true
	})

	router.GET(memberInterestsPath, member, func(c *gin.Context) {
		actor, ok := memberInterestActor(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		tags, err := service.Get(c.Request.Context(), actor)
		if writeMemberInterestError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, memberInterestsResponse{InterestTags: nonNilInterestTags(tags)})
	})

	router.PUT(memberInterestsPath, member, func(c *gin.Context) {
		actor, ok := memberInterestActor(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		tags, valid := readInterestTags(c)
		if !valid {
			return
		}
		saved, err := service.Replace(c.Request.Context(), actor, tags)
		if writeMemberInterestError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, memberInterestsResponse{InterestTags: nonNilInterestTags(saved)})
	})
}

func nonNilInterestTags(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

func memberInterestActor(c *gin.Context) (accounts.Authority, bool) {
	value, ok := c.Get("memberInterestActor")
	if !ok {
		return accounts.Authority{}, false
	}
	actor, ok := value.(accounts.Authority)
	return actor, ok
}

func readInterestTags(c *gin.Context) ([]string, bool) {
	request, ok := httpapi.ReadRequestObject(c)
	if !ok {
		return nil, false
	}
	request.RejectUnknown("interestTags")
	raw, exists := request.Raw("interestTags")
	if !exists {
		request.AddIssue("/interestTags", httpapi.FieldRequired, "Send a list of up to 20 unique interest tags.")
		request.WriteInvalidIfAny(c)
		return nil, false
	}
	var values []json.RawMessage
	if string(raw) == "null" || json.Unmarshal(raw, &values) != nil || values == nil {
		request.AddIssue("/interestTags", httpapi.FieldInvalid, "Send a list of up to 20 unique interest tags.")
		request.WriteInvalidIfAny(c)
		return nil, false
	}
	if len(values) > accounts.MaxInterestTags {
		request.AddIssue("/interestTags", httpapi.FieldInvalid, "Send a list of up to 20 unique interest tags.")
	}

	tags := make([]string, len(values))
	seen := make(map[string]struct{}, len(values))
	for i, rawTag := range values {
		pointer := fmt.Sprintf("/interestTags/%d", i)
		var tag string
		if string(rawTag) == "null" || json.Unmarshal(rawTag, &tag) != nil {
			request.AddIssue(pointer, httpapi.FieldInvalid, "Enter a nonblank tag of at most 64 characters.")
			continue
		}
		tags[i] = tag
		if strings.TrimSpace(tag) == "" || utf8.RuneCountInString(tag) > accounts.MaxInterestTagLength {
			request.AddIssue(pointer, httpapi.FieldInvalid, "Enter a nonblank tag of at most 64 characters.")
		}
		if _, duplicate := seen[tag]; duplicate {
			request.AddIssue("/interestTags", httpapi.FieldInvalid, "Send a list of up to 20 unique interest tags.")
		}
		seen[tag] = struct{}{}
	}
	if request.WriteInvalidIfAny(c) {
		return nil, false
	}
	return tags, true
}

func writeMemberInterestError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, accounts.ErrAccessDenied):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "Your account cannot perform this action.")
	case errors.Is(err, accounts.ErrInvalidInterests):
		httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{
			Pointer: "/interestTags", Code: httpapi.FieldInvalid,
			Message: "Send a list of up to 20 unique interest tags.",
		}})
	default:
		httpapi.WriteInternalError(c)
	}
	return true
}
