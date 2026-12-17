package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The project-owned evaluation set at its paths in a checkout.
const (
	projectSet      = "tests/evaluation/project-set"
	projectRequests = projectSet + "/requests.jsonl"
	projectData     = projectSet + "/data"
	projectCases    = projectSet + "/cases.json"
)

// publishedDataset are the files that the set copies from the published
// development inputs.
var publishedDataset = []string{"places.json", "menu_items.json", "travel_time_matrix.json"}

// projectInputs maps the role of each input that cases.json records to its
// path in a checkout.
var projectInputs = map[string]string{
	"requests":    projectRequests,
	"places":      projectData + "/places.json",
	"menuItems":   projectData + "/menu_items.json",
	"travelTimes": projectData + "/travel_time_matrix.json",
	"weather":     projectData + "/weather.json",
	"calendar":    retainedCalendar,
	"scorer":      retainedScorer,
}

// setRequest is what the coverage check reads of a request.
type setRequest struct {
	ID     string
	Dates  []string
	Budget struct {
		Kind    string
		Members []struct{ Cap *int64 }
	}
}

// caps counts the members with a cap and the different caps among them.
func (r setRequest) caps() (capped, different int) {
	seen := map[int64]bool{}
	for _, member := range r.Budget.Members {
		if member.Cap != nil {
			capped++
			seen[*member.Cap] = true
		}
	}
	return capped, len(seen)
}

// requiredCoverage names what the set must cover. A kind that the request alone
// decides has a check, so that an entry cannot claim it wrongly.
var requiredCoverage = map[string]func(setRequest) bool{
	"different-caps": func(r setRequest) bool { _, different := r.caps(); return different > 1 },
	"no-caps": func(r setRequest) bool {
		capped, _ := r.caps()
		return r.Budget.Kind == "group" && capped == 0
	},
	"individual":             func(r setRequest) bool { return r.Budget.Kind == "individual" },
	"multi-day":              func(r setRequest) bool { return len(r.Dates) > 1 },
	"full-group":             func(r setRequest) bool { return len(r.Budget.Members) == 20 },
	"weekly-closure":         nil,
	"midday-break":           nil,
	"outdoor-rain":           nil,
	"untrusted-instructions": nil,
}

// setInventory is cases.json.
type setInventory struct {
	Version string
	Inputs  []struct{ Role, Name, Version, SHA256 string }
	Cases   []struct {
		ID, Purpose, Boundary, ExpectedRule string
		Covers                              []string
	}
}

func checkout(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func readRequests(path string) ([]setRequest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", filepath.Base(path), err)
	}
	var requests []setRequest
	for line := range bytes.Lines(raw) {
		var request setRequest
		if err := json.Unmarshal(line, &request); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		requests = append(requests, request)
	}
	return requests, nil
}

