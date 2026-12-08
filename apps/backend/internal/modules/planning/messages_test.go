package planning_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// names are the display names of the places and options the messages mention.
func names() planning.MessageNames {
	return planning.MessageNames{
		Places: map[planning.PlaceID]planning.Names{
			"p001": {VI: "Bảo tàng Chứng tích Chiến tranh", EN: ptr("War Remnants Museum"), Available: true},
			"p015": {VI: "Chợ Bến Thành", EN: ptr("Ben Thanh Market"), Available: true},
			"p002": {VI: "Dinh Độc Lập", EN: nil},
		},
		Options: map[planning.OptionID]planning.Names{
			"p002-m2": {VI: "Vé giảm 50%", EN: ptr("Half-price ticket")},
			"p015-m2": {VI: "Nước mía", EN: ptr("Sugarcane juice"), Available: true},
			"p001-m1": {VI: "Vé tham quan", Available: true},
		},
		StopPlaces:   map[planning.StopID]planning.PlaceID{"s1": "p002", "s2": "p001", "s3": "p015"},
		OptionPlaces: map[planning.OptionID]planning.PlaceID{"p015-m2": "p015"},
	}
}

func messages(lang planning.Language) planning.Messages {
	return planning.Messages{Language: lang, Names: names()}
}

// FEAT-004-T03.5-AC-01: references are named in the requested language.
func TestMessagesNameOptionsAndPlacesInTheRequestedLanguage(t *testing.T) {
	notInRelease := planning.Violation{Code: "optionNotInRelease", StopID: "s1", OptionID: "p002-m2", ParticipantID: "linh"}
	wrongPlace := planning.Violation{Code: "optionWrongPlace", StopID: "s2", OptionID: "p015-m2"}

	cases := []struct {
		name      string
		lang      planning.Language
		violation planning.Violation
		contains  []string
		excludes  []string
	}{
		{"not in release, English", planning.English, notInRelease, []string{"Half-price ticket"}, []string{"Vé giảm"}},
		{"not in release, Vietnamese", planning.Vietnamese, notInRelease, []string{"Vé giảm 50%", "Dinh Độc Lập"}, []string{"Half-price"}},
		{"wrong place, English", planning.English, wrongPlace, []string{"Sugarcane juice", "Ben Thanh Market", "War Remnants Museum"}, []string{"Nước mía", "Chợ Bến Thành", "Bảo tàng"}},
		{"wrong place, Vietnamese", planning.Vietnamese, wrongPlace, []string{"Nước mía", "Chợ Bến Thành", "Bảo tàng Chứng tích Chiến tranh"}, []string{"Sugarcane", "Ben Thanh", "War Remnants"}},
		{"no language given", "", wrongPlace, []string{"Nước mía", "Chợ Bến Thành"}, []string{"Sugarcane", "Ben Thanh"}},
		{"unsupported language", "fr", wrongPlace, []string{"Nước mía", "Chợ Bến Thành"}, []string{"Sugarcane", "Ben Thanh"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := messages(tc.lang).Violation(tc.violation)
			for _, want := range tc.contains {
				if !strings.Contains(got, want) {
					t.Errorf("message %q lacks %q", got, want)
				}
			}
			for _, unwanted := range tc.excludes {
				if strings.Contains(got, unwanted) {
					t.Errorf("message %q contains %q", got, unwanted)
				}
			}
			if strings.Contains(got, "linh") {
				t.Errorf("message %q names the participant ID", got)
			}
		})
	}
}

// A name missing in the requested language falls back to the Vietnamese name,
// and an unknown reference gets a generic phrase, never an empty message.
func TestMessagesFallBackToTheVietnameseNameAndThenToAGenericPhrase(t *testing.T) {
	// p002 has no English name and p001-m1 has none either.
	got := messages(planning.English).Violation(planning.Violation{Code: "openingPeriod", StopID: "s1"})
	if !strings.Contains(got, "Dinh Độc Lập") {
		t.Errorf("message %q must fall back to the Vietnamese name", got)
	}
	got = messages(planning.English).Violation(planning.Violation{Code: "optionUnresolved", StopID: "s2", OptionID: "p001-m1"})
	if !strings.Contains(got, "Vé tham quan") {
		t.Errorf("message %q must fall back to the Vietnamese option name", got)
	}
	for _, lang := range []planning.Language{planning.English, planning.Vietnamese} {
		got := messages(lang).Violation(planning.Violation{Code: "openingPeriod", StopID: "unknown", OptionID: "unknown"})
		if strings.TrimSpace(got) == "" {
			t.Errorf("%s: a stop with no known place must still get a message", lang)
		}
	}
}

// FEAT-004-T03.5-AC-02: the three warnings are distinct, and the holiday hours
// warning says what happened.
func TestMessagesGiveEachWarningADistinctMessageInBothLanguages(t *testing.T) {
	warnings := []planning.Warning{
		{Code: "holidayHoursUnverified", StopID: "s3"},
		{Code: "holidayCalendarUnavailable"},
		{Code: "forecastUnavailable", StopID: "s3"},
	}
	seen := map[string]string{}
	for _, lang := range []planning.Language{planning.Vietnamese, planning.English} {
		for _, w := range warnings {
			got := messages(lang).Warning(w)
			if strings.TrimSpace(got) == "" {
				t.Errorf("%s %s has no message", lang, w.Code)
			}
			if other, dup := seen[got]; dup {
				t.Errorf("%s %s repeats the message of %s: %q", lang, w.Code, other, got)
			}
			seen[got] = string(lang) + " " + string(w.Code)
		}
	}

	english := strings.ToLower(messages(planning.English).Warning(planning.Warning{Code: "holidayHoursUnverified", StopID: "s3"}))
	if !strings.Contains(english, "not verified") || !strings.Contains(english, "regular hours were used") {
		t.Errorf("English holidayHoursUnverified = %q, want it to say that holiday hours are not verified and regular hours were used", english)
	}
	if !strings.Contains(messages(planning.English).Warning(planning.Warning{Code: "holidayHoursUnverified", StopID: "s3"}), "Ben Thanh Market") {
		t.Error("the holidayHoursUnverified message must name the stop's place")
	}
}

