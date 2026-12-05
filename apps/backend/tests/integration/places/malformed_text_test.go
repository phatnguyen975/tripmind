//go:build integration

package placesintegration

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// captureServerErrors routes the default logger into a buffer for the test and
// returns it, so a test can assert that no server error was logged.
func captureServerErrors(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelError})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logged
}

// TestSearchRejectsTextPostgreSQLCannotStore covers T02.9-A and T02.9-C: a NUL
// byte or invalid UTF-8 in any free-text parameter is a client error, not a
// failed database statement.
func TestSearchRejectsTextPostgreSQLCannotStore(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()
	logged := captureServerErrors(t)

	for query, want := range map[string]string{
		"q=%00":              "q:invalidFormat",
		"q=a%00b":            "q:invalidFormat",
		"q=%FF":              "q:invalidFormat",
		"q=%E1%BA":           "q:invalidFormat",
		"q=ben%FFthanh":      "q:invalidFormat",
		"q=%00&type=museum":  "q:invalidFormat",
		"type=%00":           "type:invalidFormat",
		"type=%FF":           "type:invalidFormat",
		"district=%00":       "district:invalidFormat",
		"district=%FF":       "district:invalidFormat",
		"cursor=%00":         "cursor:invalidFormat",
		"cursor=%FF":         "cursor:invalidFormat",
		"q=%00&limit=99":     "limit:outOfRange,q:invalidFormat",
		"q=%FF&weekday=funy": "q:invalidFormat,weekday:unknownValue",
	} {
		if got := store.expectProblem(query, 400, "invalid-place-query"); got != want {
			t.Fatalf("GET /places?%s: rejected = %q, want %q", query, got, want)
		}
	}
	if strings.Contains(logged.String(), "places request failed") {
		t.Fatalf("a client error was logged as a server error: %s", logged.String())
	}
}

// TestSearchStillAcceptsValidKeywordText covers T02.9-B on PostgreSQL: valid
// but unusual text reaches the database and answers as before.
func TestSearchStillAcceptsValidKeywordText(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()
	logged := captureServerErrors(t)

	for _, query := range []string{
		"q=" + strings.Repeat("%C4%90", 100), // 100 × Đ
		"q=D%CC%A3%C4%83n",                   // decomposed Vietnamese
		"q=%EF%BF%BD",                        // U+FFFD, valid text
		"q=%F0%9F%8D%9C",                     // astral code point
		"q=a%01b",                            // control character other than NUL
		"q=!!!",                              // no searchable tokens
		"q=%20%20%20&type=museum",            // blank keyword browses
	} {
		store.page(query) // fails the test unless the answer is 200 with no-cache
	}
	if empty := store.page("q=!!!"); len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("a keyword without tokens returned %d items", len(empty.Items))
	}
	if strings.Contains(logged.String(), "places request failed") {
		t.Fatalf("a valid keyword was logged as a server error: %s", logged.String())
	}
}
