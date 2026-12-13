package planning

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// The terms that state a place's setting, in both run languages.
var (
	agentIndoorTerms  = []string{"indoor", "indoors", "trong nhà"}
	agentOutdoorTerms = []string{"outdoor", "outdoors", "open-air", "open air", "ngoài trời"}
)

// agentGrounds judges a rationale against the release and what the run
// retrieved for each place.
type agentGrounds struct {
	release   []AgentPlace
	retrieved map[string]AgentRetrievedFacts
}

// grounded reports whether a rationale is one plain-text sentence whose
// numbers the run retrieved for the place, which names no other place of the
// release and does not contradict the place's setting.
func (g agentGrounds) grounded(placeID, rationale string) bool {
	text := strings.TrimSpace(rationale)
	if text == "" || !plainText(text) || !oneSentence(text) {
		return false
	}
	index := slices.IndexFunc(g.release, func(place AgentPlace) bool { return place.Facts.ID == placeID })
	if index < 0 {
		return false
	}
	place := g.release[index]
	// The place's own name may hold digits or another place's name.
	lowered := strings.ToLower(text)
	for _, name := range loweredNames(place) {
		lowered = replacePhrase(lowered, name, " ")
	}
	for _, other := range g.release {
		if other.Facts.ID == placeID {
			continue
		}
		for _, name := range loweredNames(other) {
			if containsPhrase(lowered, name) {
				return false
			}
		}
	}
	contrary := agentIndoorTerms
	if !place.Facts.Outdoor {
		contrary = agentOutdoorTerms
	}
	if slices.ContainsFunc(contrary, func(term string) bool { return containsPhrase(lowered, term) }) {
		return false
	}
	retrieved := g.retrieved[placeID]
	for _, token := range numberTokens(lowered) {
		if !token.within(retrieved) {
			return false
		}
	}
	return true
}

// loweredNames are a place's names in lower case.
func loweredNames(place AgentPlace) []string {
	names := []string{strings.ToLower(strings.TrimSpace(place.Facts.NameVI))}
	if place.Facts.NameEN != nil {
		names = append(names, strings.ToLower(strings.TrimSpace(*place.Facts.NameEN)))
	}
	return slices.DeleteFunc(names, func(name string) bool { return name == "" })
}

// plainText rejects control characters and the marks of markup.
func plainText(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) || strings.ContainsRune("<>*`#|[]{}", r)
	})
}

// agentAbbreviations end with a full stop that does not end a sentence.
var agentAbbreviations = []string{"tp", "q", "p", "st", "dr", "mr", "mrs", "ms"}

// oneSentence rejects text where a sentence end is followed by more text.
func oneSentence(text string) bool {
	runes := []rune(text)
	for i, r := range runes {
		if !strings.ContainsRune(".!?…", r) {
			continue
		}
		if r == '.' && slices.Contains(agentAbbreviations, strings.ToLower(wordBefore(runes[:i]))) {
			continue
		}
		rest := strings.TrimLeft(string(runes[i+1:]), "\"'”’)")
		if rest != "" && unicode.IsSpace([]rune(rest)[0]) && strings.TrimSpace(rest) != "" {
			return false
		}
	}
	return true
}

// containsPhrase finds a phrase that stands as whole words.
func containsPhrase(text, phrase string) bool {
	_, found := phraseAt(text, phrase, 0)
	return found
}

// replacePhrase replaces every occurrence of a phrase that stands as whole
// words.
func replacePhrase(text, phrase, with string) string {
	for start := 0; ; {
		at, found := phraseAt(text, phrase, start)
		if !found {
			return text
		}
		text = text[:at] + with + text[at+len(phrase):]
		start = at + len(with)
	}
}

// phraseAt returns where a phrase first stands as whole words from start.
func phraseAt(text, phrase string, start int) (int, bool) {
	for {
		found := strings.Index(text[start:], phrase)
		if found < 0 {
			return 0, false
		}
		at := start + found
		end := at + len(phrase)
		if !wordRune(lastRune(text[:at])) && !wordRune(firstRune(text[end:])) {
			return at, true
		}
		start = at + len(string(firstRune(text[at:])))
	}
}

// wordBefore is the run of letters that ends the text.
func wordBefore(runes []rune) string {
	start := len(runes)
	for start > 0 && unicode.IsLetter(runes[start-1]) {
		start--
	}
	return string(runes[start:])
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func lastRune(s string) rune {
	runes := []rune(s)
	if len(runes) == 0 {
		return 0
	}
	return runes[len(runes)-1]
}

// agentNumber is a number a rationale states: a clock time in minutes from
// midnight, or an amount.
type agentNumber struct {
	clock  bool
	value  int64
	parsed bool
}

func (n agentNumber) within(retrieved AgentRetrievedFacts) bool {
	if !n.parsed {
		return false
	}
	if n.clock {
		return slices.Contains(retrieved.Clocks, int(n.value))
	}
	return slices.Contains(retrieved.Amounts, n.value)
}

// numberTokens reads each run of digits and the separators between them.
func numberTokens(text string) []agentNumber {
	var numbers []agentNumber
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		if !unicode.IsDigit(runes[i]) {
			continue
		}
		end := i
		for end+1 < len(runes) && (unicode.IsDigit(runes[end+1]) ||
			strings.ContainsRune(".,:", runes[end+1]) && end+2 < len(runes) && unicode.IsDigit(runes[end+2])) {
			end++
		}
		number := parseNumber(string(runes[i : end+1]))
		number, end = suffixed(number, runes, i, end)
		numbers = append(numbers, number)
		i = end
	}
	return numbers
}

// suffixed reads the Vietnamese ways of writing a number with a letter after
// its digits: 8h and 8h30 are clock times, and 50k is thousands. It returns the
// number and where it ends.
func suffixed(number agentNumber, runes []rune, start, end int) (agentNumber, int) {
	at := func(i int) rune {
		if i < len(runes) {
			return runes[i]
		}
		return 0
	}
	digits := end - start + 1
	switch {
	case at(end+1) == 'h' && digits <= 2 && number.parsed:
		minutes, last := 0, end+1
		if unicode.IsDigit(at(end+2)) && unicode.IsDigit(at(end+3)) {
			minutes, last = int(at(end+2)-'0')*10+int(at(end+3)-'0'), end+3
		}
		if wordRune(at(last+1)) || minutes >= 60 || number.value > 24 {
			return number, end
		}
		return agentNumber{clock: true, value: number.value*60 + int64(minutes), parsed: true}, last
	case at(end+1) == 'k' && !wordRune(at(end+2)) && number.parsed && !number.clock:
		return agentNumber{value: number.value * 1000, parsed: true}, end + 1
	}
	return number, end
}

// parseNumber reads H:MM as a clock time and digits grouped in threes as an
// amount. Anything else, such as a fraction, cannot be matched.
func parseNumber(token string) agentNumber {
	if hour, minute, isClock := strings.Cut(token, ":"); isClock {
		h, errH := strconv.Atoi(hour)
		m, errM := strconv.Atoi(minute)
		ok := errH == nil && errM == nil && len(minute) == 2 && m < 60 && h <= 24
		return agentNumber{clock: true, value: int64(h*60 + m), parsed: ok}
	}
	groups := strings.FieldsFunc(token, func(r rune) bool { return r == '.' || r == ',' })
	for _, group := range groups[1:] {
		if len(group) != 3 {
			return agentNumber{}
		}
	}
	value, err := strconv.ParseInt(strings.Join(groups, ""), 10, 64)
	return agentNumber{value: value, parsed: err == nil}
}
