package matchingapi

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

const (
	codeUnknownParameter = "unknownParameter"
	codeInvalidFormat    = "invalidFormat"
	codeOutOfRange       = "outOfRange"
	codeRepeated         = "repeated"
)

type invalidParameterBody struct {
	Name    string `json:"name"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type candidateResponse struct {
	MemberID     string   `json:"memberId"`
	DisplayName  string   `json:"displayName"`
	AvatarURL    *string  `json:"avatarUrl"`
	Email        string   `json:"email"`
	InterestTags []string `json:"interestTags"`
	MatchScore   int      `json:"matchScore"`
}

type candidatePageResponse struct {
	Items      []candidateResponse `json:"items"`
	NextCursor *string             `json:"nextCursor"`
}

func registerCandidateRoutes(router *gin.Engine, auth accounts.Authorization, svc CandidateLister) {
	router.GET(candidatesPath, requireActiveMember(auth), handleListCandidates(svc))
}

func handleListCandidates(svc CandidateLister) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		query, rejected := parseCandidatesQuery(c.Request.URL.RawQuery)
		if len(rejected) > 0 {
			writeInvalidCandidatesQuery(c, rejected)
			return
		}
		page, err := svc.List(c.Request.Context(), actor, query)
		switch {
		case errors.Is(err, matching.ErrInvalidQuery):
			// The other parameters were accepted above, so the cursor was refused.
			writeInvalidCandidatesQuery(c, []invalidParameterBody{{
				Name: "cursor", Code: codeInvalidFormat, Message: "Send the nextCursor of this list unchanged.",
			}})
		case err != nil:
			writeMatchingError(c, err)
		default:
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusOK, candidatePageBody(page))
		}
	}
}

// parseCandidatesQuery names every rejected parameter, ordered by name.
func parseCandidatesQuery(raw string) (matching.ListCandidatesQuery, []invalidParameterBody) {
	values, unreadable := readQuery(raw)
	var query matching.ListCandidatesQuery
	var rejected []invalidParameterBody
	reject := func(name, code, message string) {
		rejected = append(rejected, invalidParameterBody{Name: name, Code: code, Message: message})
	}
	for _, name := range slices.Sorted(maps.Keys(values)) {
		list := values[name]
		switch {
		case unreadable[name]:
			reject(name, codeInvalidFormat, "This parameter could not be read. Check its encoding.")
		case name != "limit" && name != "cursor":
			reject(name, codeUnknownParameter, "This parameter is not supported.")
		case len(list) > 1:
			reject(name, codeRepeated, "Send this parameter once.")
		case list[0] == "":
			reject(name, codeInvalidFormat, "Send a value or leave this parameter out.")
		case name == "cursor":
			query.Cursor = &list[0]
		default:
			limit, err := strconv.Atoi(list[0])
			switch {
			case err != nil:
				reject(name, codeInvalidFormat, "Send a whole number from 1 to 10.")
			case limit < 1 || limit > 10:
				reject(name, codeOutOfRange, "Choose a limit between 1 and 10.")
			default:
				query.Limit = &limit
			}
		}
	}
	return query, rejected
}

func writeInvalidCandidatesQuery(c *gin.Context, rejected []invalidParameterBody) {
	httpapi.WriteProblem(c, http.StatusBadRequest, gin.H{
		"type":              "urn:tripmind:problem:invalid-matching-query",
		"title":             "List parameters could not be accepted",
		"detail":            "Correct the listed parameters and try again.",
		"invalidParameters": rejected,
	})
}

func candidatePageBody(page matching.CandidatePage) candidatePageResponse {
	items := make([]candidateResponse, len(page.Items))
	for i, item := range page.Items {
		items[i] = candidateResponse{
			MemberID:     item.MemberID,
			DisplayName:  item.DisplayName,
			AvatarURL:    item.AvatarURL,
			Email:        item.Email,
			InterestTags: item.InterestTags,
			MatchScore:   item.MatchScore,
		}
	}
	return candidatePageResponse{Items: items, NextCursor: page.NextCursor}
}
