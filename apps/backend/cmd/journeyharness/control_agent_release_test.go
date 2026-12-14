package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// spendingFacts states what a release says about the journeys' place: its
// listed and default visit price, each option with its price and effect, and
// its holiday hours.
func spendingFacts(r dataimport.Checked) string {
	facts := []string{r.Version}
	for _, place := range r.Places {
		if place.ID == "p013" {
			facts = append(facts, fmt.Sprintf("listed=%d", *place.Price))
		}
	}
	for _, visit := range r.Prices.Defaults {
		if visit.PlaceID == "p013" {
			facts = append(facts, fmt.Sprintf("default=%d", *visit.Price))
		}
	}
	effects := map[string]string{}
	for _, review := range r.Prices.Options {
		effects[review.ItemID] = review.Effect
	}
	for _, option := range r.Options {
		if option.PlaceID == "p013" {
			facts = append(facts, fmt.Sprintf("%s=%d/%s", option.ID, *option.Price, effects[option.ID]))
		}
	}
	for _, hours := range r.Holidays.Overrides {
		facts = append(facts, fmt.Sprintf("%s@%s=%d", hours.PlaceID, hours.Date, len(hours.Periods)))
	}
	if len(effects) != len(r.Options) {
		facts = append(facts, "unreviewed options")
	}
	return strings.Join(facts, " ")
}

func TestSpendingReleasesHoldTheFactsOfTheJourneys(t *testing.T) {
	// The harness runs from the backend module, two levels above this package.
	t.Chdir(filepath.Join("..", ".."))
	const (
		visit = " listed=70000 default=70000 p013-m1=70000/covers_visit"
		m2    = " p013-m2=15000/add_on"
		rest  = " p013-m3=20000/add_on p013-m4=45000/unresolved"
	)
	for variant, want := range map[string]string{
		"checked":         "hcm-r4" + visit + m2 + rest,
		"repriced":        "hcm-r5 listed=70000 default=70000 p013-m1=75000/covers_visit" + m2 + rest,
		"unresolvedAddOn": "hcm-r6" + visit + " p013-m2=15000/unresolved" + rest,
		"retiredAddOn":    "hcm-r7" + visit + rest,
		"holidayClosed":   "hcm-r8" + visit + m2 + rest + " p013@2027-01-01=0",
	} {
		release, err := loadHcmR1(allFreePlaces)
		if err != nil {
			t.Fatal(err)
		}
		if err := applySpendingRelease(&release, variant, "2027-01-01"); err != nil {
			t.Fatalf("%s: %v", variant, err)
		}
		if got := spendingFacts(release); got != want {
			t.Errorf("%s:\n got %s\nwant %s", variant, got, want)
		}
	}

	release, err := loadHcmR1(allFreePlaces)
	if err != nil {
		t.Fatal(err)
	}
	if err := applySpendingRelease(&release, "holidayClosed", ""); err == nil {
		t.Error("a closure without its holiday is accepted")
	}
	if err := applySpendingRelease(&release, "cheaper", ""); err == nil {
		t.Error("an unknown release is accepted")
	}
}
