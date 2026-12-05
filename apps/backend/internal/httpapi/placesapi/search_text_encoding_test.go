package placesapi

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// T02.9-A and T02.9-C: text that PostgreSQL cannot store is rejected at the
// boundary, naming the parameter, and never reaches the operation.
func TestSearchRejectsTextThatIsNotValidUTF8OrHoldsNul(t *testing.T) {
	for name, tt := range map[string]struct {
		query string
		want  []rejection
	}{
		"keyword NUL":                   {"q=%00", []rejection{{"q", "invalidFormat"}}},
		"keyword NUL inside":            {"q=a%00b", []rejection{{"q", "invalidFormat"}}},
		"keyword lone continuation":     {"q=%FF", []rejection{{"q", "invalidFormat"}}},
		"keyword truncated sequence":    {"q=%E1%BA", []rejection{{"q", "invalidFormat"}}},
		"keyword invalid inside":        {"q=ben%FFthanh", []rejection{{"q", "invalidFormat"}}},
		"keyword overlong encoding":     {"q=%C0%AF", []rejection{{"q", "invalidFormat"}}},
		"keyword surrogate":             {"q=%ED%A0%80", []rejection{{"q", "invalidFormat"}}},
		"keyword NUL after whitespace":  {"q=%20%00", []rejection{{"q", "invalidFormat"}}},
		"type NUL":                      {"type=%00", []rejection{{"type", "invalidFormat"}}},
		"type invalid":                  {"type=museum&type=%FF", []rejection{{"type", "invalidFormat"}}},
		"district NUL":                  {"district=a%00", []rejection{{"district", "invalidFormat"}}},
		"district invalid":              {"district=%FF", []rejection{{"district", "invalidFormat"}}},
		"cursor NUL":                    {"cursor=%00", []rejection{{"cursor", "invalidFormat"}}},
		"cursor invalid":                {"cursor=%FF", []rejection{{"cursor", "invalidFormat"}}},
		"keyword beside another reject": {"q=%00&limit=99", []rejection{{"limit", "outOfRange"}, {"q", "invalidFormat"}}},
		"keyword rejected once":         {"q=%00&q=%FF", []rejection{{"q", "invalidFormat"}}},
	} {
		t.Run(name, func(t *testing.T) {
			stub := &searchStub{page: samplePage()}
			response := getPlaces(newSearchRouter(stub), tt.query, nil)
			if got := problemParameters(t, response); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rejected = %v, want %v", got, tt.want)
			}
			if strings.Contains(response.Body.String(), `"items"`) {
				t.Fatalf("a rejected query returned items: %s", response.Body.String())
			}
		})
	}
}

// T02.9-B: valid text, including unusual but valid code points, is unaffected.
func TestSearchKeepsValidKeywordText(t *testing.T) {
	for name, tt := range map[string]struct {
		query   string
		keyword string
	}{
		"hundred D with stroke": {"q=" + url.QueryEscape(strings.Repeat("Đ", 100)), strings.Repeat("Đ", 100)},
		"decomposed Vietnamese": {"q=D%CC%A3%C4%83n", "Dặn"[:0] + "Ḍăn"},
		"composed Vietnamese":   {"q=" + url.QueryEscape("Dinh Độc Lập"), "Dinh Độc Lập"},
		"punctuation only":      {"q=" + url.QueryEscape("!!!"), "!!!"},
		"replacement character": {"q=%EF%BF%BD", "�"},
		"astral code point":     {"q=%F0%9F%8D%9C", "\U0001F35C"},
		"control but not NUL":   {"q=a%01b", "a\x01b"},
	} {
		t.Run(name, func(t *testing.T) {
			stub := &searchStub{page: samplePage()}
			response := getPlaces(newSearchRouter(stub), tt.query, nil)
			want := places.SearchQuery{Lang: "vi", Limit: 20, Keyword: tt.keyword}
			if response.Code != http.StatusOK || len(stub.calls) != 1 || !reflect.DeepEqual(stub.calls[0], want) {
				t.Fatalf("status=%d calls=%+v, want one call with %+v", response.Code, stub.calls, want)
			}
		})
	}
}
