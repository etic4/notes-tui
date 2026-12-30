package search

import (
	"bytes"
	"unicode/utf8"

	"notes-tui/internal/core"
)

// shortWordLength : en dessous de trois lettres, une correspondance
// dispersée ne veut plus rien dire. « ab » se trouverait dans « arbre ».
const shortWordLength = 2

// wordMatch situe un mot saisi dans une ligne. Un coût nul signifie : mot
// identique. Les positions sont en octets.
type wordMatch struct {
	start, end   int // Le mot de la ligne.
	cost         int
	isContiguous bool
	offset       int // Début des lettres trouvées, si elles se suivent.
}

// lineMatch situe la meilleure ligne d'un texte.
type lineMatch struct {
	start, end int
	cost       int
}

// findBestLine cherche la ligne où tous les mots saisis se trouvent avec le
// coût le plus faible. À égalité, la première l'emporte.
func findBestLine(content []byte, words [][]byte) (lineMatch, bool) {
	var best lineMatch
	found := false
	for start := 0; start < len(content); {
		end := len(content)
		if length := bytes.IndexByte(content[start:], '\n'); length >= 0 {
			end = start + length
		}
		cost, matches := lineCost(content[start:end], words)
		if matches && (!found || cost < best.cost) {
			best = lineMatch{start: start, end: end, cost: cost}
			found = true
		}
		if found && best.cost == 0 {
			break
		}
		start = end + 1
	}
	return best, found
}

func lineCost(line []byte, words [][]byte) (int, bool) {
	total := 0
	for _, word := range words {
		match, found := findBestWord(line, word)
		if !found {
			return 0, false
		}
		total += match.cost
	}
	return total, true
}

// findBestWord cherche le mot de la ligne le plus proche du mot saisi.
func findBestWord(line, typed []byte) (wordMatch, bool) {
	var best wordMatch
	found := false
	for start, end := nextWord(line, 0); start < end; start, end = nextWord(line, end) {
		match, matches := compareWords(line[start:end], typed)
		if !matches || (found && match.cost >= best.cost) {
			continue
		}
		match.start, match.end = start, end
		best, found = match, true
		if best.cost == 0 {
			break
		}
	}
	return best, found
}

// compareWords compare un mot du texte au mot saisi. Des lettres qui se
// suivent sont acceptées dans un mot de n'importe quelle longueur : le
// japonais, par exemple, n'a pas d'espaces. Des lettres dispersées ne le sont
// que dans un mot de longueur voisine, sinon presque tout correspondrait.
func compareWords(word, typed []byte) (wordMatch, bool) {
	const (
		costInsideWord = 2
		costPerGap     = 3
	)
	if len(word) < len(typed) {
		return wordMatch{}, false
	}
	if offset := bytes.Index(word, typed); offset >= 0 {
		cost := letterCount(word) - letterCount(typed)
		if offset > 0 {
			cost += costInsideWord
		}
		return wordMatch{cost: cost, isContiguous: true, offset: offset}, true
	}
	typedLength := letterCount(typed)
	if typedLength <= shortWordLength {
		return wordMatch{}, false
	}
	pieces, found := scatteredLetters(word, typed, nil)
	if !found {
		return wordMatch{}, false
	}
	wordLength := letterCount(word)
	if wordLength > 2*typedLength+3 {
		return wordMatch{}, false
	}
	cost := wordLength - typedLength + costPerGap*(pieces-1)
	if word[0] != typed[0] {
		cost += costInsideWord
	}
	return wordMatch{cost: cost}, true
}

// scatteredLetters retrouve les lettres saisies dans l'ordre, et compte les
// morceaux qu'elles forment. visit, s'il existe, reçoit chaque lettre.
func scatteredLetters(word, typed []byte, visit func(core.TextSpan)) (pieces int, found bool) {
	typedIndex := 0
	previousEnd := -1
	for index := 0; index < len(word) && typedIndex < len(typed); {
		size := letterSize(word[index:])
		if bytes.HasPrefix(typed[typedIndex:], word[index:index+size]) {
			if index != previousEnd {
				pieces++
			}
			previousEnd = index + size
			typedIndex += size
			if visit != nil {
				visit(core.TextSpan{Start: index, End: index + size})
			}
		}
		index += size
	}
	return pieces, typedIndex == len(typed)
}

// letters renvoie la position, dans la ligne, des lettres trouvées.
func (match wordMatch) letters(line, typed []byte) []core.TextSpan {
	if match.isContiguous {
		start := match.start + match.offset
		return []core.TextSpan{{Start: start, End: start + len(typed)}}
	}
	var spans []core.TextSpan
	scatteredLetters(line[match.start:match.end], typed, func(letter core.TextSpan) {
		spans = append(spans, core.TextSpan{Start: match.start + letter.Start, End: match.start + letter.End})
	})
	return spans
}

// nextWord renvoie le prochain mot à partir d'une position. Les deux bornes
// sont égales quand il n'y en a plus.
func nextWord(content []byte, from int) (start, end int) {
	start = from
	for start < len(content) && !isWordByte[content[start]] {
		start++
	}
	end = start
	for end < len(content) && isWordByte[content[end]] {
		end++
	}
	return start, end
}

// isWordByte reconnaît les lettres et les chiffres. Tout caractère hors ASCII
// compte comme une lettre : les accents ont déjà été retirés.
var isWordByte = buildWordBytes()

func buildWordBytes() [256]bool {
	var table [256]bool
	for value := range table {
		isDigit := '0' <= value && value <= '9'
		isLetter := 'a' <= value && value <= 'z'
		table[value] = isDigit || isLetter || value >= utf8.RuneSelf
	}
	return table
}

func letterSize(text []byte) int {
	if text[0] < utf8.RuneSelf {
		return 1
	}
	_, size := utf8.DecodeRune(text)
	return size
}

func letterCount(word []byte) int {
	return utf8.RuneCount(word)
}
