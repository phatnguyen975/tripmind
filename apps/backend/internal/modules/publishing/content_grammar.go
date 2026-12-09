package publishing

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Structural limits of the supported document, from the OpenAPI schema.
const (
	maxDocumentBlocks  = 200
	maxBlockquoteItems = 50
	maxListItems       = 100
	maxListItemChild   = 20
	maxInlineNodes     = 500
	maxMarks           = 4
	maxListLevels      = 3
	maxHrefLength      = 2048
	maxRelLength       = 100
	maxListStart       = 10000
)

// validator walks a decoded document, records every offender up to
// MaxFieldErrors and streams the text the length rule counts.
type validator struct {
	errs   []FieldError
	stream strings.Builder
}

func (v *validator) invalid(pointer string) {
	if len(v.errs) < MaxFieldErrors {
		v.errs = append(v.errs, FieldError{Pointer: pointer, Code: CodeInvalid})
	}
}

func member(pointer, key string) string { return pointer + "/" + escapePointer(key) }

// object returns node as an object whose keys are all allowed. An unknown key
// is invalid at the key itself.
func (v *validator) object(node any, pointer string, allowed ...string) (map[string]any, bool) {
	object, ok := node.(map[string]any)
	if !ok {
		v.invalid(pointer)
		return nil, false
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if !slices.Contains(allowed, key) {
			v.invalid(member(pointer, key))
		}
	}
	return object, true
}

// kind returns the node's type. A missing type is invalid at the node, and a
// type that is not a string at the type.
func (v *validator) kind(node any, pointer string) (string, bool) {
	object, ok := node.(map[string]any)
	if !ok {
		v.invalid(pointer)
		return "", false
	}
	raw, present := object["type"]
	if !present {
		v.invalid(pointer)
		return "", false
	}
	kind, ok := raw.(string)
	if !ok {
		v.invalid(member(pointer, "type"))
		return "", false
	}
	return kind, true
}

// array returns the named array of object. A missing required array is invalid
// at the object, and a wrongly typed or wrongly sized one at the array.
func (v *validator) array(object map[string]any, pointer, key string, required bool, minItems, maxItems int) ([]any, bool) {
	raw, present := object[key]
	if !present {
		if required {
			v.invalid(pointer)
		}
		return nil, false
	}
	items, ok := raw.([]any)
	if !ok || len(items) < minItems || len(items) > maxItems {
		v.invalid(member(pointer, key))
		return nil, false
	}
	return items, true
}

// document checks the root.
func (v *validator) document(root any) {
	object, ok := v.object(root, ContentPointer, "type", "content")
	if !ok {
		return
	}
	if kind, ok := v.kind(root, ContentPointer); ok && kind != "doc" {
		v.invalid(member(ContentPointer, "type"))
	}
	// An empty block list is not a structural fault: it has no text, which
	// the length rule reports as required.
	blocks, ok := v.array(object, ContentPointer, "content", true, 0, maxDocumentBlocks)
	if !ok {
		return
	}
	for i, block := range blocks {
		v.block(block, member(ContentPointer+"/content", strconv.Itoa(i)), true)
	}
}

// block checks one block. A blockquote holds only paragraphs and lists.
func (v *validator) block(node any, pointer string, topLevel bool) {
	kind, ok := v.kind(node, pointer)
	if !ok {
		return
	}
	switch {
	case kind == "paragraph":
		v.paragraph(node, pointer)
	case kind == "heading" && topLevel:
		v.heading(node, pointer)
	case kind == "blockquote" && topLevel:
		v.blockquote(node, pointer)
	case kind == "bulletList" || kind == "orderedList":
		v.list(node, pointer, 1)
	default:
		v.invalid(pointer)
	}
}

func (v *validator) paragraph(node any, pointer string) {
	object, ok := v.object(node, pointer, "type", "content")
	if ok {
		v.inlines(object, pointer)
	}
}

func (v *validator) heading(node any, pointer string) {
	object, ok := v.object(node, pointer, "type", "attrs", "content")
	if !ok {
		return
	}
	raw, present := object["attrs"]
	if !present {
		v.invalid(pointer)
	} else if attrs, ok := v.object(raw, member(pointer, "attrs"), "level"); ok {
		level, present := attrs["level"]
		switch {
		case !present:
			v.invalid(member(pointer, "attrs"))
		case !isNumber(level, "2", "3"):
			v.invalid(member(member(pointer, "attrs"), "level"))
		}
	}
	v.inlines(object, pointer)
}

func (v *validator) blockquote(node any, pointer string) {
	object, ok := v.object(node, pointer, "type", "content")
	if !ok {
		return
	}
	if blocks, ok := v.array(object, pointer, "content", true, 1, maxBlockquoteItems); ok {
		for i, block := range blocks {
			v.block(block, member(member(pointer, "content"), strconv.Itoa(i)), false)
		}
	}
}

// list checks a bullet or ordered list at a nesting level from 1 to 3.
func (v *validator) list(node any, pointer string, level int) {
	kind, _ := v.kind(node, pointer)
	allowed := []string{"type", "content"}
	if kind == "orderedList" {
		allowed = append(allowed, "attrs")
	}
	object, ok := v.object(node, pointer, allowed...)
	if !ok {
		return
	}
	if raw, present := object["attrs"]; present && kind == "orderedList" {
		v.orderedListAttrs(raw, member(pointer, "attrs"))
	}
	items, ok := v.array(object, pointer, "content", true, 1, maxListItems)
	if !ok {
		return
	}
	for i, item := range items {
		v.listItem(item, member(member(pointer, "content"), strconv.Itoa(i)), level)
	}
}

