package dataimport

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadJSON(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		valid       bool
	}{
		{"valid", "{\"value\": 1}", true},
		{"unknown field", "{\"unknown\": 1}", false},
		{"multiple documents", "{} {}", false},
		{"invalid syntax", "{", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "input.json")
			if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
				t.Fatal(err)
			}
			var value struct{ Value int }
			if err := ReadJSON(path, &value); (err == nil) != tc.valid {
				t.Fatalf("ReadJSON: %v", err)
			}
		})
	}
}

func TestDigestChangesWithContent(t *testing.T) {
	a, err := Digest("a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Digest("b")
	if err != nil || a == b {
		t.Fatal("expected a different digest")
	}
	if _, err := Digest(make(chan int)); err == nil {
		t.Fatal("expected serialization error")
	}
}
