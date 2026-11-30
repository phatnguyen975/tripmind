package main

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestImporterArgsCheckedRelease(t *testing.T) {
	root := t.TempDir()
	calendar := filepath.Join("data", "holidays.json")
	got := importerArgs(root, []string{"seed", "-version=hcm-r1", "-local-preview", "-calendar", calendar})
	want := []string{
		"run", "./cmd/dataimport", "seed", "-version", "hcm-r1", "-local-preview",
		"-calendar", filepath.Join(root, calendar),
		"-root", filepath.Join(root, "data", "checked-data"),
		"-images", filepath.Join(root, ".agenix", "images"),
		"-review", filepath.Join(root, ".agenix", "data-inputs", "hcm-r1"),
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestImporterArgsCalendarOnly(t *testing.T) {
	root := t.TempDir()
	absolute := filepath.Join(t.TempDir(), "holidays.json")
	got := importerArgs(root, []string{"seed-calendars", "-calendar=holidays.json", "-calendar", absolute})
	want := []string{
		"run", "./cmd/dataimport", "seed-calendars",
		"-calendar", filepath.Join(root, "holidays.json"), "-calendar", absolute,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
