package planningapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func registerAgentSnapshot(router *gin.Engine, auth accounts.Authorization, snapshots planning.AgentSnapshots, metrics AgentReadMetrics) {
	router.GET(sessionsPath+"/:sessionId/agent-runs/:runId", countSnapshotRead(metrics), requireActiveMember(auth), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		run, err := snapshots.Get(c.Request.Context(), actor, c.Param("sessionId"), c.Param("runId"))
		if errors.Is(err, planning.ErrAgentRunNotFound) {
			httpapi.WriteProblemKind(c, http.StatusNotFound, "agent-run-not-found", "Agent run not found", "The run does not belong to this session.")
			return
		}
		if writeSessionError(c, err) {
			return
		}
		c.JSON(http.StatusOK, agentSnapshotBody(run, languageOf(c.GetHeader("Accept-Language"))))
	})
}

type agentRunSnapshot struct {
	RunID             string           `json:"runId"`
	InputRevision     int64            `json:"inputRevision"`
	ProgressRevision  int64            `json:"progressRevision"`
	State             string           `json:"state"`
	Phase             string           `json:"phase"`
	Milestone         string           `json:"milestone"`
	ProposalAvailable bool             `json:"proposalAvailable"`
	ResultAvailable   bool             `json:"resultAvailable"`
	Actions           agentRunActions  `json:"actions"`
	SelectionRevision *int64           `json:"selectionRevision"`
	Outcome           *agentRunOutcome `json:"outcome"`
}

type agentRunActions struct {
	EditSelection    bool `json:"editSelection"`
	ConfirmSelection bool `json:"confirmSelection"`
	AdoptResult      bool `json:"adoptResult"`
}

type agentRunOutcome struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
}

// agentSnapshotBody projects saved progress for reads, Start and stream delivery.
func agentSnapshotBody(run planning.AgentAdmissionResult, language planning.Language) agentRunSnapshot {
	state := run.State
	if state == "awaiting_confirmation" {
		state = "awaitingConfirmation"
	}
	milestone := "progress"
	if run.ProgressCode != nil {
		switch *run.ProgressCode {
		case "queued", "findingCandidates", "buildingSchedule", "checkingSchedule", "repairingDraft", "finished":
			milestone = *run.ProgressCode
		}
	}
	return agentRunSnapshot{
		RunID: run.RunID, InputRevision: run.InputRevision, ProgressRevision: run.ProgressRevision,
		State: state, Phase: run.Stage, Milestone: milestone, ProposalAvailable: run.SelectionRevision != nil || run.CheckpointProposal,
		ResultAvailable:   run.ResultAvailable(),
		SelectionRevision: run.SelectionRevision,
		Actions: agentRunActions{EditSelection: run.SelectionEditable(), ConfirmSelection: run.SelectionConfirmable(),
			AdoptResult: run.ResultAdoptable()},
		Outcome: agentSnapshotOutcome(run, language),
	}
}

func agentSnapshotOutcome(run planning.AgentAdmissionResult, language planning.Language) *agentRunOutcome {
	if run.OutcomeCode == nil {
		return nil
	}
	code, severity := *run.OutcomeCode, "info"
	if run.State == "limited" || run.State == "failed" {
		severity = "error"
	}
	vi, en := "Lượt lập kế hoạch đã kết thúc.", "The planning run has ended."
	switch code {
	case "cancelled":
		vi, en = "Lượt lập kế hoạch đã bị hủy.", "The planning run was cancelled."
	case "superseded":
		vi, en = "Một lượt lập kế hoạch mới đã thay thế lượt này.", "A newer planning run replaced this run."
	case "inputsChanged":
		vi, en = "Thông tin chuyến đi đã thay đổi.", "The trip inputs have changed."
	case "toolLimit", "processingLimit", "repairLimit", "providerLimit":
		vi, en = "Lượt lập kế hoạch đã đạt giới hạn xử lý.", "The planning run reached a processing limit."
	case "providerUnavailable", "invalidModelOutput", "profileUnavailable", "checkpointUnavailable":
		vi, en = "Lượt lập kế hoạch chưa thể hoàn tất.", "The planning run could not finish."
	case "candidateShortfall":
		vi, en = "Chưa tìm đủ địa điểm phù hợp.", "The run found too few eligible places."
	default:
		code = "runEnded"
	}
	message := vi
	if language == planning.English {
		message = en
	}
	return &agentRunOutcome{Code: code, Message: message, Severity: severity}
}
