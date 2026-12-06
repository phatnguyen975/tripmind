package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	windowSetting  = "GROUP_INVITATION_ATTEMPT_WINDOW_MINUTES"
	previewSetting = "GROUP_INVITATION_PREVIEW_MAX_ATTEMPTS"
	joinSetting    = "GROUP_INVITATION_JOIN_MAX_ATTEMPTS"
)

// presentSettings answers like Environment: a name in values is set, even to
// the empty string, and any other name is unset.
func presentSettings(values map[string]string) Settings {
	return func(name string) string {
		if probed, ok := strings.CutPrefix(name, setProbe); ok {
			if _, set := values[probed]; set {
				return setAnswer
			}
			return ""
		}
		return values[name]
	}
}

// TestGroupInvitationAttemptsDefaults covers T04.4-AC-01.
func TestGroupInvitationAttemptsDefaults(t *testing.T) {
	got, err := presentSettings(nil).GroupInvitationAttempts()
	want := GroupInvitationAttempts{Window: 15 * time.Minute, PreviewMax: 30, JoinMax: 10}
	if err != nil || got != want {
		t.Fatalf("GroupInvitationAttempts() = (%+v, %v), want %+v", got, err, want)
	}
	// A settings source that cannot tell unset from empty reads "" as unset.
	plain := Settings(func(string) string { return "" })
	if got, err := plain.GroupInvitationAttempts(); err != nil || got != want {
		t.Fatalf("plain settings: GroupInvitationAttempts() = (%+v, %v), want the defaults", got, err)
	}
}

// TestGroupInvitationAttemptsAcceptsTheBounds covers T04.4-AC-01.
func TestGroupInvitationAttemptsAcceptsTheBounds(t *testing.T) {
	for _, test := range []struct {
		window, preview, join string
		want                  GroupInvitationAttempts
	}{
		{"1", "1", "1", GroupInvitationAttempts{Window: time.Minute, PreviewMax: 1, JoinMax: 1}},
		{"1440", "10000", "10000", GroupInvitationAttempts{Window: 24 * time.Hour, PreviewMax: 10000, JoinMax: 10000}},
		{"15", "3", "2", GroupInvitationAttempts{Window: 15 * time.Minute, PreviewMax: 3, JoinMax: 2}},
	} {
		got, err := presentSettings(map[string]string{windowSetting: test.window, previewSetting: test.preview, joinSetting: test.join}).GroupInvitationAttempts()
		if err != nil || got != test.want {
			t.Errorf("%+v: got (%+v, %v), want %+v", test, got, err, test.want)
		}
	}
	// Each setting may be set alone; the others keep their defaults.
	got, err := presentSettings(map[string]string{joinSetting: "5"}).GroupInvitationAttempts()
	if err != nil || got != (GroupInvitationAttempts{Window: 15 * time.Minute, PreviewMax: 30, JoinMax: 5}) {
		t.Fatalf("join only: got (%+v, %v)", got, err)
	}
}

// TestGroupInvitationAttemptsRejectsInvalidValues covers T04.4-AC-01.
func TestGroupInvitationAttemptsRejectsInvalidValues(t *testing.T) {
	for _, name := range []string{windowSetting, previewSetting, joinSetting} {
		for _, value := range []string{"0", "-1", "1441", "10001", "1.5", "abc", "", " 5", "5 ", "+5", "1e2", "99999999999999999999"} {
			if (name != windowSetting) && (value == "1441") {
				continue // 1441 is in range for the attempt limits
			}
			got, err := presentSettings(map[string]string{name: value}).GroupInvitationAttempts()
			if err == nil || !strings.Contains(err.Error(), name) || got != (GroupInvitationAttempts{}) {
				t.Errorf("%s=%q: got (%+v, %v), want an error naming the setting", name, value, got, err)
			}
			if err != nil && value != "" && strings.Contains(err.Error(), value) && value != "0" && value != "1" {
				t.Errorf("%s=%q: the error repeats the value: %v", name, value, err)
			}
		}
	}
}

func TestSettingsIsSetSeesAnEmptyValueInTheEnvironment(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("TRIPMIND_TEST_FROM_FILE=\nTRIPMIND_TEST_FILE_VALUE=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRIPMIND_TEST_EMPTY", "")
	get, err := Environment()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"TRIPMIND_TEST_EMPTY": true, "TRIPMIND_TEST_FROM_FILE": true, "TRIPMIND_TEST_FILE_VALUE": true, "TRIPMIND_TEST_MISSING": false,
	} {
		if got := get.IsSet(name); got != want {
			t.Errorf("IsSet(%q) = %v, want %v", name, got, want)
		}
	}
	if get("TRIPMIND_TEST_EMPTY") != "" || get("TRIPMIND_TEST_FILE_VALUE") != "x" {
		t.Fatal("lookups changed")
	}
	t.Setenv(windowSetting, "")
	if _, err := get.GroupInvitationAttempts(); err == nil || !strings.Contains(err.Error(), windowSetting) {
		t.Fatalf("an empty setting in the process environment: err = %v, want an error naming %s", err, windowSetting)
	}
}

// TestInvitationAttemptSettingsAreDocumented covers T04.4-AC-01.
func TestInvitationAttemptSettingsAreDocumented(t *testing.T) {
	read := func(file string) string {
		raw, err := os.ReadFile(filepath.Join("..", "..", file))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	example := read(".env.example")
	for _, want := range []string{windowSetting + "=15", previewSetting + "=30", joinSetting + "=10"} {
		if !strings.Contains(example, want) {
			t.Errorf(".env.example does not list %q", want)
		}
	}
	readme := read("README.md")
	for _, want := range []string{windowSetting, previewSetting, joinSetting, "15 minutes, 30 previews and 10 joins"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README.md does not mention %q", want)
		}
	}
}
