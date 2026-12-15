package evaluation

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// ErrProviderStopped reports a spending cap or an exhausted quota that left
// requests unexecuted.
var ErrProviderStopped = errors.New("the provider stopped the batch before every request ran")

// ProviderUsage sums the counts the provider stated. A count it never stated
// is nil.
type ProviderUsage struct {
	InputTokens  *int64 `json:"inputTokens"`
	OutputTokens *int64 `json:"outputTokens"`
	CostMicros   *int64 `json:"costMicros"`
}

// Provenance identifies what produced a batch.
type Provenance struct {
	CodeRevision string
	ModifiedTree bool
	Model        planning.AgentExecutionProfile
	Inputs       []InputRecord
}

// InputRecord identifies one input by a portable name.
type InputRecord struct {
	Role    string `json:"role"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	SHA256  string `json:"sha256"`
}

// The identity of the unchanged scorer that the contract pins. The command
// reads no scorer, so the manifest names the one its output is made for.
const (
	scorerName     = "eval.mjs"
	scorerRevision = "a937cdf1cb97bfac0237034c3d3798f847d28d10"
	scorerSHA256   = "ce6c207a54e54de4a8e6ffbb4e42831be59bbe3edaa0e8c85a29fb5031bff559"
)

// HashInputs records the files of a loaded batch and the pinned scorer.
func HashInputs(in Inputs, batch Batch) ([]InputRecord, error) {
	type input struct{ role, path, name, version string }
	data := func(role, name string) input {
		return input{role: role, path: filepath.Join(in.DataDir, name), name: name}
	}
	files := []input{
		{role: "requests", path: in.RequestsFile, name: filepath.Base(in.RequestsFile)},
		data("places", placesFile), data("menuItems", itemsFile), data("travelTimes", travelFile),
		data("weather", weatherName),
	}
	if description := data("datasetDescription", "dataset.json"); exists(description.path) {
		files = append(files, description)
	}
	// A loaded batch holds one calendar for each file, in the order given.
	for i, path := range in.CalendarFiles {
		// A folder can be named after a user, so only the file is named.
		files = append(files, input{role: "calendar", path: path, version: batch.Calendars[i].Version,
			name: filepath.Base(path)})
	}
	records := make([]InputRecord, 0, len(files)+1)
	for _, file := range files {
		raw, err := os.ReadFile(file.path)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s", file.name)
		}
		records = append(records, InputRecord{Role: file.role, Name: file.name, Version: file.version, SHA256: hashOf(raw)})
	}
	return append(records, InputRecord{Role: "scorer", Name: scorerName, Version: scorerRevision, SHA256: scorerSHA256}), nil
}

func hashOf(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// The files of one batch.
const (
	plansName    = "plans.jsonl"
	toolLogName  = "tool-log.jsonl"
	evidenceName = "run-evidence.jsonl"
	manifestName = "manifest.json"
)

type manifest struct {
	SchemaVersion int               `json:"schemaVersion"`
	CodeRevision  string            `json:"codeRevision"`
	ModifiedTree  bool              `json:"modifiedTree"`
	Model         manifestModel     `json:"model"`
	Inputs        []InputRecord     `json:"inputs"`
	Outputs       map[string]string `json:"outputs"`
	Requests      []requestRecord   `json:"requests"`
}

// manifestModel holds no endpoint: the pinned profile version covers it.
type manifestModel struct {
	Provider           string `json:"provider"`
	Model              string `json:"model"`
	ProfileVersion     string `json:"profileVersion"`
	PromptRevision     string `json:"promptRevision"`
	ToolSchemaRevision string `json:"toolSchemaRevision"`
}

type requestRecord struct {
	RequestID   string         `json:"requestId"`
	RunID       string         `json:"runId"`
	Outcome     string         `json:"outcome"`
	Reason      *string        `json:"reason"`
	PlanWritten bool           `json:"planWritten"`
	ToolCalls   int            `json:"toolCalls"`
	Seconds     float64        `json:"seconds"`
	Usage       *ProviderUsage `json:"usage"`
}

// summary is what the restricted evidence says about a request beside its rows.
type summary struct {
	RequestID       string         `json:"requestId"`
	RunID           string         `json:"runId"`
	RepairRounds    int            `json:"repairRounds"`
	FinalValidation *string        `json:"finalValidation"`
	Usage           *ProviderUsage `json:"usage"`
}

// recordOf states how a request ended: completed, limited, shortfall or failed,
// with the safe code that explains it.
func recordOf(run RequestRun) requestRecord {
	outcome := "failed"
	switch {
	case run.Outcome == "candidateShortfall":
		outcome = "shortfall"
	case run.State == "completed" || run.State == "limited":
		outcome = run.State
	}
	record := requestRecord{
		RequestID: run.RequestID, RunID: run.RunID, Outcome: outcome, PlanWritten: run.Plan != nil,
		ToolCalls: run.Usage.ToolAttempts, Seconds: run.Elapsed.Seconds(), Usage: run.Provider,
	}
	if reason := cmp.Or(run.Reason, run.Outcome); reason != "" {
		record.Reason = &reason
	}
	return record
}

// Export writes the output files of a finished batch, and the manifest last, so
// that a manifest means a complete and reconciled batch. Its errors name no
// local path.
func Export(dir string, runs []RequestRun, provenance Provenance) error {
	for _, run := range runs {
		if len(run.Attempts) != run.Usage.ToolAttempts {
			return fmt.Errorf("%w: request %s has %d tool log rows for %d counted attempts",
				ErrEvidenceIntegrity, run.RequestID, len(run.Attempts), run.Usage.ToolAttempts)
		}
	}
	outputs := map[string]string{}
	for _, output := range []struct {
		name  string
		write func(io.Writer, []RequestRun) error
	}{{plansName, WritePlans}, {toolLogName, WriteToolLog}, {evidenceName, writeEvidenceFile}} {
		var content bytes.Buffer
		if err := output.write(&content, runs); err != nil {
			return fmt.Errorf("cannot encode %s", output.name)
		}
		// The hash is of what the file holds once it is closed.
		written, err := writeFile(filepath.Join(dir, output.name), content.Bytes())
		if err != nil {
			return fmt.Errorf("cannot write %s", output.name)
		}
		if output.name != evidenceName {
			outputs[output.name] = hashOf(written)
		}
	}
	return writeManifest(dir, runs, provenance, outputs)
}

// writeFile creates a new file and returns what it then holds.
func writeFile(path string, content []byte) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = file.Write(content)
	if err := errors.Join(err, file.Close()); err != nil {
		return nil, err
	}
	written, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(written, content) {
		return nil, errors.New("the file does not hold what was written")
	}
	return written, nil
}

// writeEvidenceFile writes one record for each tool log row, then one for each
// request.
func writeEvidenceFile(w io.Writer, runs []RequestRun) error {
	if err := WriteRunEvidence(w, runs); err != nil {
		return err
	}
	lines := json.NewEncoder(w)
	for _, run := range runs {
		record := summary{RequestID: run.RequestID, RunID: run.RunID,
			RepairRounds: run.Usage.RepairRounds, Usage: run.Provider}
		if run.Result != nil {
			record.FinalValidation = &run.Result.Value.Validation
		}
		if err := lines.Encode(record); err != nil {
			return err
		}
	}
	return nil
}

// writeManifest moves a complete manifest into place, so that no partial one is
// ever taken for it.
func writeManifest(dir string, runs []RequestRun, provenance Provenance, outputs map[string]string) error {
	model := provenance.Model
	document := manifest{
		SchemaVersion: 1, CodeRevision: provenance.CodeRevision, ModifiedTree: provenance.ModifiedTree,
		Model: manifestModel{Provider: model.Provider, Model: model.Model, ProfileVersion: model.Version,
			PromptRevision: model.PromptRevision, ToolSchemaRevision: model.ToolSchemaRevision},
		Inputs: provenance.Inputs, Outputs: outputs, Requests: make([]requestRecord, len(runs)),
	}
	for i, run := range runs {
		document.Requests[i] = recordOf(run)
	}
	content, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("cannot encode %s", manifestName)
	}
	draft := filepath.Join(dir, manifestName+".tmp")
	if _, err := writeFile(draft, append(content, '\n')); err != nil {
		return fmt.Errorf("cannot write %s", manifestName)
	}
	if err := os.Rename(draft, filepath.Join(dir, manifestName)); err != nil {
		_ = os.Remove(draft)
		return fmt.Errorf("cannot write %s", manifestName)
	}
	return nil
}

// add counts what one model attempt stated.
func (u *ProviderUsage) add(evidence planning.AgentAttemptEvidence) *ProviderUsage {
	if evidence.InputTokens == nil && evidence.OutputTokens == nil && evidence.CostMicros == nil {
		return u
	}
	if u == nil {
		u = &ProviderUsage{}
	}
	sum := func(total, count *int64) *int64 {
		if count == nil {
			return total
		}
		out := *count
		if total != nil {
			out += *total
		}
		return &out
	}
	u.InputTokens = sum(u.InputTokens, evidence.InputTokens)
	u.OutputTokens = sum(u.OutputTokens, evidence.OutputTokens)
	u.CostMicros = sum(u.CostMicros, evidence.CostMicros)
	return u
}
