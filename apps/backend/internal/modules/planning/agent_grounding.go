package planning

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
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
	return g.rejection(placeID, rationale) == ""
}

func (g agentGrounds) rejection(placeID, rationale string) string {
	// Vietnamese letters may arrive decomposed, so the rationale and the names
	// are composed before they are compared.
	text := strings.TrimSpace(norm.NFC.String(rationale))
	if text == "" || !plainText(text) || !oneSentence(text) {
		return "sentence"
	}
	index := slices.IndexFunc(g.release, func(place AgentPlace) bool { return place.Facts.ID == placeID })
	if index < 0 {
		return "unknownPlace"
	}
	place := g.release[index]
	// The place's own name may hold digits or another place's name, so the
	// rest is read without it. A longer name that holds the own name is still
	// found in the whole text.
	whole := strings.ToLower(text)
	own := loweredNames(place)
	lowered := whole
	for _, name := range own {
		lowered = replacePhrase(lowered, name, " ")
	}
	for _, other := range g.release {
		if other.Facts.ID == placeID {
			continue
		}
		for _, name := range loweredNames(other) {
			within := whole
			if slices.ContainsFunc(own, func(ownName string) bool { return containsPhrase(ownName, name) }) {
				within = lowered
			}
			if containsPhrase(within, name) {
				return "otherPlace"
			}
		}
	}
	contrary := agentIndoorTerms
	if !place.Facts.Outdoor {
		contrary = agentOutdoorTerms
	}
	if slices.ContainsFunc(contrary, func(term string) bool { return containsPhrase(lowered, term) }) {
		return "setting"
	}
	retrieved := g.retrieved[placeID]
	for _, token := range numberTokens(lowered) {
		if !token.within(retrieved) {
			return "unsupportedNumber"
		}
	}
	return ""
}

