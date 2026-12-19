//go:build integration && livecontract

package stopfeedbackintegration

import (
	"bufio"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
)

var runPostman = flag.Bool("postman", false, "run the isolated Stop Feedback Postman scenario")

const contractsDir = "../../../../../docs/contracts"

// pathItems maps each stop feedback path to its path item file.
var pathItems = map[string]string{
	"/schedules/{scheduleId}/stop-reports": "paths/stop-feedback/schedule-stop-reports.yaml",
	"/stop-reports":                        "paths/stop-feedback/stop-reports.yaml",
	"/admin/stop-reports":                  "paths/stop-feedback/admin-stop-reports.yaml",
	"/admin/stop-reports/{reportId}":       "paths/stop-feedback/admin-stop-report.yaml",
}

// documented lists the responses the Node tests must have checked. A 500 is
// documented too, but no request can cause one.
var documented = []string{
	"post /schedules/{scheduleId}/stop-reports 201", "post /schedules/{scheduleId}/stop-reports 400",
	"post /schedules/{scheduleId}/stop-reports 401", "post /schedules/{scheduleId}/stop-reports 403",
	"post /schedules/{scheduleId}/stop-reports 404", "post /schedules/{scheduleId}/stop-reports 409",
	"post /schedules/{scheduleId}/stop-reports 415", "post /schedules/{scheduleId}/stop-reports 422",
	"get /schedules/{scheduleId}/stop-reports 200", "get /schedules/{scheduleId}/stop-reports 400",
	"get /schedules/{scheduleId}/stop-reports 401", "get /schedules/{scheduleId}/stop-reports 403",
	"get /schedules/{scheduleId}/stop-reports 404",
	"get /stop-reports 200", "get /stop-reports 400", "get /stop-reports 401", "get /stop-reports 403",
	"get /admin/stop-reports 200", "get /admin/stop-reports 400",
	"get /admin/stop-reports 401", "get /admin/stop-reports 403",
	"get /admin/stop-reports/{reportId} 200", "get /admin/stop-reports/{reportId} 401",
	"get /admin/stop-reports/{reportId} 403", "get /admin/stop-reports/{reportId} 404",
}

// TestLiveContracts checks Stop Feedback over HTTP against the OpenAPI
// contract with the Node tests and, with -args -postman, runs the Postman
// scenario against the same backend. Each runner has its own accounts.
func TestLiveContracts(t *testing.T) {
	live := newLiveStopFeedback(t)

	t.Run("node", func(t *testing.T) {
		fixtures := live.seed(t, "node")
		responses := filepath.Join(t.TempDir(), "responses.jsonl")
		node := exec.CommandContext(t.Context(), "node", "--test", "--test-reporter=tap",
			"tests/contract/stop-feedback/*.test.mjs")
		node.Dir = contractsDir
		node.Env = append(node.Environ(),
			"STOP_FEEDBACK_API_URL="+live.url,
			"STOP_FEEDBACK_RESPONSES_FILE="+responses)
		for name, value := range fixtures.values {
			node.Env = append(node.Env, "STOP_FEEDBACK_"+environmentName(name)+"="+value)
		}
		output, err := node.CombinedOutput()
		report := fixtures.redact(string(output))
		if err != nil {
			t.Errorf("contract tests: %v\n%s", err, report)
		}
		// A file that matched nothing or skipped everything also exits 0.
		count := func(label string) int {
			match := regexp.MustCompile(`(?m)^# ` + label + ` (\d+)$`).FindStringSubmatch(report)
			if match == nil {
				t.Fatalf("the report has no %q count\n%s", label, report)
			}
			n, _ := strconv.Atoi(match[1])
			return n
		}
		if tests, skipped := count("tests"), count("skipped"); tests == 0 || skipped != 0 {
			t.Fatalf("tests = %d, skipped = %d, want some and none\n%s", tests, skipped, report)
		}
		checkResponses(t, responses)
	})

	t.Run("postman", func(t *testing.T) {
		if !*runPostman {
			t.Skip("pass -args -postman to run the Stop Feedback Postman scenario")
		}
		fixtures := live.seed(t, "postman")
		// The past trip is reported while no checked release is active. The
		// collection reads no place, which would need one.
		mustExec(t, live.ctx, live.db, `UPDATE checked_releases SET is_active = false WHERE is_active`)
		live.runPostman(t, fixtures)
	})
}

// checkResponses validates every body the Node tests recorded against its
// documented schema, and that no documented response was left out.
func checkResponses(t *testing.T, file string) {
	t.Helper()
	recorded, err := os.Open(file)
	if err != nil {
		t.Fatalf("the contract tests recorded no response: %v", err)
	}
	defer func() { _ = recorded.Close() }()

	contracts := contractschema.New(t)
	seen := map[string]bool{}
	lines := bufio.NewScanner(recorded)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var line struct {
			Path, Method, Body string
			Status             int
		}
		if err := json.Unmarshal(lines.Bytes(), &line); err != nil {
			t.Fatalf("recorded response: %v", err)
		}
		key := line.Method + " " + line.Path + " " + strconv.Itoa(line.Status)
		seen[key] = true
		want := contracts.ResponseOf(t, pathItems[line.Path], line.Method, strconv.Itoa(line.Status))
		if err := contracts.Validate(t, want, []byte(line.Body)); err != nil {
			t.Errorf("%s does not match the contract: %v\n%s", key, err, line.Body)
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	for _, key := range documented {
		if !seen[key] {
			t.Errorf("no response was checked for %s", key)
		}
	}
}

// runPostman runs the collection. Tokens reach it through an environment file
// that only this test's user can read, never through an argument.
func (l *liveStopFeedback) runPostman(t *testing.T, fixtures liveFixtures) {
	t.Helper()
	type variable struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	values := []variable{{"baseUrl", l.url}}
	for name, value := range fixtures.values {
		values = append(values, variable{name, value})
	}
	raw, err := json.Marshal(map[string]any{"name": "stop-feedback", "values": values})
	if err != nil {
		t.Fatal(err)
	}
	environment := filepath.Join(t.TempDir(), "environment.json")
	if err := os.WriteFile(environment, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	collection := exec.CommandContext(t.Context(), npm, "exec", "--no", "--", "postman", "collection", "run",
		"tests/api/stop-feedback/stop-feedback.postman_collection.json",
		"-e", environment)
	collection.Dir = contractsDir
	output, err := collection.CombinedOutput()
	if err != nil {
		t.Fatalf("stop feedback collection: %v\n%s", err, fixtures.redact(string(output)))
	}
	t.Log(strings.TrimSpace(fixtures.redact(string(output))))
}