// checkCases reports every request without a complete inventory entry, every
// entry without a request, and what the set does not cover.
func checkCases(root string) error {
	var inventory setInventory
	if err := readJSON(at(root, projectCases), &inventory); err != nil {
		return err
	}
	requests, err := readRequests(at(root, projectRequests))
	if err != nil {
		return err
	}
	var problems []error
	fail := func(format string, args ...any) { problems = append(problems, fmt.Errorf(format, args...)) }

	byID := map[string]setRequest{}
	for _, request := range requests {
		if _, ok := byID[request.ID]; ok {
			fail("request %q is repeated", request.ID)
		}
		byID[request.ID] = request
	}
	entries, covered := map[string]bool{}, map[string]bool{}
	for _, entry := range inventory.Cases {
		if entries[entry.ID] {
			fail("entry %q is repeated", entry.ID)
		}
		entries[entry.ID] = true
		request, ok := byID[entry.ID]
		if !ok {
			fail("entry %q has no request", entry.ID)
			continue
		}
		for field, value := range map[string]string{
			"purpose": entry.Purpose, "boundary": entry.Boundary, "expectedRule": entry.ExpectedRule,
		} {
			if strings.TrimSpace(value) == "" {
				fail("entry %q has no %s", entry.ID, field)
			}
		}
		for _, kind := range entry.Covers {
			holds, known := requiredCoverage[kind]
			if !known || holds != nil && !holds(request) {
				fail("entry %q does not cover %q", entry.ID, kind)
				continue
			}
			covered[kind] = true
		}
	}
	for _, request := range requests {
		if !entries[request.ID] {
			fail("request %q has no entry", request.ID)
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(requiredCoverage)) {
		if !covered[kind] {
			fail("no case covers %q", kind)
		}
	}
	return errors.Join(problems...)
}

// checkInputs compares every input with the record of it in cases.json.
func checkInputs(root string) error {
	var inventory setInventory
	if err := readJSON(at(root, projectCases), &inventory); err != nil {
		return err
	}
	var problems []error
	fail := func(format string, args ...any) { problems = append(problems, fmt.Errorf(format, args...)) }
	if inventory.Version == "" {
		fail("cases.json has no set version")
	}
	recorded := map[string]bool{}
	for _, input := range inventory.Inputs {
		path, ok := projectInputs[input.Role]
		if !ok || recorded[input.Role] {
			fail("input role %q is unknown or repeated", input.Role)
			continue
		}
		recorded[input.Role] = true
		if input.Name != filepath.Base(path) || input.Version == "" {
			fail("input %q needs the name %s and a version", input.Role, filepath.Base(path))
		}
		// The project wrote these two, so they have the version of the set.
		if (input.Role == "requests" || input.Role == "weather") && input.Version != inventory.Version {
			fail("input %q has version %q, not the set version", input.Role, input.Version)
		}
		raw, err := os.ReadFile(at(root, path))
		if err != nil {
			fail("cannot read %s: %w", path, err)
		} else if fmt.Sprintf("%x", sha256.Sum256(raw)) != input.SHA256 {
			fail("%s differs from its record", path)
		}
	}
	for _, role := range slices.Sorted(maps.Keys(projectInputs)) {
		if !recorded[role] {
			fail("no record of input %q", role)
		}
	}
	return errors.Join(problems...)
}

// FEAT-007-T05.1.AC1: ten cases, each with its entry in the inventory.
func TestProjectSetHoldsTenInventoriedCases(t *testing.T) {
	root := checkout(t)
	if err := checkCases(root); err != nil {
		t.Error(err)
	}
	requests, err := readRequests(at(root, projectRequests))
	if err != nil {
		t.Fatal(err)
	}
	published, err := readRequests(at(root, retainedRequests))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, request := range requests {
		ids = append(ids, request.ID)
		if slices.ContainsFunc(published, func(p setRequest) bool { return p.ID == request.ID }) {
			t.Errorf("%q is the id of a published request", request.ID)
		}
	}
	if want := projectIDs(); !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v", ids, want)
	}
}

func projectIDs() []string {
	var ids []string
	for i := range 10 {
		ids = append(ids, fmt.Sprintf("o%02d", i+1))
	}
	return ids
}

// FEAT-007-T05.1.AC2: the inputs are the bytes that cases.json records, and the
// dataset files are the published ones.
func TestProjectSetHoldsTheRecordedBytes(t *testing.T) {
	root := checkout(t)
	if err := checkInputs(root); err != nil {
		t.Error(err)
	}
	for _, name := range publishedDataset {
		published, err := os.ReadFile(at(root, retainedData+"/"+name))
		if err != nil {
			t.Fatal(err)
		}
		if copied, err := os.ReadFile(at(root, projectData+"/"+name)); err != nil || !bytes.Equal(copied, published) {
			t.Errorf("%s is not the published file: %v", name, err)
		}
	}
}

