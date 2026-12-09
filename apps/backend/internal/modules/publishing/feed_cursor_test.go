package publishing

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

var feedPosition = FeedPosition{
	PublishedAt: time.Date(2026, 12, 9, 2, 0, 0, 123456000, time.UTC),
	PostID:      "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24",
}

func cursorOf(text string) string { return base64.RawURLEncoding.EncodeToString([]byte(text)) }

func TestFeedCursorRoundTrips(t *testing.T) {
	for name, position := range map[string]FeedPosition{
		"microsecond time": feedPosition,
		"whole second":     {PublishedAt: time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC), PostID: feedPosition.PostID},
		"earliest bound":   {PublishedAt: time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), PostID: feedPosition.PostID},
		"latest bound":     {PublishedAt: time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC), PostID: feedPosition.PostID},
	} {
		t.Run(name, func(t *testing.T) {
			raw := EncodeFeedCursor(position)
			if raw == "" || strings.ContainsAny(raw, "=+/") {
				t.Fatalf("cursor = %q, want a non-empty base64url value without padding", raw)
			}
			got, err := DecodeFeedCursor(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !got.PublishedAt.Equal(position.PublishedAt) || got.PostID != position.PostID {
				t.Fatalf("position = %+v, want %+v", got, position)
			}
		})
	}
}

// The same position always has the same cursor, and it names a position, not
// an offset.
func TestFeedCursorIsOpaqueAndStable(t *testing.T) {
	a, b := EncodeFeedCursor(feedPosition), EncodeFeedCursor(feedPosition)
	if a != b {
		t.Fatalf("cursors differ: %q and %q", a, b)
	}
	if strings.Contains(a, feedPosition.PostID) {
		t.Fatalf("cursor %q shows the post identifier in the clear", a)
	}
	other := feedPosition
	other.PostID = "6c8e0a24-4d6f-4b8c-8e2a-3f5b7d9f1b35"
	if EncodeFeedCursor(other) == a {
		t.Fatal("two positions share a cursor")
	}
}

// Only the text the encoder writes for a position is accepted, so an altered
// or hand-made cursor, and a cursor of another list, are rejected.
func TestFeedCursorRejectsWhatItDidNotIssue(t *testing.T) {
	valid := EncodeFeedCursor(feedPosition)
	exact := `{"l":"feed","t":"2026-12-09T02:00:00.123456Z","p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`
	if cursorOf(exact) != valid {
		t.Fatalf("test premise: the encoder writes %q, not the exact text", mustDecode(t, valid))
	}
	flipped := []byte(valid)
	flipped[len(flipped)/2] ^= 0x01
	for name, raw := range map[string]string{
		"empty":                 "",
		"not base64":            "!!!",
		"padded":                valid + "=",
		"standard alphabet":     strings.NewReplacer("-", "+", "_", "/").Replace(valid) + "/",
		"one byte flipped":      string(flipped),
		"truncated":             valid[:len(valid)-4],
		"not JSON":              cursorOf("hello"),
		"JSON array":            cursorOf(`[]`),
		"empty object":          cursorOf(`{}`),
		"another list":          cursorOf(`{"l":"comments","t":"2026-12-09T02:00:00.123456Z","p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`),
		"no list marker":        cursorOf(`{"t":"2026-12-09T02:00:00.123456Z","p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`),
		"keys reordered":        cursorOf(`{"t":"2026-12-09T02:00:00.123456Z","l":"feed","p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`),
		"spaces":                cursorOf(strings.ReplaceAll(exact, `","`, `", "`)),
		"unknown key":           cursorOf(strings.TrimSuffix(exact, "}") + `,"x":1}`),
		"trailing text":         cursorOf(exact + " "),
		"offset time":           cursorOf(`{"l":"feed","t":"2026-12-09T09:00:00.123456+07:00","p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`),
		"trailing zero digits":  cursorOf(`{"l":"feed","t":"2026-12-09T02:00:00.123456000Z","p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`),
		"nanosecond time":       cursorOf(`{"l":"feed","t":"2026-12-09T02:00:00.123456789Z","p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`),
		"time before 1970":      cursorOf(`{"l":"feed","t":"1969-12-31T23:59:59Z","p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`),
		"time after 9999":       cursorOf(`{"l":"feed","t":"10000-01-01T00:00:00Z","p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`),
		"not a time":            cursorOf(`{"l":"feed","t":"yesterday","p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`),
		"identifier not a UUID": cursorOf(`{"l":"feed","t":"2026-12-09T02:00:00.123456Z","p":"not-a-uuid"}`),
		"uppercase identifier":  cursorOf(`{"l":"feed","t":"2026-12-09T02:00:00.123456Z","p":"5B7D9F1A-3C5E-4A7B-9D1F-2E4A6C8E0A24"}`),
		"empty identifier":      cursorOf(`{"l":"feed","t":"2026-12-09T02:00:00.123456Z","p":""}`),
		"numeric time":          cursorOf(`{"l":"feed","t":1,"p":"5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"}`),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := DecodeFeedCursor(raw); !errors.Is(err, ErrInvalidFeedQuery) {
				t.Fatalf("DecodeFeedCursor(%q) = %+v, %v; want ErrInvalidFeedQuery", raw, got, err)
			}
		})
	}
}

func mustDecode(t *testing.T, raw string) string {
	t.Helper()
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		t.Fatal(err)
	}
	return string(decoded)
}
