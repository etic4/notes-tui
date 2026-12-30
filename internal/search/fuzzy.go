package search

import (
	"strings"

	"github.com/sahilm/fuzzy"

	"notes-tui/internal/core"
)

// fuzzyMatcher tolère des lettres manquantes. Chaque mot saisi doit
// correspondre à un mot du titre, ou à un mot d'une même ligne du contenu.
// À défaut, les lettres peuvent être dispersées dans le titre : « rbt »
// trouve « Réunion budget trimestre ».
type fuzzyMatcher struct {
	words   [][]byte
	letters string // Tous les mots, sans espaces.
	buffer  []byte
}

// newFuzzyMatcher renvoie faux si la saisie ne contient aucun mot, comme « ++ ».
func newFuzzyMatcher(text string) (*fuzzyMatcher, bool) {
	matcher := &fuzzyMatcher{}
	folded := appendFolded(nil, text, foldLoosely)
	for start, end := nextWord(folded, 0); start < end; start, end = nextWord(folded, end) {
		matcher.words = append(matcher.words, folded[start:end])
		matcher.letters += string(folded[start:end])
	}
	return matcher, len(matcher.words) > 0
}

func (matcher *fuzzyMatcher) match(note core.Note) (rank, bool) {
	matcher.buffer = appendFolded(matcher.buffer[:0], note.Title, foldLoosely)
	if line, found := findBestLine(matcher.buffer, matcher.words); found {
		return rank{tier: tierTitle, cost: line.cost}, true
	}
	// Le titre est gardé à part : le contenu va occuper le même buffer.
	scattered, hasScattered := matcher.matchScattered(string(matcher.buffer))

	matcher.buffer = appendFolded(matcher.buffer[:0], note.Body, foldLoosely)
	if line, found := findBestLine(matcher.buffer, matcher.words); found {
		return rank{tier: tierBody, cost: line.cost}, true
	}
	return rank{tier: tierScatteredTitle, cost: -scattered.Score}, hasScattered
}

// matchScattered cherche des lettres dispersées dans un titre. Un score
// négatif signifie qu'elles s'y trouvent par hasard.
func (matcher *fuzzyMatcher) matchScattered(foldedTitle string) (fuzzy.Match, bool) {
	matches := fuzzy.FindNoSort(matcher.letters, []string{foldedTitle})
	if len(matches) == 0 || matches[0].Score <= 0 {
		return fuzzy.Match{}, false
	}
	return matches[0], true
}

func (matcher *fuzzyMatcher) highlight(note core.Note) core.Highlights {
	title := foldWithOrigins(note.Title, foldLoosely)
	body := foldWithOrigins(note.Body, foldLoosely)
	highlights := core.Highlights{
		Title: matcher.highlightBestLine(title),
		Body:  matcher.highlightBestLine(body),
	}
	if highlights.Title == nil && highlights.Body == nil {
		highlights.Title = matcher.highlightScattered(title)
	}
	return highlights
}

func (matcher *fuzzyMatcher) highlightBestLine(folded foldedText) []core.TextSpan {
	line, found := findBestLine(folded.content, matcher.words)
	if !found {
		return nil
	}
	var spans []core.TextSpan
	for _, word := range matcher.words {
		match, _ := findBestWord(folded.content[line.start:line.end], word)
		for _, letters := range match.letters(folded.content[line.start:line.end], word) {
			spans = append(spans, folded.originalSpan(line.start+letters.Start, line.start+letters.End))
		}
	}
	return mergeSpans(spans)
}

func (matcher *fuzzyMatcher) highlightScattered(title foldedText) []core.TextSpan {
	match, found := matcher.matchScattered(string(title.content))
	if !found {
		return nil
	}
	var spans []core.TextSpan
	for _, index := range match.MatchedIndexes {
		spans = append(spans, title.originalSpan(index, index+1))
	}
	return mergeSpans(spans)
}

// isBlank indique une saisie sans rien à chercher.
func isBlank(text string) bool {
	return strings.TrimSpace(text) == ""
}
