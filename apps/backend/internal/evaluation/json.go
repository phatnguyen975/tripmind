package evaluation

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// The inputs are decoded into generic values so that member names match
// exactly, as in the scorer, and so that no decoder error, which quotes the
// input, reaches a diagnostic.
type object = map[string]any

// maxSafeInteger is the largest whole number the scorer accepts.
const maxSafeInteger = 1<<53 - 1

var byteOrderMark = []byte("\ufeff")

// decodeJSON parses exactly one JSON document and keeps numbers as written.
func decodeJSON(raw []byte) (any, bool) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return nil, false
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, false
	}
	return value, true
}

// readDocument reads one JSON input file.
func readDocument(path string, r *report) (any, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		r.file(path, "the file is missing or unreadable")
		return nil, false
	}
	value, ok := decodeJSON(bytes.TrimPrefix(raw, byteOrderMark))
	if !ok {
		r.file(path, "the file is not one valid JSON document")
	}
	return value, ok
}

// text returns a string that is not blank.
func text(value any) (string, bool) {
	s, ok := value.(string)
	return s, ok && strings.TrimSpace(s) != ""
}

func number(value any) (float64, bool) {
	n, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(n.String(), 64)
	return f, err == nil
}

// integer returns a whole number between low and high. Like the scorer it
// takes 3e5 and 300000.0 as whole numbers.
func integer(value any, low, high int64) (int64, bool) {
	f, ok := number(value)
	if !ok || f != math.Trunc(f) || f < float64(low) || f > float64(high) {
		return 0, false
	}
	return int64(f), true
}

// money returns a whole amount of VND.
func money(value any) (planning.Vnd, bool) {
	n, ok := integer(value, 0, maxSafeInteger)
	return planning.Vnd(n), ok
}

// civilDate returns a real date written as YYYY-MM-DD.
func civilDate(value any) (planning.LocalDate, bool) {
	s, ok := value.(string)
	if !ok {
		return planning.LocalDate{}, false
	}
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return planning.LocalDate{}, false
	}
	return planning.NewLocalDate(d.Year(), d.Month(), d.Day()), true
}

// texts returns a list of non-empty strings.
func texts(value any) ([]string, bool) {
	list, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, len(list))
	for i, entry := range list {
		s, ok := entry.(string)
		if !ok || s == "" {
			return nil, false
		}
		out[i] = s
	}
	return out, true
}
