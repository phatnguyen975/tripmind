package toolschema

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func compileInline(t *testing.T, raw json.RawMessage) *jsonschema.Schema {
	t.Helper()
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("inline schema %q is not JSON: %v", raw, err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	if err := compiler.AddResource("https://inline.invalid/schema", document); err != nil {
		t.Fatal(err)
	}
	return compiler.MustCompile("https://inline.invalid/schema")
}

// FEAT-006-T03.6-AC-02: a provider cannot follow references, so every
// definition must stand alone and still accept what the pinned one accepts.
func TestInlineAcceptsAndRejectsWhatThePinnedDefinitionDoes(t *testing.T) {
	stop := `{"date":"2026-12-13","place":"p1","start":"09:00","end":"10:00","items":[{"item":"a","qty":2,"for":["m1"]}]}`
	draft := `{"stops":[` + stop + `]}`
	samples := []string{
		draft,
		strings.Replace(draft, "2026-12-13", "13/12/2026", 1),
		strings.Replace(draft, `"p1"`, `"P 1"`, 1),
		strings.Replace(draft, `"qty":2`, `"qty":0`, 1),
		strings.Replace(draft, `"09:00"`, `"9:00"`, 1),
		`{"stops":[],"accountId":"x"}`,
		`{"places":["p1","p2"]}`,
		`{"place":"p1"}`,
		`{"from":"p1","to":"p2"}`,
		`{"member":"m1"}`,
		`{"members":[]}`,
		`{"dates":["2026-12-13"]}`,
		`{"candidates":[{"place":"p1","scores":[{"member":"m1","score":11,"rationale":"Near."}]}],"dayFrame":[]}`,
		`{"candidates":[],"dayFrame":[{"date":"2026-12-13","period":"morning","placeIds":["p1"]}]}`,
		`{}`,
	}
	definitions := map[string][]string{
		ToolArguments: {"get_profile", "search_places", "get_menu", "get_travel_time", "get_weather", "compute_cost", "validate_plan"},
		StageOutput:   {"proposal", "draft"},
	}
	for file, names := range definitions {
		for _, name := range names {
			raw, err := Inline(file, name)
			if err != nil || len(raw) == 0 {
				t.Fatalf("%s %s: inline = %q, %v", file, name, raw, err)
			}
			for _, reference := range []string{`"$ref"`, `"$schema"`, `"examples"`} {
				if strings.Contains(string(raw), reference) {
					t.Errorf("%s still holds %s: %s", name, reference, raw)
				}
			}
			schema := compileInline(t, raw)
			accepted := 0
			for _, sample := range samples {
				value, err := jsonschema.UnmarshalJSON(strings.NewReader(sample))
				if err != nil {
					t.Fatal(err)
				}
				got, want := schema.Validate(value) == nil, Validate(file, name, []byte(sample)) == nil
				if got != want {
					t.Errorf("%s accepts %s = %t, the pinned definition = %t", name, sample, got, want)
				}
				if want {
					accepted++
				}
			}
			if accepted == 0 {
				t.Errorf("%s: no sample is valid, so the comparison proves little", name)
			}
		}
	}
}

// FEAT-006-T03.6-AC-02: keywords beside a reference stay with its target.
func TestInlineKeepsKeywordsBesideAReference(t *testing.T) {
	raw, err := Inline(ToolArguments, "compute_cost")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Stops struct {
				Items struct {
					Properties struct {
						Items struct {
							Items struct {
								Properties struct {
									Qty map[string]any `json:"qty"`
								} `json:"properties"`
							} `json:"items"`
						} `json:"items"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"stops"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("%q: %v", raw, err)
	}
	got := schema.Properties.Stops.Items.Properties.Items.Items.Properties.Qty
	delete(got, "description")
	want := map[string]any{"type": "integer", "minimum": 1.0, "maximum": 9007199254740991.0, "default": 1.0}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("qty = %v, want %v", got, want)
	}
}

func TestInlineRejectsAnUnknownDefinition(t *testing.T) {
	if raw, err := Inline(ToolArguments, "drop_tables"); err == nil {
		t.Errorf("inline of an unknown definition = %q, want an error", raw)
	}
}
