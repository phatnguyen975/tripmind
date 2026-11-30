package main

import (
	"io"
	"strings"
	"testing"
)

func TestRejectIncompleteCommands(t *testing.T) {
	for _, tt := range []struct {
		args    []string
		message string
	}{
		{nil, "choose"},
		{[]string{"unexpected"}, "unknown"},
		{[]string{"validate", "-version", "hcm-r1"}, "provide -root"},
		{[]string{"seed-calendars"}, "at least one -calendar"},
		{[]string{"validate", "-local-preview"}, "local-preview applies only"},
		{[]string{"seed", "extra"}, "unexpected positional"},
	} {
		err := run(t.Context(), tt.args, io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), tt.message) {
			t.Fatalf("%v: %v", tt.args, err)
		}
	}
}
