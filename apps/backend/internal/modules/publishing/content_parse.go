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
