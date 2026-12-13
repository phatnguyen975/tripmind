package planningapi

import (
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// evaluationResponse is the contract's evaluation schema. A cap's value and
// holder have no field here, so no response can carry them.
type evaluationResponse struct {
	EvaluatedAt    time.Time                 `json:"evaluatedAt"`
	Release        releaseResponse           `json:"release"`
	InputRevision  int64                     `json:"inputRevision"`
	DraftRevision  int64                     `json:"draftRevision"`
	Budget         *budgetResponse           `json:"budget"`
	Participants   []participantEstimateBody `json:"participants"`
	Stops          []stopCostsResponse       `json:"stops"`
	TotalVnd       int64                     `json:"totalVnd"`
	Violations     []violationResponse       `json:"violations"`
	Warnings       []warningResponse         `json:"warnings"`
	Saveable       bool                      `json:"saveable"`
	EstimateDigest string                    `json:"estimateDigest"`
}

type releaseResponse struct {
	Version string `json:"version"`
}

type budgetResponse struct {
	Kind      string `json:"kind"`
	AmountVnd int64  `json:"amountVnd"`
}

type participantEstimateBody struct {
	ParticipantID        string `json:"participantId"`
	DisplayName          string `json:"displayName"`
	EstimateVnd          int64  `json:"estimateVnd"`
	Complete             bool   `json:"complete"`
	ExceedsApplicableCap bool   `json:"exceedsApplicableCap"`
}

type stopCostsResponse struct {
	StopID string         `json:"stopId"`
	Costs  []costResponse `json:"costs"`
}

type costResponse struct {
	ParticipantID  string `json:"participantId"`
	VisitChargeVnd *int64 `json:"visitChargeVnd"`
	AddOnsVnd      int64  `json:"addOnsVnd"`
	TotalVnd       *int64 `json:"totalVnd"`
}

type violationResponse struct {
	Code          string  `json:"code"`
	Message       string  `json:"message"`
	Date          *string `json:"date"`
	CivilDate     *string `json:"civilDate"`
	StopID        *string `json:"stopId"`
	ParticipantID *string `json:"participantId"`
	OptionID      *string `json:"optionId"`
}

type warningResponse struct {
	Code      string  `json:"code"`
	Message   string  `json:"message"`
	Date      string  `json:"date"`
	CivilDate *string `json:"civilDate"`
	StopID    *string `json:"stopId"`
}

// evaluationBody maps an evaluation to its response for the given revisions.
func evaluationBody(result planning.EvaluationResult, inputRevision, draftRevision int64) evaluationResponse {
	response := evaluationResponse{
		EvaluatedAt: result.EvaluatedAt.UTC(), Release: releaseResponse{Version: result.ReleaseVersion},
		InputRevision: inputRevision, DraftRevision: draftRevision,
		Participants: participantEstimateBodies(result.Participants),
		Stops:        stopCostBodies(result.Stops),
		TotalVnd:     int64(result.TotalVnd),
		Violations:   violationBodies(result.Violations),
		Warnings:     warningBodies(result.Warnings),
		Saveable:     result.Saveable, EstimateDigest: result.EstimateDigest,
	}
	if result.Budget != nil {
		response.Budget = &budgetResponse{Kind: string(result.Budget.Kind), AmountVnd: int64(result.Budget.AmountVnd)}
	}
	return response
}

func participantEstimateBodies(participants []planning.ParticipantEstimate) []participantEstimateBody {
	out := make([]participantEstimateBody, len(participants))
	for i, p := range participants {
		out[i] = participantEstimateBody{
			ParticipantID: string(p.ParticipantID), DisplayName: p.DisplayName, EstimateVnd: int64(p.EstimateVnd),
			Complete: p.Complete, ExceedsApplicableCap: p.ExceedsApplicableCap,
		}
	}
	return out
}

func stopCostBodies(stops []planning.StopSpending) []stopCostsResponse {
	out := make([]stopCostsResponse, len(stops))
	for i, stop := range stops {
		costs := make([]costResponse, len(stop.Costs))
		for j, cost := range stop.Costs {
			costs[j] = costResponse{
				ParticipantID: string(cost.ParticipantID), VisitChargeVnd: vndPointer(cost.VisitChargeVnd),
				AddOnsVnd: int64(cost.AddOnsVnd), TotalVnd: vndPointer(cost.TotalVnd),
			}
		}
		out[i] = stopCostsResponse{StopID: string(stop.StopID), Costs: costs}
	}
	return out
}

func violationBodies(violations []planning.ExplainedViolation) []violationResponse {
	out := make([]violationResponse, len(violations))
	for i, v := range violations {
		out[i] = violationResponse{
			Code: string(v.Code), Message: v.Message, Date: datePointer(v.Date), CivilDate: datePointer(v.CivilDate),
			StopID: textPointer(string(v.StopID)), ParticipantID: textPointer(string(v.ParticipantID)), OptionID: textPointer(string(v.OptionID)),
		}
	}
	return out
}

func warningBodies(warnings []planning.ExplainedWarning) []warningResponse {
	out := make([]warningResponse, len(warnings))
	for i, w := range warnings {
		out[i] = warningResponse{
			Code: string(w.Code), Message: w.Message, Date: w.Date.String(),
			CivilDate: datePointer(w.CivilDate), StopID: textPointer(string(w.StopID)),
		}
	}
	return out
}

func vndPointer(amount *planning.Vnd) *int64 {
	if amount == nil {
		return nil
	}
	value := int64(*amount)
	return &value
}

// datePointer is nil for the zero date, which means no date.
func datePointer(date planning.LocalDate) *string {
	if date == (planning.LocalDate{}) {
		return nil
	}
	text := date.String()
	return &text
}

// textPointer is nil for empty text, which means none.
func textPointer(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}