// codes reads the known codes of a schema description in the pinned contract:
// the backticked names before the colon of each bullet.
func codes(t *testing.T, file string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "docs", "contracts", "components", "schemas", "planning", file))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	name := regexp.MustCompile("`([A-Za-z]+)`")
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "- `") {
			continue
		}
		head, _, found := strings.Cut(trimmed, ":")
		if !found {
			continue
		}
		for _, m := range name.FindAllStringSubmatch(head, -1) {
			out = append(out, m[1])
		}
	}
	if len(out) == 0 {
		t.Fatalf("no known codes found in %s", file)
	}
	return out
}

// everyViolation is a violation of each known code with the most context the
// rules give it.
func everyViolation(code string) planning.Violation {
	return planning.Violation{Code: planning.ViolationCode(code), StopID: "s3", ParticipantID: "linh", OptionID: "p015-m2"}
}

// FEAT-004-T03.5-AC-03: every known code has a message in both languages.
func TestEveryKnownCodeOfTheContractHasAMessageInBothLanguages(t *testing.T) {
	violations := codes(t, "violation.yaml")
	warnings := codes(t, "warning.yaml")

	var catalog []string
	for _, c := range planning.KnownViolationCodes() {
		catalog = append(catalog, string(c))
	}
	slices.Sort(catalog)
	if want := slices.Sorted(slices.Values(violations)); !slices.Equal(catalog, want) {
		t.Errorf("KnownViolationCodes = %v\nwant the contract's list %v", catalog, want)
	}
	catalog = catalog[:0]
	for _, c := range planning.KnownWarningCodes() {
		catalog = append(catalog, string(c))
	}
	slices.Sort(catalog)
	if want := slices.Sorted(slices.Values(warnings)); !slices.Equal(catalog, want) {
		t.Errorf("KnownWarningCodes = %v\nwant the contract's list %v", catalog, want)
	}

	generic := map[planning.Language]string{
		planning.Vietnamese: messages(planning.Vietnamese).Violation(planning.Violation{Code: "noSuchCode"}),
		planning.English:    messages(planning.English).Violation(planning.Violation{Code: "noSuchCode"}),
	}
	for _, lang := range []planning.Language{planning.Vietnamese, planning.English} {
		for _, code := range violations {
			got := messages(lang).Violation(everyViolation(code))
			if strings.TrimSpace(got) == "" || got == generic[lang] {
				t.Errorf("%s violation %s has no message of its own: %q", lang, code, got)
			}
		}
		for _, code := range warnings {
			got := messages(lang).Warning(planning.Warning{Code: planning.WarningCode(code), StopID: "s3"})
			if strings.TrimSpace(got) == "" {
				t.Errorf("%s warning %s has no message", lang, code)
			}
		}
	}
	// The two languages differ for every code.
	for _, code := range violations {
		if vi, en := messages(planning.Vietnamese).Violation(everyViolation(code)), messages(planning.English).Violation(everyViolation(code)); vi == en {
			t.Errorf("violation %s reads the same in both languages: %q", code, vi)
		}
	}
}

// A code the catalog does not know still gets a safe, non-empty message.
func TestAnUnknownCodeGetsAGenericNonEmptyMessage(t *testing.T) {
	for _, lang := range []planning.Language{planning.Vietnamese, planning.English} {
		if got := messages(lang).Violation(planning.Violation{Code: "futureRule"}); strings.TrimSpace(got) == "" {
			t.Errorf("%s: unknown violation code has an empty message", lang)
		}
		if got := messages(lang).Warning(planning.Warning{Code: "futureWarning"}); strings.TrimSpace(got) == "" {
			t.Errorf("%s: unknown warning code has an empty message", lang)
		}
	}
}

// FEAT-004-T03.5-AC-03: the cap messages carry no amount and no member.
func TestCapMessagesContainNoDigitAndNoParticipantName(t *testing.T) {
	member := names()
	member.Places["p001"] = planning.Names{VI: "Linh", EN: ptr("Linh"), Available: true}
	for _, lang := range []planning.Language{planning.Vietnamese, planning.English} {
		got := planning.Messages{Language: lang, Names: member}.Violation(planning.Violation{
			Code: "participantCapExceeded", ParticipantID: "Linh Nguyen", StopID: "s2",
		})
		if strings.TrimSpace(got) == "" {
			t.Errorf("%s: participantCapExceeded has no message", lang)
		}
		if strings.IndexFunc(got, unicode.IsDigit) >= 0 {
			t.Errorf("%s message %q contains a digit", lang, got)
		}
		for _, leaked := range []string{"Linh", "Nguyen"} {
			if strings.Contains(got, leaked) {
				t.Errorf("%s message %q contains %q", lang, got, leaked)
			}
		}
	}
	for _, code := range []string{"individualBudgetExceeded", "groupBudgetExceeded"} {
		for _, lang := range []planning.Language{planning.Vietnamese, planning.English} {
			if got := messages(lang).Violation(everyViolation(code)); strings.IndexFunc(got, unicode.IsDigit) >= 0 {
				t.Errorf("%s %s message %q contains a digit", lang, code, got)
			}
		}
	}
}