// loweredNames are a place's names composed and in lower case.
func loweredNames(place AgentPlace) []string {
	names := []string{strings.ToLower(strings.TrimSpace(place.Facts.NameVI))}
	if place.Facts.NameEN != nil {
		names = append(names, strings.ToLower(strings.TrimSpace(*place.Facts.NameEN)))
	}
	for i, name := range names {
		names[i] = norm.NFC.String(name)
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

// oneSentence rejects text where a sentence end is followed by more text,
// with a space or directly by an uppercase letter.
func oneSentence(text string) bool {
	runes := []rune(text)
	for i, r := range runes {
		if !strings.ContainsRune(".!?…", r) {
			continue
		}
		before := strings.ToLower(string(runes[:i]))
		if r == '.' && (slices.Contains(agentAbbreviations, wordBefore([]rune(before))) ||
			strings.HasSuffix(before, "a.m") || strings.HasSuffix(before, "p.m")) {
			continue
		}
		rest := strings.TrimLeft(string(runes[i+1:]), "\"'”’)")
		next := firstRune(rest)
		if unicode.IsSpace(next) && strings.TrimSpace(rest) != "" {
			return false
		}
		// A full stop after one letter is part of an initialism, such as A.M.
		initial := r == '.' && len([]rune(wordBefore([]rune(before)))) == 1
		if unicode.IsUpper(next) && !initial {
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
		// A time past midnight, such as an overnight closing, reads as the
		// clock time of the next day.
		return slices.ContainsFunc(retrieved.Clocks, func(clock int) bool { return clock%(24*60) == int(n.value)%(24*60) })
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
		short := end-i+1 <= 2
		number, after := suffixed(number, runes, i, end)
		// A number with a suffix is not a bare hour: 70 nghìn tối đa is a price.
		number, end = meridiem(number, runes, short && after == end, after)
		numbers = append(numbers, number)
		i = end
	}
	return numbers
}

// The words that scale the amount before them.
var agentMagnitudes = []struct {
	word  string
	scale int64
}{{"nghìn", 1_000}, {"ngàn", 1_000}, {"triệu", 1_000_000}, {"tr", 1_000_000}}

// suffixed reads the Vietnamese ways of writing what follows a number's
// digits: 8h and 8h30 are clock times, 50k is thousands, and an amount may be
// followed by a magnitude word such as nghìn or triệu. It returns the number
// and where it ends.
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
	if number.parsed && !number.clock {
		for _, magnitude := range agentMagnitudes {
			if next, found := wordAt(runes, end+1, magnitude.word); found {
				return agentNumber{value: number.value * magnitude.scale, parsed: true}, next - 1
			}
		}
	}
	return number, end
}

// The words after an hour that place it before, around or after noon.
var (
	agentMorningWords   = []string{"am", "a.m.", "sáng"}
	agentAfternoonWords = []string{"pm", "p.m.", "chiều", "tối"}
	agentNoonWords      = []string{"trưa"}
)

// meridiem reads an hour written with words: 8 giờ, 8 giờ 30, and an hour
// before or after noon such as 5 PM or 5 giờ chiều. Around noon, 11 giờ trưa is
// 11:00 and 1 giờ trưa is 13:00. A short number has at
// most two digits. It returns the number and where it ends.
func meridiem(number agentNumber, runes []rune, short bool, end int) (agentNumber, int) {
	if !number.parsed {
		return number, end
	}
	if !number.clock && short {
		if next, found := wordAt(runes, end+1, "giờ"); found && number.value <= 24 {
			number, end = agentNumber{clock: true, value: number.value * 60, parsed: true}, next-1
			if minutes, last, found := minutesAt(runes, end+1); found {
				number.value, end = number.value+int64(minutes), last
			}
		} else if slices.ContainsFunc(slices.Concat(agentMorningWords, agentAfternoonWords, agentNoonWords), func(word string) bool {
			_, found := wordAt(runes, end+1, word)
			return found
		}) {
			number = agentNumber{clock: true, value: number.value * 60, parsed: true}
		}
	}
	if !number.clock {
		return number, end
	}
	hour := number.value / 60
	if hour > 12 {
		return number, end
	}
	for _, word := range agentMorningWords {
		if next, found := wordAt(runes, end+1, word); found {
			return agentNumber{clock: true, value: number.value % (12 * 60), parsed: true}, next - 1
		}
	}
	for _, word := range agentAfternoonWords {
		if next, found := wordAt(runes, end+1, word); found {
			if hour < 12 {
				number.value += 12 * 60
			}
			return number, next - 1
		}
	}
	for _, word := range agentNoonWords {
		if next, found := wordAt(runes, end+1, word); found {
			if hour <= 2 {
				number.value += 12 * 60
			}
			return number, next - 1
		}
	}
	return number, end
}

// wordAt finds a whole word after spaces from a position. It returns where
// the word ends.
func wordAt(runes []rune, from int, word string) (int, bool) {
	for from < len(runes) && unicode.IsSpace(runes[from]) {
		from++
	}
	want := []rune(word)
	if from+len(want) > len(runes) || string(runes[from:from+len(want)]) != word {
		return 0, false
	}
	next := from + len(want)
	if next < len(runes) && wordRune(runes[next]) {
		return 0, false
	}
	return next, true
}

// minutesAt reads the two-digit minutes after an hour in words: 30 or
// 30 phút. It returns them and where they end.
func minutesAt(runes []rune, from int) (int, int, bool) {
	for from < len(runes) && unicode.IsSpace(runes[from]) {
		from++
	}
	if from+1 >= len(runes) || !unicode.IsDigit(runes[from]) || !unicode.IsDigit(runes[from+1]) ||
		(from+2 < len(runes) && unicode.IsDigit(runes[from+2])) {
		return 0, 0, false
	}
	minutes := int(runes[from]-'0')*10 + int(runes[from+1]-'0')
	if minutes >= 60 {
		return 0, 0, false
	}
	last := from + 1
	if next, found := wordAt(runes, last+1, "phút"); found {
		last = next - 1
	}
	return minutes, last, true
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
