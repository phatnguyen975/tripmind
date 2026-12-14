package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// hcmR9Digest is the content digest of hcm-r9 without images, recorded in
// data/release-inputs/hcm-r9/QUALIFICATION.md.
const hcmR9Digest = "3ae595063faf4a641c534979484efa4c085f0ec4539534e1c0bff0fb22cbec40"

// inBackend runs the test from the backend module, two levels above this
// package, where the harness runs.
func inBackend(t *testing.T) {
	t.Helper()
	t.Chdir(filepath.Join("..", ".."))
}

func mustLoadHcmR9(t *testing.T) dataimport.Checked {
	t.Helper()
	release, err := loadHcmR9()
	if err != nil {
		t.Fatal(err)
	}
	return release
}

func TestHcmR9IsTheTrackedQualifiedRelease(t *testing.T) {
	inBackend(t)
	release := mustLoadHcmR9(t)
	digest, err := releaseDigest(release)
	if err != nil || release.Version != hcmR9 || digest != hcmR9Digest {
		t.Errorf("loaded %s with digest %s, %v; want hcm-r9 with %s", release.Version, digest, err, hcmR9Digest)
	}
	// The product's tool gateway counts 77 eligible places in hcm-r9.
	if got := len(eligiblePlaceIDs(release)); got != 77 {
		t.Errorf("%d eligible places, want 77", got)
	}
}

func TestShortfallReleaseKeepsSevenEligiblePlaces(t *testing.T) {
	inBackend(t)
	release := mustLoadHcmR9(t)
	eligible := eligiblePlaceIDs(release)
	if len(eligible) < 8 {
		t.Fatalf("hcm-r9 has %d eligible places, too few to leave seven", len(eligible))
	}
	places, options := len(release.Places), len(release.Options)

	if err := keepEligible(&release, 7); err != nil {
		t.Fatal(err)
	}
	if got := eligiblePlaceIDs(release); !slices.Equal(got, eligible[:7]) {
		t.Errorf("eligible places %v, want %v", got, eligible[:7])
	}
	if len(release.Places) != places || len(release.Options) != options || len(release.Prices.Options) != options {
		t.Error("the shortfall release dropped places or options")
	}
	if err := keepEligible(&release, 8); err == nil {
		t.Error("a release with seven eligible places can keep eight")
	}
}

func optionByID(r dataimport.Checked, id string) (dataimport.Option, bool) {
	i := slices.IndexFunc(r.Options, func(o dataimport.Option) bool { return o.ID == id })
	if i < 0 {
		return dataimport.Option{}, false
	}
	return r.Options[i], true
}

// pricedOption is the option of the release, which must be priced.
func pricedOption(t *testing.T, r dataimport.Checked, id string) dataimport.Option {
	t.Helper()
	option, ok := optionByID(r, id)
	if !ok || option.Price == nil {
		t.Fatalf("%s has no priced option %s", r.Version, id)
	}
	return option
}

func TestSelectedOptionReleasesChangeOnlyThatOption(t *testing.T) {
	inBackend(t)
	original := mustLoadHcmR9(t)
	const chosen, other = "p001-m1", "p001-m2"
	chosenBefore := pricedOption(t, original, chosen)
	otherBefore := pricedOption(t, original, other)

	repriced := mustLoadHcmR9(t)
	if err := repriceOption(&repriced, chosen, 5_000); err != nil {
		t.Fatal(err)
	}
	chosenAfter := pricedOption(t, repriced, chosen)
	otherAfter := pricedOption(t, repriced, other)
	if *chosenAfter.Price != *chosenBefore.Price+5_000 || *otherAfter.Price != *otherBefore.Price {
		t.Errorf("repriced %d -> %d, other %d -> %d", *chosenBefore.Price, *chosenAfter.Price, *otherBefore.Price, *otherAfter.Price)
	}

	retired := mustLoadHcmR9(t)
	if err := retireOption(&retired, chosen); err != nil {
		t.Fatal(err)
	}
	if _, kept := optionByID(retired, chosen); kept || len(retired.Options) != len(original.Options)-1 ||
		len(retired.Prices.Options) != len(original.Prices.Options)-1 {
		t.Error("the option was not retired from the options and their review")
	}
	if _, kept := optionByID(retired, other); !kept {
		t.Error("another option was retired")
	}

	if repriceOption(&repriced, "p999-m9", 5_000) == nil || retireOption(&retired, "p999-m9") == nil {
		t.Error("an unknown option is accepted")
	}
}

func TestFirstSelectedOptionReadsTheDraft(t *testing.T) {
	for name, draft := range map[string]string{
		"options": `{"v":2,"itinerary":[{"date":"2027-01-04","stops":[` +
			`{"stopId":"s1","placeId":"p001","startMinute":540,"endMinute":600,"selections":[]},` +
			`{"stopId":"s2","placeId":"p013","startMinute":660,"endMinute":720,"selections":[` +
			`{"participantId":"a","options":[{"optionId":"p013-m2","quantity":1},{"optionId":"p013-m1","quantity":1}]}]}]}]}`,
		"option IDs": `{"v":1,"itinerary":[{"date":"2027-01-04","stops":[` +
			`{"stopId":"s2","placeId":"p013","startMinute":660,"endMinute":720,"selections":[` +
			`{"participantId":"a","optionIds":["p013-m2"]}]}]}]}`,
	} {
		if got, err := firstSelectedOption([]byte(draft)); err != nil || got != "p013-m2" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if _, err := firstSelectedOption([]byte(`{"v":2,"itinerary":[]}`)); err == nil {
		t.Error("a draft without a selection names an option")
	}
}

func TestDerivedVersionsArePublishableAndDistinct(t *testing.T) {
	pattern := regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*-r[1-9][0-9]*$`)
	seen := map[string]bool{hcmR9: true, "hcm-r10": true}
	for _, version := range spendingReleases {
		seen[version] = true
	}
	for _, version := range []string{
		derivedVersion("shortfall", ""), derivedVersion("repriced", "p013-m2"),
		derivedVersion("retired", "p013-m2"), derivedVersion("retired", "p001-m1"),
	} {
		if !pattern.MatchString(version) || seen[version] {
			t.Errorf("version %q is not publishable or not distinct", version)
		}
		seen[version] = true
	}
}
