package planningapi

import (
	"strconv"
	"strings"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// maxLanguageEntries bounds how many entries of Accept-Language are read.
const maxLanguageEntries = 32

// languageOf selects the language of a response's messages from
// Accept-Language. It matches each entry on its primary language subtag and
// takes the supported language with the highest quality, the first of equal
// ones. An entry with q=0, a malformed quality or an unsupported language,
// including *, selects nothing, and Vietnamese is the default. The header is
// never rejected.
func languageOf(header string) planning.Language {
	best, bestQuality := planning.Vietnamese, 0.0
	for index, entry := range strings.Split(header, ",") {
		if index >= maxLanguageEntries {
			break
		}
		tag, parameters, _ := strings.Cut(strings.TrimSpace(entry), ";")
		quality, ok := entryQuality(parameters)
		if !ok || quality <= bestQuality {
			continue
		}
		primary, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
		switch primary {
		case string(planning.English), string(planning.Vietnamese):
			best, bestQuality = planning.Language(primary), quality
		}
	}
	return best
}

// entryQuality reads the q parameter of an Accept-Language entry, which is 1
// when absent. It reports false for a malformed or out-of-range value.
func entryQuality(parameters string) (float64, bool) {
	parameters = strings.TrimSpace(parameters)
	if parameters == "" {
		return 1, true
	}
	name, value, found := strings.Cut(parameters, "=")
	if !found || !strings.EqualFold(strings.TrimSpace(name), "q") {
		return 0, false
	}
	quality, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || quality < 0 || quality > 1 {
		return 0, false
	}
	return quality, true
}
