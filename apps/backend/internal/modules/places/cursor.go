package places

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
)

// maxCursorOffset bounds the position a cursor may carry. A release holds far
// fewer places, so a larger position is never one we issued.
const maxCursorOffset = 1_000_000

var (
	cursorRelease     = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	cursorFingerprint = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

var errMalformedCursor = errors.New("malformed cursor")

// cursorToken is what an opaque cursor carries: the release of the first page,
// a fingerprint of the normalized query and the position of the next page. The
// active release is immutable while it stays active, so a position returns
// each matching place once. The cursor is not signed: a forged release is
// stale, and a forged position can only skip or repeat places for its sender.
type cursorToken struct {
	Release string `json:"r"`
	Query   string `json:"q"`
	Offset  int    `json:"o"`
}

func encodeCursor(token cursorToken) string {
	raw, _ := json.Marshal(token) // a struct of strings and an integer always marshals
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeCursor(raw string) (cursorToken, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return cursorToken{}, errMalformedCursor
	}
	var token cursorToken
	decoder := json.NewDecoder(bytes.NewReader(decoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&token); err != nil || decoder.More() ||
		!cursorRelease.MatchString(token.Release) || !cursorFingerprint.MatchString(token.Query) ||
		token.Offset < 1 || token.Offset > maxCursorOffset {
		return cursorToken{}, errMalformedCursor
	}
	return token, nil
}

// fingerprint identifies the normalized query a cursor was issued for. The
// page size is not part of it, so a traveler can change `limit` between pages.
func fingerprint(query SearchQuery) string {
	minute := -1
	if query.Minute != nil {
		minute = *query.Minute
	}
	canonical, _ := json.Marshal(struct {
		Keyword   string
		Types     []string
		Districts []string
		Prices    []int
		Weekday   int
		Minute    int
		Lang      string
	}{query.Keyword, sorted(query.Types), sorted(query.Districts), sorted(query.PriceLevels), query.Weekday, minute, language(query.Lang)})
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:16])
}

func sorted[T int | string](values []T) []T {
	out := slices.Clone(values)
	slices.Sort(out)
	return out
}

func language(lang string) string {
	if lang == LangEN {
		return LangEN
	}
	return LangVI
}
