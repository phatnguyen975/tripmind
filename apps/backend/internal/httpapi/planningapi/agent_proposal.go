package planningapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func registerAgentProposal(router *gin.Engine, auth accounts.Authorization, proposals planning.AgentProposals) {
	router.GET(sessionsPath+"/:sessionId/agent-runs/:runId/proposal", requireActiveMember(auth), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		view, err := proposals.Get(c.Request.Context(), actor, c.Param("sessionId"), c.Param("runId"))
		switch {
		case errors.Is(err, planning.ErrAgentRunNotFound):
			httpapi.WriteProblemKind(c, http.StatusNotFound, "agent-run-not-found", "Agent run not found", "The run does not belong to this session.")
			return
		case errors.Is(err, planning.ErrAgentProposalUnavailable):
			httpapi.WriteProblemKind(c, http.StatusConflict, "agent-proposal-unavailable", "Proposal unavailable", "Read the run snapshot for the current progress or failure.")
			return
		}
		if writeSessionError(c, err) {
			return
		}
		c.JSON(http.StatusOK, agentProposalBody(view))
	})
}

type agentProposal struct {
	RunID         string                        `json:"runId"`
	InputRevision int64                         `json:"inputRevision"`
	Release       releaseRef                    `json:"release"`
	Language      planning.Language             `json:"language"`
	Kind          planning.AgentProposalKind    `json:"kind"`
	Candidates    []agentCandidate              `json:"candidates"`
	DayFrame      []planning.AgentDayFrameEntry `json:"dayFrame"`
	Selection     *agentSelection               `json:"selection"`
}

type releaseRef struct {
	Version string `json:"version"`
}

type agentCandidate struct {
	Place  placeRefResponse `json:"place"`
	Scores []agentScore     `json:"scores"`
}

type agentScore struct {
	ParticipantID planning.ParticipantID `json:"participantId"`
	Score         float64                `json:"score"`
	Rationale     string                 `json:"rationale"`
}

type agentSelection struct {
	SelectionRevision int64    `json:"selectionRevision"`
	PinnedPlaceIDs    []string `json:"pinnedPlaceIds"`
	RemovedPlaceIDs   []string `json:"removedPlaceIds"`
	Confirmed         bool     `json:"confirmed"`
}

func agentProposalBody(view planning.AgentProposalView) agentProposal {
	body := agentProposal{
		RunID: view.RunID, InputRevision: view.InputRevision, Release: releaseRef{Version: view.ReleaseVersion},
		Language: view.Language, Kind: view.Kind, Candidates: []agentCandidate{},
		DayFrame: append([]planning.AgentDayFrameEntry{}, view.DayFrame...),
	}
	for _, candidate := range view.Candidates {
		scores := []agentScore{}
		for _, score := range candidate.Scores {
			scores = append(scores, agentScore{ParticipantID: score.ParticipantID, Score: score.Score, Rationale: score.Rationale})
		}
		body.Candidates = append(body.Candidates, agentCandidate{Place: placeRef(candidate.Place), Scores: scores})
	}
	if selection := view.Selection; selection != nil {
		body.Selection = &agentSelection{
			SelectionRevision: selection.Revision, Confirmed: selection.Confirmed,
			PinnedPlaceIDs:  append([]string{}, selection.Pinned...),
			RemovedPlaceIDs: append([]string{}, selection.Removed...),
		}
	}
	return body
}
