package matchingapi

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

// readQuery decodes the raw query pair by pair. Unlike url.URL.Query it never
// drops a pair silently: a pair with invalid percent-encoding, a `;`, a NUL byte
// or invalid UTF-8 is kept and its name is reported as unreadable.
func readQuery(raw string) (values url.Values, unreadable map[string]bool) {
	values, unreadable = url.Values{}, map[string]bool{}
	for pair := range strings.SplitSeq(raw, "&") {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		name, nameErr := url.QueryUnescape(key)
		if nameErr != nil {
			name = key
		}
		decoded, valueErr := url.QueryUnescape(value)
		if nameErr != nil || valueErr != nil || strings.Contains(pair, ";") ||
			!utf8.ValidString(decoded) || strings.ContainsRune(decoded, 0) {
			unreadable[name] = true
		}
		values.Add(name, decoded)
	}
	return values, unreadable
}