func (v *validator) orderedListAttrs(raw any, pointer string) {
	attrs, ok := v.object(raw, pointer, "start", "type")
	if !ok {
		return
	}
	if start, present := attrs["start"]; present {
		number, isNumber := start.(json.Number)
		value, err := strconv.ParseInt(string(number), 10, 64)
		if !isNumber || err != nil || value < 1 || value > maxListStart {
			v.invalid(member(pointer, "start"))
		}
	}
	if kind, present := attrs["type"]; present && kind != nil {
		v.invalid(member(pointer, "type"))
	}
}

// listItem checks an item. Its first child is a paragraph, and later children
// are paragraphs or lists one level deeper, up to three levels.
func (v *validator) listItem(node any, pointer string, level int) {
	if kind, ok := v.kind(node, pointer); !ok {
		return
	} else if kind != "listItem" {
		v.invalid(pointer)
		return
	}
	object, ok := v.object(node, pointer, "type", "content")
	if !ok {
		return
	}
	children, ok := v.array(object, pointer, "content", true, 1, maxListItemChild)
	if !ok {
		return
	}
	for i, child := range children {
		childPointer := member(member(pointer, "content"), strconv.Itoa(i))
		kind, ok := v.kind(child, childPointer)
		if !ok {
			continue
		}
		switch {
		case kind == "paragraph":
			v.paragraph(child, childPointer)
		case i > 0 && level < maxListLevels && (kind == "bulletList" || kind == "orderedList"):
			v.list(child, childPointer, level+1)
		default:
			v.invalid(childPointer)
		}
	}
}

// inlines checks the optional inline content of a paragraph or heading.
func (v *validator) inlines(object map[string]any, pointer string) {
	nodes, ok := v.array(object, pointer, "content", false, 0, maxInlineNodes)
	if !ok {
		return
	}
	for i, node := range nodes {
		v.inline(node, member(member(pointer, "content"), strconv.Itoa(i)))
	}
}

func (v *validator) inline(node any, pointer string) {
	kind, ok := v.kind(node, pointer)
	if !ok {
		return
	}
	switch kind {
	case "hardBreak":
		if _, ok := v.object(node, pointer, "type"); ok {
			v.stream.WriteByte('\n')
		}
	case "text":
		v.textNode(node, pointer)
	default:
		v.invalid(pointer)
	}
}

func (v *validator) textNode(node any, pointer string) {
	object, ok := v.object(node, pointer, "type", "text", "marks")
	if !ok {
		return
	}
	raw, present := object["text"]
	value, isString := raw.(string)
	switch {
	case !present:
		v.invalid(pointer)
	case !isString || value == "" || strings.ContainsRune(value, 0):
		// PostgreSQL cannot store a NUL character in a jsonb string.
		v.invalid(member(pointer, "text"))
	default:
		v.stream.WriteString(value)
	}
	if marks, ok := v.array(object, pointer, "marks", false, 0, maxMarks); ok {
		seen := map[string]bool{}
		for i, mark := range marks {
			v.mark(mark, member(member(pointer, "marks"), strconv.Itoa(i)), seen)
		}
	}
}

// mark checks a mark. Each mark type may appear once on a text node.
func (v *validator) mark(node any, pointer string, seen map[string]bool) {
	kind, ok := v.kind(node, pointer)
	if !ok {
		return
	}
	switch kind {
	case "bold", "italic", "strike":
		v.object(node, pointer, "type")
	case "link":
		v.linkMark(node, pointer)
	default:
		v.invalid(pointer)
		return
	}
	if seen[kind] {
		v.invalid(pointer)
	}
	seen[kind] = true
}

func (v *validator) linkMark(node any, pointer string) {
	object, ok := v.object(node, pointer, "type", "attrs")
	if !ok {
		return
	}
	raw, present := object["attrs"]
	if !present {
		v.invalid(pointer)
		return
	}
	attrsPointer := member(pointer, "attrs")
	attrs, ok := v.object(raw, attrsPointer, "href", "target", "rel", "class")
	if !ok {
		return
	}
	href, present := attrs["href"]
	switch {
	case !present:
		v.invalid(attrsPointer)
	case !isWebLink(href):
		v.invalid(member(attrsPointer, "href"))
	}
	// target, rel and class exist only because the editor emits them. They
	// are ignored when the link is rendered.
	if target, present := attrs["target"]; present && target != nil && target != "_blank" {
		v.invalid(member(attrsPointer, "target"))
	}
	if rel, present := attrs["rel"]; present && rel != nil {
		text, isString := rel.(string)
		if !isString || utf8.RuneCountInString(text) > maxRelLength || strings.ContainsRune(text, 0) {
			v.invalid(member(attrsPointer, "rel"))
		}
	}
	if class, present := attrs["class"]; present && class != nil {
		v.invalid(member(attrsPointer, "class"))
	}
}

// isWebLink reports whether value is an absolute http or https URL of at most
// 2,048 characters, with no whitespace or control character.
func isWebLink(value any) bool {
	href, ok := value.(string)
	if !ok || utf8.RuneCountInString(href) > maxHrefLength {
		return false
	}
	lower := strings.ToLower(href)
	rest, ok := strings.CutPrefix(lower, "https://")
	if !ok {
		rest, ok = strings.CutPrefix(lower, "http://")
	}
	if !ok || rest == "" {
		return false
	}
	return !strings.ContainsFunc(rest, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

// isNumber reports whether value is a JSON number written as one of the given
// literals.
func isNumber(value any, literals ...string) bool {
	number, ok := value.(json.Number)
	return ok && slices.Contains(literals, string(number))
}
