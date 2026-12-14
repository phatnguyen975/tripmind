package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// reviewedEffects are the visit-price effects the synthetic review gives.
func reviewedEffects(t *testing.T, freePlaces int) map[string]string {
	t.Helper()
	dir := t.TempDir()
	if err := writeSyntheticReviewFiles(filepath.Join("..", "..", "..", "..", "data", "checked-data"), "hcm-r1", dir, freePlaces); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "price-evidence.json"))
	if err != nil {
		t.Fatal(err)
	}
	var review struct {
		Options []struct {
			Item   string `json:"item_id"`
			Effect string `json:"visit_price_effect"`
		} `json:"options"`
	}
	if err := json.Unmarshal(raw, &review); err != nil {
		t.Fatal(err)
	}
	effects := map[string]string{}
	for _, option := range review.Options {
		effects[option.Item] = option.Effect
	}
	return effects
}

func TestSyntheticReviewChecksFreeEntryOptionsOfFreePlaces(t *testing.T) {
	effects := reviewedEffects(t, allFreePlaces)
	// p014 is free to enter and lists a zero-priced option.
	if effects["p014-m1"] != "covers_visit" {
		t.Errorf("p014-m1 = %q, want covers_visit", effects["p014-m1"])
	}
	// Motorbike parking at p014 is the one checked add-on, which a journey
	// takes a quantity of.
	if effects["p014-m2"] != "add_on" {
		t.Errorf("p014-m2 = %q, want add_on", effects["p014-m2"])
	}
	// A zero-priced option at a ticketed place, and other priced ones, prove
	// nothing.
	for _, item := range []string{"p001-m3", "p001-m1", "p015-m2"} {
		if effects[item] != "unresolved" {
			t.Errorf("%s = %q, want unresolved", item, effects[item])
		}
	}
}

func TestShortfallReviewChecksOnlySevenFreePlaces(t *testing.T) {
	covered := map[string]bool{}
	for item, effect := range reviewedEffects(t, shortfallFreePlaces) {
		if effect == "covers_visit" {
			place, _, _ := strings.Cut(item, "-")
			covered[place] = true
		}
	}
	got := slices.Sorted(maps.Keys(covered))
	// Agent Mode proposes at least eight places when as many are eligible.
	if want := []string{"p005", "p008", "p009", "p010", "p014", "p015", "p016"}; !slices.Equal(got, want) {
		t.Errorf("covered places = %v, want %v", got, want)
	}
}
