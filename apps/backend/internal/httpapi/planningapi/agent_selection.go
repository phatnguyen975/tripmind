package planningapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// maxSelectionPlaces is the published bound of one pinned or removed set.
const maxSelectionPlaces = 12

func registerAgentSelection(router *gin.Engine, auth accounts.Authorization, selections planning.AgentSelections) {
	router.PUT(sessionsPath+"/:sessionId/agent-runs/:runId/selection", requireActiveMember(auth), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		request := decodeAgentSelection(body)
		if body.WriteInvalidIfAny(c) {
			return
		}
		view, err := selections.Replace(c.Request.Context(), actor, c.Param("sessionId"), c.Param("runId"), request)
		if err != nil {
			writeAgentSelectionError(c, err)
			return
		}
		c.JSON(http.StatusOK, agentSelectionBody(view))
	})
}

func decodeAgentSelection(body *httpapi.RequestObject) planning.AgentSelectionRequest {
	var request planning.AgentSelectionRequest
	body.RejectUnknown("selectionRevision", "pinnedPlaceIds", "removedPlaceIds")
	request.Revision = decodeSelectionRevision(body)
	request.Pinned = decodePlaceSet(body, "pinnedPlaceIds")
	request.Removed = decodePlaceSet(body, "removedPlaceIds")
	return request
}

// decodeSelectionRevision reads the revision the creator reviewed.
func decodeSelectionRevision(body *httpapi.RequestObject) int64 {
	return decodeRequiredRevision(body, "selectionRevision")
}

// decodeRequiredRevision reads a positive revision the body must hold.
func decodeRequiredRevision(body *httpapi.RequestObject, name string) int64 {
	pointer := "/" + name
	raw, found := body.Raw(name)
	if !found {
		body.AddIssue(pointer, httpapi.FieldRequired, messageFor(pointer))
	} else if revision, ok := decodeInteger(raw); ok && revision > 0 {
		return revision
	} else {
		body.AddIssue(pointer, httpapi.FieldInvalid, messageFor(pointer))
	}
	return 0
}

// decodePlaceSet reads the shape of a set. Whether its places belong to the
// proposal is decided with the stored run.
func decodePlaceSet(body *httpapi.RequestObject, name string) []string {
	pointer := "/" + name
	raw, found := body.Raw(name)
	if !found {
		body.AddIssue(pointer, httpapi.FieldRequired, messageFor(pointer))
		return nil
	}
	var elements []json.RawMessage
	if json.Unmarshal(raw, &elements) != nil || elements == nil || len(elements) > maxSelectionPlaces {
		body.AddIssue(pointer, httpapi.FieldInvalid, messageFor(pointer))
		return nil
	}
	ids := make([]string, len(elements))
	for i, element := range elements {
		if !decodeString(element, &ids[i]) {
			item := pointer + "/" + strconv.Itoa(i)
			body.AddIssue(item, httpapi.FieldInvalid, messageFor(item))
		}
	}
	return ids
}

func writeAgentSelectionError(c *gin.Context, err error) {
	conflict := func(problem, title, detail string) {
		httpapi.WriteProblemKind(c, http.StatusConflict, problem, title, detail)
	}
	switch {
	case errors.Is(err, planning.ErrAgentRunNotFound):
		httpapi.WriteProblemKind(c, http.StatusNotFound, "agent-run-not-found", "Agent run not found", "The run does not belong to this session.")
	case errors.Is(err, planning.ErrAgentSelectionStale):
		conflict("agent-selection-stale", "Selection revision changed", "Read the latest proposal and review the saved selection.")
	case errors.Is(err, planning.ErrAgentSelectionNotEditable):
		conflict("agent-selection-not-editable", "Selection cannot be edited", "Read the current run status for the available action.")
	case errors.Is(err, planning.ErrAgentInputRevisionStale):
		conflict("agent-input-revision-stale", "Trip inputs changed", "Start a new run for these trip inputs.")
	case errors.Is(err, planning.ErrAgentRunLimitReached):
		conflict("agent-run-limit-reached", "Run allowance exhausted", "Review the current result or continue editing the existing draft.")
	default:
		writeSessionError(c, err)
	}
}

func agentSelectionBody(view planning.AgentSelectionView) agentSelection {
	return agentSelection{
		SelectionRevision: view.Revision, Confirmed: view.Confirmed,
		PinnedPlaceIDs:  append([]string{}, view.Pinned...),
		RemovedPlaceIDs: append([]string{}, view.Removed...),
	}
}
