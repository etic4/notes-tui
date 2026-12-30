package search

import (
	"bytes"
	"unicode"
	"unicode/utf8"

	"notes-tui/internal/core"
)

// exactMatcher cherche la saisie telle quelle, même au milieu d'un mot.
type exactMatcher struct {
	text   []byte
	mode   folding
	buffer []byte
}

func newExactMatcher(text string, mode folding) *exactMatcher {
	return &exactMatcher{text: appendFolded(nil, text, mode), mode: mode}
}

func (matcher *exactMatcher) match(note core.Note) (rank, bool) {
	matcher.buffer = appendFolded(matcher.buffer[:0], note.Title, matcher.mode)
	if start, found := matcher.find(matcher.buffer, 0); found {
		return rank{tier: tierTitle, cost: matcher.titleCost(start)}, true
	}
	matcher.buffer = appendFolded(matcher.buffer[:0], note.Body, matcher.mode)
	_, found := matcher.find(matcher.buffer, 0)
	return rank{tier: tierBody}, found
}

// titleCost place d'abord le titre identique à la saisie, puis ceux qui
// commencent par elle.
func (matcher *exactMatcher) titleCost(start int) int {
	switch {
	case len(matcher.buffer) == len(matcher.text):
		return 0
	case start == 0:
		return 1
	default:
		return 2
	}
}

// find renvoie la première correspondance à partir d'une position.
func (matcher *exactMatcher) find(content []byte, from int) (int, bool) {
	if len(matcher.text) == 0 { // La saisie n'était qu'un accent isolé.
		return 0, false
	}
	for {
		offset := bytes.Index(content[from:], matcher.text)
		if offset < 0 {
			return 0, false
		}
		start := from + offset
		if !cutsAnAccent(content, start+len(matcher.text)) {
			return start, true
		}
		from = start + 1
	}
}

// cutsAnAccent indique qu'un accent suit la position donnée. En recherche
// stricte, « e » ne doit pas correspondre au début d'un « é ».
func cutsAnAccent(content []byte, position int) bool {
	if position >= len(content) || content[position] < utf8.RuneSelf {
		return false
	}
	next, _ := utf8.DecodeRune(content[position:])
	return unicode.Is(unicode.Mn, next)
}

func (matcher *exactMatcher) highlight(note core.Note) core.Highlights {
	return core.Highlights{Title: matcher.findAll(note.Title), Body: matcher.findAll(note.Body)}
}

func (matcher *exactMatcher) findAll(text string) []core.TextSpan {
	folded := foldWithOrigins(text, matcher.mode)
	var spans []core.TextSpan
	position := 0
	for {
		start, found := matcher.find(folded.content, position)
		if !found {
			return mergeSpans(spans)
		}
		position = start + len(matcher.text)
		spans = append(spans, folded.originalSpan(start, position))
	}
}
