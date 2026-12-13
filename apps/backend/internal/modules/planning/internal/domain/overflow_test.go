package domain_test

import (
	"reflect"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// T05.5-AC-03: every selected option whose amount cannot be represented is
// named, so a draft write can refuse it.
func TestSpendingNamesTheOptionsThatOverflow(t *testing.T) {
	const half = domain.Vnd(1) << 52
	facts := domain.ReleaseFacts{
		Places: map[domain.PlaceID]domain.PlaceFacts{"p": {DefaultVisitChargeVnd: ptr(0)}},
		Options: map[domain.OptionID]domain.OptionFacts{
			"cover":      {PlaceID: "p", Effect: domain.VisitEffectCoversVisit},
			"big-cover":  {PlaceID: "p", PriceVnd: half, Effect: domain.VisitEffectCoversVisit},
			"big":        {PlaceID: "p", PriceVnd: half, Effect: domain.VisitEffectAddOn},
			"elsewhere":  {PlaceID: "q", PriceVnd: half, Effect: domain.VisitEffectAddOn},
			"unresolved": {PlaceID: "p", PriceVnd: 10},
		},
	}
	stop := func(id domain.StopID, units map[domain.OptionID]domain.Quantity, options ...domain.OptionID) domain.Stop {
		return domain.Stop{ID: id, PlaceID: "p",
			Selections: map[domain.ParticipantID][]domain.OptionID{"minh": options},
			Quantities: map[domain.ParticipantID]map[domain.OptionID]domain.Quantity{"minh": units}}
	}
	named := func(stop domain.StopID, option domain.OptionID) []domain.Overflow {
		return []domain.Overflow{{StopID: stop, ParticipantID: "minh", OptionID: option}}
	}
	for name, tc := range map[string]struct {
		stops []domain.Stop
		want  []domain.Overflow
	}{
		"a product above the limit": {[]domain.Stop{stop("s1", map[domain.OptionID]domain.Quantity{"big": 3}, "cover", "big")}, named("s1", "big")},
		"a sum across stops above the limit": {[]domain.Stop{
			stop("s1", nil, "cover", "big"), stop("s2", nil, "cover", "big"),
		}, named("s2", "big")},
		"a product of another place's option": {[]domain.Stop{stop("s1", map[domain.OptionID]domain.Quantity{"elsewhere": 2}, "cover", "elsewhere")}, named("s1", "elsewhere")},
		"a covering option stored in units":   {[]domain.Stop{stop("s1", map[domain.OptionID]domain.Quantity{"big-cover": 2}, "big-cover")}, named("s1", "big-cover")},
		"amounts within the limit":            {[]domain.Stop{stop("s1", nil, "cover", "big")}, nil},
		"costs that are only unresolved":      {[]domain.Stop{stop("s1", map[domain.OptionID]domain.Quantity{"cover": 0}, "cover", "unresolved")}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			res := domain.CalculateSpending(domain.SpendingInput{
				Mode: domain.AgentMode, Participants: []domain.ParticipantID{"minh"}, Stops: tc.stops, Facts: facts,
			})
			if !reflect.DeepEqual(res.Overflows, tc.want) {
				t.Errorf("overflows = %+v, want %+v", res.Overflows, tc.want)
			}
		})
	}
}
