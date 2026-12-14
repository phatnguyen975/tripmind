package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// spendingPlace is Dinh Độc Lập, where the spending journeys choose their
// priced options.
const spendingPlace = "p013"

// spendingReleases are the releases of the spending and Save journeys. Each one
// but the first changes a single fact of it.
var spendingReleases = map[string]string{
	"checked":         "hcm-r4",
	"repriced":        "hcm-r5",
	"unresolvedAddOn": "hcm-r6",
	"retiredAddOn":    "hcm-r7",
	"holidayClosed":   "hcm-r8",
}

// applySpendingRelease turns a loaded copy of hcm-r1 into one release of the
// spending and Save journeys. The holiday is the date on which "holidayClosed"
// closes the place.
func applySpendingRelease(r *dataimport.Checked, variant, holiday string) error {
	version, known := spendingReleases[variant]
	if !known {
		return fmt.Errorf("unknown release variant %q", variant)
	}
	const listed = int64(70_000)
	prices := map[string]int64{"p013-m1": listed, "p013-m2": 15_000, "p013-m3": 20_000, "p013-m4": 45_000}
	effects := map[string]string{"p013-m1": "covers_visit", "p013-m2": "add_on", "p013-m3": "add_on", "p013-m4": "unresolved"}
	// The first two add-ons are fixtures, so they are named as such.
	names := map[string]string{"p013-m2": "Thuyết minh tại điểm (giả lập)", "p013-m3": "Tham quan mở rộng (giả lập)"}

	switch variant {
	case "repriced":
		prices["p013-m1"] = 75_000
	case "unresolvedAddOn":
		effects["p013-m2"] = "unresolved"
	case "retiredAddOn":
		const retired = "p013-m2"
		r.Options = slices.DeleteFunc(r.Options, func(o dataimport.Option) bool { return o.ID == retired })
		kept := r.Prices.Options[:0]
		for _, review := range r.Prices.Options {
			if review.ItemID != retired {
				kept = append(kept, review)
			}
		}
		r.Prices.Options = kept
	case "holidayClosed":
		if holiday == "" {
			return errors.New("holidayClosed needs the holiday")
		}
		r.Holidays.Overrides = append(r.Holidays.Overrides, dataimport.HolidayHours{
			PlaceID: spendingPlace, Date: holiday, Periods: [][]string{},
			SourceURL: "https://example.test/journey-harness/holiday/" + spendingPlace, CheckedAt: "2026-11-24",
		})
	}

	r.Version = version
	for i := range r.Places {
		if r.Places[i].ID == spendingPlace {
			price := listed
			r.Places[i].Price = &price
		}
	}
	for i := range r.Prices.Defaults {
		if r.Prices.Defaults[i].PlaceID == spendingPlace {
			price := listed
			r.Prices.Defaults[i].Price = &price
		}
	}
	for i := range r.Options {
		if price, ok := prices[r.Options[i].ID]; ok {
			r.Options[i].Price = &price
		}
		if name, ok := names[r.Options[i].ID]; ok {
			r.Options[i].Name, r.Options[i].Kind = name, "service"
		}
	}
	for i := range r.Prices.Options {
		if effect, ok := effects[r.Prices.Options[i].ItemID]; ok {
			r.Prices.Options[i].Effect = effect
		}
	}
	return nil
}

// handleSpendingRelease activates one release of the spending and Save
// journeys. POST /places/restore-hcm-r1 undoes it.
func (c *agentControl) handleSpendingRelease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Variant string `json:"variant"`
		Holiday string `json:"holiday"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	version, known := spendingReleases[req.Variant]
	if !known {
		http.Error(w, "unknown release variant", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	err := activateCopyOfHcmR1(ctx, c.pool, c.dsn, version, allFreePlaces, func(release *dataimport.Checked) error {
		return applySpendingRelease(release, req.Variant, req.Holiday)
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
