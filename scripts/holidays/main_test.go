package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const success = `{"meta":{"code":200},"response":{"holidays":[
  {"name":"Later Holiday","country":{"id":"vn"},"date":{"iso":"2028-09-02"}},
  {"name":" New Year's Day ","country":{"id":"vn"},"date":{"iso":"2028-01-01"}},
  {"name":"New Year's Day","country":{"id":"VN"},"date":{"iso":"2028-01-01"}},
  {"name":"Another Name","country":{"id":"vn"},"date":{"iso":"2028-01-01"}}
]}}`

func TestRun(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, ".env")
	if err := os.WriteFile(key, []byte("\uFEFFCALENDARIFIC_API_KEY=fake+key\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != "GET" || q.Get("country") != "VN" || q.Get("year") != "2028" || q.Get("type") != "national" || q.Get("api_key") != "fake+key" {
			t.Error("unexpected Calendarific request")
		}
		_, _ = fmt.Fprint(w, success)
	}))
	defer server.Close()
	out := filepath.Join(dir, "drafts with spaces")
	args := []string{"fetch", "-year", "2028", "-revision", "2", "-key-file", key, "-output-dir", out}
	var printed bytes.Buffer
	now := time.Date(2027, 12, 10, 0, 0, 0, 0, time.UTC)
	if err := run(args, server.Client(), server.URL, now, &printed); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(out, "holidays-VN-2028-r2.json")
	if strings.TrimSpace(printed.String()) != path {
		t.Fatalf("unexpected output path: %s", &printed)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var draft calendar
	if err := json.Unmarshal(body, &draft); err != nil {
		t.Fatal(err)
	}
	if draft.SchemaVersion != 1 || draft.Dataset != "public-holidays" || draft.Country != "VN" ||
		draft.Year != 2028 || draft.Revision != 2 || draft.Version != "VN-2028-r2" || draft.Status != "draft" ||
		draft.Coverage != nil || len(draft.Sources) != 1 || draft.Sources[0].RetrievedOn != "2027-12-10" {
		t.Fatalf("unexpected draft metadata: %+v", draft)
	}
	if len(draft.Holidays) != 2 || draft.Holidays[0].Date != "2028-01-01" ||
		strings.Join(draft.Holidays[0].Names, ",") != "Another Name,New Year's Day" || draft.Holidays[1].Date != "2028-09-02" ||
		bytes.Contains(body, []byte("fake+key")) {
		t.Fatalf("unexpected draft content: %s", body)
	}
	if err := run(args, nil, server.URL, now, &printed); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected existing draft error, got %v", err)
	}
	if err := writeJSON(path, calendar{}); err == nil {
		t.Fatal("exclusive write should reject an existing path")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(body, after) {
		t.Fatal("existing draft changed")
	}
}

func TestInvalidArgumentsAndKeys(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"-year", "999", "-revision", "1"},
		{"-year", "10000", "-revision", "1"},
		{"-year", "2028", "-revision", "0"},
		{"-year", "2028", "-revision", "-1"},
		{"-year", "2028", "-revision", "1", "extra"},
		{"-year", "2028", "-revision", "1", "-output-dir", ""},
	} {
		if err := fetch(args, nil, "", time.Time{}, &bytes.Buffer{}); err == nil {
			t.Errorf("accepted invalid arguments %v", args)
		}
	}
	path := filepath.Join(t.TempDir(), ".env")
	if _, err := readKey(path); err == nil {
		t.Fatal("accepted missing key file")
	}
	for _, body := range []string{"", "OTHER=abc", "CALENDARIFIC_API_KEY=", "CALENDARIFIC_API_KEY=\"quoted\"", "CALENDARIFIC_API_KEY=first\nOTHER=extra"} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := readKey(path); err == nil {
			t.Errorf("accepted invalid key file %q", body)
		}
	}
}

func TestFetchRejectsBadResponses(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"unauthorized", 401, "secret-key"},
		{"quota", 429, ""},
		{"server failure", 503, ""},
		{"bad JSON", 200, "invalid"},
		{"trailing JSON", 200, success + "{}"},
		{"missing holidays", 200, `{"meta":{"code":200},"response":{}}`},
		{"empty holidays", 200, `{"meta":{"code":200},"response":{"holidays":[]}}`},
		{"provider error", 200, strings.Replace(success, "200", "429", 1)},
		{"wrong country", 200, strings.Replace(success, "vn", "us", 1)},
		{"wrong year", 200, strings.Replace(success, "2028", "2029", 1)},
		{"invalid date", 200, strings.Replace(success, "09-02", "02-30", 1)},
		{"missing name", 200, strings.Replace(success, "Later Holiday", " ", 1)},
		{"oversized", 200, strings.Repeat("x", (2<<20)+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			_, err := fetchHolidays(server.Client(), server.URL, "secret-key", 2028)
			if err == nil || strings.Contains(err.Error(), "secret-key") {
				t.Fatalf("expected an error without credentials, got %v", err)
			}
		})
	}
}

func TestTransportErrorDoesNotLeakKey(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	_, err := fetchHolidays(server.Client(), server.URL, "secret-key", 2028)
	if err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("expected sanitized transport error, got %v", err)
	}
}

