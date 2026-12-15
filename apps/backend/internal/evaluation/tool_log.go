package evaluation

import (
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// ErrEvidenceIntegrity reports a counted reservation that has no reliable
// record of what ran, so the export of the batch cannot be complete.
var ErrEvidenceIntegrity = errors.New("the run evidence is incomplete")

// ToolAttempt is one counted tool attempt of a request.
type ToolAttempt struct {
	// Seq starts at 1 and counts the attempts of the request across stages.
	Seq int
	// Tool and Arguments are as the call was made, before any validation.
	Tool      string
	Arguments []byte
	// Stage, Origin, ArgumentsValid, Outcome and Duration are restricted
	// evidence. A batch shares the duration of its dispatch.
	Stage, Origin  string
	ArgumentsValid bool
	Outcome        string
	Duration       time.Duration
}

// toolAttempt is the record of one settled attempt of a tool dispatch.
func toolAttempt(seq int, event planning.AgentRunEvidence, arguments []byte) ToolAttempt {
	origin := event.Attempt.Origin
	if origin == "backend" {
		origin = "backendCheck"
	}
	return ToolAttempt{
		Seq: seq, Tool: event.Attempt.Tool, Arguments: arguments,
		Stage: event.Stage, Origin: origin, Outcome: event.Outcome, Duration: event.Duration,
		ArgumentsValid: event.Attempt.ArgumentsValid != nil && *event.Attempt.ArgumentsValid,
	}
}

// WriteToolLog writes the published tool log: one row per counted attempt.
func WriteToolLog(w io.Writer, runs []RequestRun) error {
	return writeRows(w, runs, func(run RequestRun, attempt ToolAttempt) any {
		// JSON stays as supplied; anything else is kept as its original text.
		var arguments any = string(attempt.Arguments)
		if json.Valid(attempt.Arguments) {
			arguments = json.RawMessage(attempt.Arguments)
		}
		return struct {
			RequestID string `json:"requestId"`
			Seq       int    `json:"seq"`
			Tool      string `json:"tool"`
			Args      any    `json:"args"`
		}{run.RequestID, attempt.Seq, attempt.Tool, arguments}
	})
}

// WriteRunEvidence writes the restricted record of each tool log row. It holds
// no argument, prompt, model response or credential.
func WriteRunEvidence(w io.Writer, runs []RequestRun) error {
	return writeRows(w, runs, func(run RequestRun, attempt ToolAttempt) any {
		return struct {
			RequestID      string `json:"requestId"`
			RunID          string `json:"runId"`
			Seq            int    `json:"seq"`
			Stage          string `json:"stage"`
			Origin         string `json:"origin"`
			ArgumentsValid bool   `json:"argumentsValid"`
			Outcome        string `json:"outcome"`
			DurationMS     int64  `json:"durationMs"`
		}{run.RequestID, run.RunID, attempt.Seq, attempt.Stage, attempt.Origin,
			attempt.ArgumentsValid, attempt.Outcome, attempt.Duration.Milliseconds()}
	})
}

// writeRows writes one JSON line for each attempt, in request order.
func writeRows(w io.Writer, runs []RequestRun, row func(RequestRun, ToolAttempt) any) error {
	lines := json.NewEncoder(w)
	// The text of a call is written as it was made.
	lines.SetEscapeHTML(false)
	for _, run := range runs {
		for _, attempt := range run.Attempts {
			if err := lines.Encode(row(run, attempt)); err != nil {
				return err
			}
		}
	}
	return nil
}
