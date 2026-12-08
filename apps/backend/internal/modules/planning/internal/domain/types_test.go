package domain_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// elemName is the named type behind pointers, slices and maps (its element).
func elemName(t reflect.Type) string {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		t = t.Elem()
	}
	return t.Name()
}

// T01.4-AC-01: amounts are Vnd and each identifier has its own named type.
func TestScheduleRuleFieldsUseDomainTypes(t *testing.T) {
	idTypes := map[string]reflect.Type{}
	for _, name := range []string{"StopID", "PlaceID", "OptionID", "ParticipantID"} {
		idTypes[name] = nil
	}
	structs := []any{
		domain.SpendingInput{}, domain.Stop{}, domain.ReleaseFacts{}, domain.PlaceFacts{},
		domain.OptionFacts{}, domain.SpendingLimits{}, domain.GroupLimits{}, domain.MemberLimit{},
		domain.ParticipantCost{}, domain.StopSpending{}, domain.ParticipantSpending{},
		domain.SpendingResult{}, domain.Violation{},
	}
	for _, v := range structs {
		typ := reflect.TypeOf(v)
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			switch {
			case strings.HasSuffix(f.Name, "Vnd"):
				if got := elemName(f.Type); got != "Vnd" {
					t.Errorf("%s.%s has type %s, want Vnd", typ.Name(), f.Name, got)
				}
			case f.Name == "StopID", f.Name == "PlaceID", f.Name == "OptionID", f.Name == "ParticipantID":
				if got := elemName(f.Type); got != f.Name {
					t.Errorf("%s.%s has type %s, want %s", typ.Name(), f.Name, got, f.Name)
				}
				idTypes[f.Name] = f.Type
			}
		}
	}

	if f, _ := reflect.TypeOf(domain.Stop{}).FieldByName("ID"); elemName(f.Type) != "StopID" {
		t.Errorf("Stop.ID has type %s, want StopID", elemName(f.Type))
	} else {
		idTypes["StopID"] = f.Type
	}

	facts := reflect.TypeOf(domain.ReleaseFacts{})
	if got := facts.Field(0).Type.Key().Name(); got != "PlaceID" {
		t.Errorf("ReleaseFacts.Places is keyed by %s, want PlaceID", got)
	}
	if got := facts.Field(1).Type.Key().Name(); got != "OptionID" {
		t.Errorf("ReleaseFacts.Options is keyed by %s, want OptionID", got)
	}
	sel := reflect.TypeOf(domain.Stop{}).FieldByName
	if f, ok := sel("Selections"); !ok || f.Type.Key().Name() != "ParticipantID" || elemName(f.Type.Elem()) != "OptionID" {
		t.Errorf("Stop.Selections is %v, want map[ParticipantID][]OptionID", f.Type)
	}
	if f, ok := reflect.TypeOf(domain.SpendingInput{}).FieldByName("Participants"); !ok || elemName(f.Type) != "ParticipantID" {
		t.Errorf("SpendingInput.Participants is %v, want []ParticipantID", f.Type)
	}

	seen := map[reflect.Type]string{}
	for name, typ := range idTypes {
		if typ == nil {
			t.Errorf("no field uses %s", name)
			continue
		}
		base := typ
		for base.Kind() == reflect.Pointer || base.Kind() == reflect.Slice {
			base = base.Elem()
		}
		if other, dup := seen[base]; dup {
			t.Errorf("%s and %s are the same type", name, other)
		}
		seen[base] = name
	}
}