func TestVerifyCommand(t *testing.T) {
	dir := t.TempDir()
	args := []string{"verify", "-input", "testdata/official.json", "-output-dir", dir}
	var out bytes.Buffer
	if err := run(args, nil, "", time.Time{}, &out); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "holidays-VN-2028-r1.json")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != path || !bytes.Contains(body, []byte(`"status": "verified"`)) {
		t.Fatalf("unexpected output: %s, %s", &out, body)
	}
	if _, err := verifyCalendar(body); err != nil {
		t.Fatal(err)
	}
	input, err := os.ReadFile("testdata/official.json")
	if err != nil {
		t.Fatal(err)
	}
	var want, got calendar
	if err := json.Unmarshal(input, &want); err != nil {
		t.Fatal(err)
	}
	want.Status = "verified"
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("verify changed operator-supplied calendar fields")
	}
	if err := run(args, nil, "", time.Time{}, &out); err == nil {
		t.Fatal("overwrote an existing release")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(body, after) {
		t.Fatal("existing release changed")
	}
}

func TestVerifyRejectsInvalidCalendar(t *testing.T) {
	raw, err := os.ReadFile("testdata/official.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, old, replacement string }{
		{"malformed", "{", ""},
		{"trailing JSON", `"draft",`, `"draft",}`},
		{"unknown field", `"status":`, `"extra": true, "status":`},
		{"unknown status", "draft", "published"},
		{"duplicate status", `"status": "draft"`, `"status": "draft", "status": "verified"`},
		{"wrong schema", `"schema_version": 1`, `"schema_version": 2`},
		{"wrong country", `"country": "VN"`, `"country": "FR"`},
		{"wrong version", "VN-2028-r1", "VN-2028-r2"},
		{"provider source", "official-announcement", "calendarific"},
		{"credential in URL", "example.org/fixture", "example.org/fixture?api_key=secret"},
		{"userinfo in URL", "example.org/fixture", "user@example.org/fixture"},
		{"invalid calendar date", "2028-01-02", "2028-02-30"},
		{"reversed bounds", `"start_date": "2028-01-01"`, `"start_date": "2028-01-03"`},
		{"cross-year coverage", "2028-01-02", "2029-01-02"},
		{"out of coverage", `"date": "2028-01-01"`, `"date": "2028-01-03"`},
		{"blank name", "New Year's Day", " "},
		{"untrimmed name", "New Year's Day", " New Year's Day"},
		{"empty names", `["New Year's Day"]`, "[]"},
		{"duplicate name", `["New Year's Day"]`, `["New Year's Day", "New Year's Day"]`},
		{"duplicate day", `"holidays": [`, `"holidays": [{"date":"2028-01-01","names":["Another name"]},`},
		{"unsorted", `"holidays": [`, `"holidays": [{"date":"2028-01-02","names":["Another name"]},`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := strings.Replace(string(raw), tc.old, tc.replacement, 1)
			if input == string(raw) {
				t.Fatal("fixture mutation did not apply")
			}
			if _, err := verifyCalendar([]byte(input)); err == nil {
				t.Fatal("accepted invalid input")
			}
		})
	}
	draft, err := os.ReadFile("testdata/calendarific.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyCalendar(draft); err == nil {
		t.Fatal("accepted unreviewed Calendarific draft")
	}
}

func TestCommandErrorsAndHelp(t *testing.T) {
	out := &bytes.Buffer{}
	for _, args := range [][]string{
		{},
		{"invalid"},
		{"verify"},
		{"verify", "-input", "missing.json"},
		{"verify", "-input", "testdata/calendarific.json"},
		{"verify", "-invalid"},
		{"fetch", "-invalid"},
	} {
		if err := run(args, nil, "", time.Time{}, out); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	if err := run([]string{"-help"}, nil, "", time.Time{}, out); err != nil || !strings.Contains(out.String(), "fetch|verify") {
		t.Fatalf("help missing: %v, %s", err, out)
	}
}

func TestCommandExitStatus(t *testing.T) {
	var out, diagnostics bytes.Buffer
	if code := command([]string{"invalid"}, &out, &diagnostics); code != 1 || !strings.Contains(diagnostics.String(), "unknown command") {
		t.Fatalf("unexpected failure status %d, diagnostics %q", code, &diagnostics)
	}
	if code := command([]string{"-help"}, &out, &diagnostics); code != 0 {
		t.Fatalf("help exited with %d", code)
	}
}

func TestFetchLocalFailures(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for _, args := range [][]string{
		{"fetch", "-year", "2028", "-revision", "1", "-output-dir", filepath.Join(file, "child")},
		{"fetch", "-year", "2028", "-revision", "1", "-output-dir", dir, "-key-file", filepath.Join(dir, "missing")},
	} {
		if err := run(args, &http.Client{}, "", time.Time{}, &out); err == nil {
			t.Fatalf("accepted invalid paths: %v", args)
		}
	}
	if err := writeJSON(filepath.Join(file, "child", "holiday.json"), calendar{}); err == nil {
		t.Fatal("created output under a regular file")
	}
	if _, err := fetchHolidays(nil, "://invalid", "", 2028); err == nil {
		t.Fatal("accepted an invalid endpoint")
	}
}

func TestFetchFailureLeavesNoDraft(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(keyFile, []byte("CALENDARIFIC_API_KEY=fake"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	args := []string{"fetch", "-year", "2028", "-revision", "1", "-key-file", keyFile, "-output-dir", dir}
	if err := run(args, server.Client(), server.URL, time.Time{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("expected quota error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "holidays-VN-2028-r1.json")); !os.IsNotExist(err) {
		t.Fatalf("expected no draft, stat returned %v", err)
	}
}