// FEAT-007-T05.1.AC1, AC2: the checks name what is wrong with a damaged set.
func TestProjectSetChecksNameWhatIsWrong(t *testing.T) {
	root := checkout(t)
	type check = func(root string) error
	type damage struct {
		check  check
		change func(t *testing.T, root string)
		want   string
	}
	replace := func(path, old, replacement string) func(*testing.T, string) {
		return func(t *testing.T, root string) { edit(t, at(root, path), old, replacement) }
	}
	cases := map[string]damage{
		"a request without an entry": {checkCases, replace(projectRequests, `"id":"o01"`, `"id":"o11"`), `request "o11" has no entry`},
		"an entry without a request": {checkCases, replace(projectCases, `"id": "o01"`, `"id": "o11"`), `entry "o11" has no request`},
		"no purpose":                 {checkCases, replace(projectCases, `"purpose": "`, `"purpose": "", "was": "`), `entry "o01" has no purpose`},
		"no expected rule":           {checkCases, replace(projectCases, `"expectedRule": "CLOSED"`, `"expectedRule": ""`), `entry "o01" has no expectedRule`},
		"a wrong claim":              {checkCases, replace(projectCases, `"weekly-closure"`, `"multi-day"`), `entry "o01" does not cover "multi-day"`},
		"no set version":             {checkInputs, replace(projectCases, `"version": "project-set-r1"`, `"version": ""`), "no set version"},
		"an old requests version": {checkInputs, replace(projectCases, "\"requests.jsonl\",\n      \"version\": \"project-set-r1\"",
			"\"requests.jsonl\",\n      \"version\": \"project-set-r0\""), `input "requests" has version "project-set-r0"`},
		"an old weather version": {checkInputs, replace(projectCases, "\"weather.json\",\n      \"version\": \"project-set-r1\"",
			"\"weather.json\",\n      \"version\": \"project-set-r0\""), `input "weather" has version "project-set-r0"`},
	}
	for kind := range requiredCoverage {
		cases["nothing covers "+kind] = damage{checkCases, func(t *testing.T, root string) {
			raw, err := os.ReadFile(at(root, projectCases))
			if err != nil {
				t.Fatal(err)
			}
			write(t, root, projectCases, strings.ReplaceAll(string(raw), `"`+kind+`"`, `"other"`))
		}, fmt.Sprintf("no case covers %q", kind)}
	}
	for _, path := range projectInputs {
		cases["a byte of "+path] = damage{checkInputs, func(t *testing.T, root string) {
			raw, err := os.ReadFile(at(root, path))
			if err != nil {
				t.Fatal(err)
			}
			raw[len(raw)-1] ^= 1
			write(t, root, path, string(raw))
		}, path + " differs from its record"}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			damaged := t.TempDir()
			copyFile(t, at(root, projectCases), at(damaged, projectCases))
			for _, path := range projectInputs {
				copyFile(t, at(root, path), at(damaged, path))
			}
			tc.change(t, damaged)
			if got := tc.check(damaged); got == nil || !strings.Contains(got.Error(), tc.want) {
				t.Errorf("check = %v, want %q", got, tc.want)
			}
		})
	}
}

// FEAT-007-T05.1.AC3: the unchanged scorer accepts the data and reads every
// request. Without a plan each request is only a missing plan.
func TestUnchangedScorerAcceptsTheProjectSet(t *testing.T) {
	node, scorer, root := requireNode(t), publishedScorer(t), checkout(t)
	command := exec.CommandContext(t.Context(), node, scorer, "--data", at(root, projectData), "--check-data")
	if output, err := command.CombinedOutput(); err != nil {
		t.Errorf("--check-data: %v\n%s", err, output)
	}

	dir := t.TempDir()
	write(t, dir, "plans.jsonl", "")
	write(t, dir, "tool-log.jsonl", "")
	code, broken, printed := score(t, node, scorer, at(root, projectSet),
		outputs{plans: at(dir, "plans.jsonl"), tools: at(dir, "tool-log.jsonl")})
	want := map[string][]string{}
	for _, id := range projectIDs() {
		want[id] = []string{"MISSING_PLAN"}
	}
	if code != 1 || !maps.EqualFunc(broken, want, slices.Equal) {
		t.Errorf("code = %d, violations = %v, want %v:\n%s", code, broken, want, printed)
	}
}

// FEAT-007-T05.1.AC4: the command runs the set with a fake model, and its
// manifest identifies the inputs as cases.json does.
func TestCommandRunsTheProjectSet(t *testing.T) {
	root, out := checkout(t), filepath.Join(t.TempDir(), "out")
	model, hits := recorder(t, http.StatusOK, emptyProposal)
	got, forecastHits := runAgainst(t, executable, []string{
		"--data", at(root, projectData), "--requests", at(root, projectRequests),
		"--calendar", at(root, retainedCalendar), "--out", out,
	}, model)
	if got.code != 0 || forecastHits != 0 {
		t.Fatalf("code = %d with %d forecast requests, stderr = %q", got.code, forecastHits, got.stderr)
	}
	want := projectIDs()
	if int(hits.Load()) != 2*len(want) {
		t.Errorf("model requests = %d, want two for each of %d", hits.Load(), len(want))
	}
	var ids []string
	for _, request := range requireExport(t, out).Requests {
		ids = append(ids, request.RequestID)
	}
	if !slices.Equal(ids, want) {
		t.Errorf("manifest requests = %v, want %v", ids, want)
	}

	type input struct{ Role, Name, Version, SHA256 string }
	var manifest, inventory struct{ Inputs []input }
	if err := readJSON(at(out, "manifest.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	if err := readJSON(at(root, projectCases), &inventory); err != nil {
		t.Fatal(err)
	}
	// The manifest gives a version to the calendar and the scorer only.
	for i, recorded := range inventory.Inputs {
		if recorded.Role != "calendar" && recorded.Role != "scorer" {
			inventory.Inputs[i].Version = ""
		}
	}
	if !slices.Equal(manifest.Inputs, inventory.Inputs) {
		t.Errorf("manifest inputs = %+v, want %+v", manifest.Inputs, inventory.Inputs)
	}
}
