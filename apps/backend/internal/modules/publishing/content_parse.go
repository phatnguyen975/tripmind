package publishing

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
)

// maxContentDepth bounds JSON nesting. The supported subset nests far less.
const maxContentDepth = 32

var errMalformedContent = errors.New("malformed content document")

// parseDocument decodes one JSON value. Numbers keep their written form, so
// the rule can tell 2 from 2.0. The pointers of repeated object keys are
// returned because a decoder would silently keep only the last value.
func parseDocument(document []byte) (value any, duplicates []string, err error) {
	decoder := json.NewDecoder(bytes.NewReader(document))
	decoder.UseNumber()
	p := &contentParser{decoder: decoder}
	value, err = p.value(ContentPointer, 0)
	if err != nil {
		return nil, nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, errMalformedContent
	}
	return value, p.duplicates, nil
}

type contentParser struct {
	decoder    *json.Decoder
	duplicates []string
}

func (p *contentParser) value(pointer string, depth int) (any, error) {
	if depth > maxContentDepth {
		return nil, errMalformedContent
	}
	token, err := p.decoder.Token()
	if err != nil {
		return nil, err
	}
	delimiter, isDelimiter := token.(json.Delim)
	if !isDelimiter {
		return token, nil
	}
	if delimiter == '[' {
		items := []any{}
		for p.decoder.More() {
			item, err := p.value(pointer+"/"+strconv.Itoa(len(items)), depth+1)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		_, err := p.decoder.Token()
		return items, err
	}
	object := map[string]any{}
	for p.decoder.More() {
		keyToken, err := p.decoder.Token()
		if err != nil {
			return nil, err
		}
		key, _ := keyToken.(string)
		member := pointer + "/" + escapePointer(key)
		item, err := p.value(member, depth+1)
		if err != nil {
			return nil, err
		}
		if _, repeated := object[key]; repeated {
			p.duplicates = append(p.duplicates, member)
		}
		object[key] = item
	}
	_, err = p.decoder.Token()
	return object, err
}

// escapePointer escapes one reference token of a JSON Pointer (RFC 6901).
func escapePointer(token string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(token)
}

// hasUnpairedSurrogate reports a \uD800 to \uDFFF escape that is not half of a
// valid surrogate pair. A decoder turns it into U+FFFD without a word, and
// PostgreSQL cannot store it in jsonb, so the rule rejects it before either
// can change or refuse the document. It must run on a document that parsed:
// every backslash is then inside a string.
func hasUnpairedSurrogate(document []byte) bool {
	for i := 0; i < len(document); i++ {
		if document[i] != '\\' {
			continue
		}
		if i+1 >= len(document) || document[i+1] != 'u' {
			i++ // an escaped character, such as \\ or \"
			continue
		}
		unit, ok := hexUnit(document, i+2)
		switch {
		case !ok:
			return false
		case unit >= 0xD800 && unit <= 0xDBFF:
			low, ok := pairedLowSurrogate(document, i+6)
			if !ok || low < 0xDC00 || low > 0xDFFF {
				return true
			}
			i += 11
		case unit >= 0xDC00 && unit <= 0xDFFF:
			return true
		default:
			i += 5
		}
	}
	return false
}

// pairedLowSurrogate reads a \uXXXX escape that starts at i.
func pairedLowSurrogate(document []byte, i int) (uint64, bool) {
	if i+1 >= len(document) || document[i] != '\\' || document[i+1] != 'u' {
		return 0, false
	}
	return hexUnit(document, i+2)
}

// hexUnit reads four hexadecimal digits that start at i.
func hexUnit(document []byte, i int) (uint64, bool) {
	if i+4 > len(document) {
		return 0, false
	}
	unit, err := strconv.ParseUint(string(document[i:i+4]), 16, 16)
	return unit, err == nil
}
