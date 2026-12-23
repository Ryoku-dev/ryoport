package palette

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

type rankItem struct {
	Label, Terms string
	// Main is what one mostly wants of a thing, and Grave what cannot be taken
	// back: that comes last unless it is asked for by its own name.
	Main, Grave bool
	// Here is an act on the thing that is open or current: one who asks for an
	// act and names nothing means that.
	Here bool
	// Thing is a machine, a server, a container or a project, and no act on
	// one: by its name one looks for it first.
	Thing bool
	// Page is a thing in the list on screen, and Past something that only once
	// happened, which comes after what is there now.
	Page, Past bool
	// Kept is an image, a volume or a network: one who types its name mostly
	// means the container it is for.
	Kept bool
}

// rank orders the items a query finds, best first. Every word of the query has
// to be somewhere in an item, so more words always find less.
func rank(query string, items []rankItem) []int {
	words := parts(strings.ToLower(query))
	type hit struct{ index, score int }
	hits := make([]hit, 0, len(items))
	for i, item := range items {
		if score, ok := scoreItem(words, item); ok {
			hits = append(hits, hit{i, score})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(b.score, a.score) })
	out := make([]int, len(hits))
	for i, h := range hits {
		out[i] = h.index
	}
	return out
}

func scoreItem(words []string, item rankItem) (int, bool) {
	label, terms := strings.ToLower(item.Label), strings.ToLower(item.Terms)
	total := 0
	for i, word := range words {
		score := max(10*scoreWord(word, label), scoreWord(word, terms))
		if score == 0 {
			return 0, false
		}
		// what a reader types first is what they want done, or its name
		if i == 0 && strings.HasPrefix(label, word) {
			score += 300
		}
		total += score
	}
	byName := item.Thing && slices.ContainsFunc(words, func(word string) bool { return named(word, label) })
	if byName {
		total += 600
	}
	// what the list on screen shows for the words comes before what is elsewhere
	switch {
	case !item.Page:
	case len(words) == 0:
		total += 100
	case byName:
		total += 500
	case !slices.ContainsFunc(words, func(word string) bool { return max(scoreWord(word, label), scoreWord(word, terms)) < 80 }):
		total += 1000
	}
	if item.Kept && !item.Page {
		total -= 400
	}
	if item.Past {
		total -= 5000
	}
	if item.Here && len(words) > 0 {
		total += 400
	}
	switch {
	case item.Main:
		total += 50
	case item.Grave && len(words) > 0 && !strings.HasPrefix(label, words[0]):
		total -= 10000
	}
	if len(words) > 0 {
		// of two that match alike the shorter says less that was not asked for
		total -= min(len(label), 99)
	}
	return total, true
}

// parts are the words of a text or a query: "nginx:1.27" is two.
func parts(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(",:()", r) })
}

// scoreWord is 0 when text does not hold word. A whole word beats the start of
// one, which beats a piece; letters of one word in order come last.
func scoreWord(word, text string) int {
	best := 0
	for _, have := range parts(text) {
		switch {
		case have == word:
			return 100
		case strings.HasPrefix(have, word):
			best = max(best, 80)
		case strings.Contains(have, word):
			best = max(best, 50)
		case len(word) >= 3 && inOrder(word, have):
			best = max(best, 10)
		}
	}
	return best
}

// named reports whether a part of a name starts with word.
func named(word, name string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), func(part string) bool { return strings.HasPrefix(part, word) }) ||
		strings.HasPrefix(name, word)
}

func inOrder(word, have string) bool {
	rest := []rune(word)
	for _, r := range have {
		if len(rest) > 0 && r == rest[0] {
			rest = rest[1:]
		}
	}
	return len(rest) == 0
}
