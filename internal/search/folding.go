package search

import (
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"notes-tui/internal/core"
)

// folding dit comment simplifier un texte avant de le comparer.
type folding int

const (
	// foldLoosely retire les majuscules et les accents, et sépare les ligatures.
	foldLoosely folding = iota
	// foldStrictly garde tout. Seule l'écriture des accents est uniformisée :
	// « é » peut être codé en un caractère, ou en un « e » suivi d'un accent.
	foldStrictly
)

// looseReplacements complète la décomposition Unicode, qui laisse ces
// caractères intacts. L'apostrophe et les espaces typographiques sont
// rarement ceux que l'on tape.
var looseReplacements = map[rune]string{
	'œ': "oe", 'æ': "ae", 'ß': "ss",
	'’':      "'",
	'\u00a0': " ", '\u202f': " ",
}

// cachedRunes couvre les alphabets latins : leurs formes simplifiées sont
// calculées une seule fois, au démarrage.
const cachedRunes = 0x250

var (
	looseCache  = buildCache(looseForm)
	strictCache = buildCache(strictForm)
)

func buildCache(computeForm func(rune) string) [cachedRunes]string {
	var cache [cachedRunes]string
	for character := range rune(cachedRunes) {
		cache[character] = computeForm(character)
	}
	return cache
}

// strictForm sépare une lettre de ses accents, sans rien retirer.
func strictForm(character rune) string {
	return norm.NFD.String(string(character))
}

// looseForm retire les accents et la majuscule d'un caractère. Elle est vide
// pour un accent isolé.
func looseForm(character rune) string {
	var form []rune
	for _, part := range norm.NFD.String(string(unicode.ToLower(character))) {
		if !unicode.Is(unicode.Mn, part) {
			form = append(form, part)
		}
	}
	if len(form) == 1 {
		if replacement, exists := looseReplacements[form[0]]; exists {
			return replacement
		}
	}
	return string(form)
}

func foldRune(character rune, mode folding) string {
	isCached := character < cachedRunes
	switch {
	case mode == foldStrictly && isCached:
		return strictCache[character]
	case mode == foldStrictly:
		return strictForm(character)
	case isCached:
		return looseCache[character]
	default:
		return looseForm(character)
	}
}

// appendFolded ajoute la forme simplifiée du texte à buffer. Réutiliser le
// même buffer évite une allocation par note.
func appendFolded(buffer []byte, text string, mode folding) []byte {
	for index := 0; index < len(text); {
		if character := text[index]; character < utf8.RuneSelf {
			if mode == foldLoosely && 'A' <= character && character <= 'Z' {
				character += 'a' - 'A'
			}
			buffer = append(buffer, character)
			index++
			continue
		}
		character, size := utf8.DecodeRuneInString(text[index:])
		buffer = append(buffer, foldRune(character, mode)...)
		index += size
	}
	return buffer
}

// foldedText est un texte simplifié qui se souvient de l'original. Sa
// longueur peut différer : « é » décomposé perd des octets, « œ » devient « oe ».
type foldedText struct {
	content []byte
	// origins donne, pour chaque octet de content, le caractère d'origine.
	origins []core.TextSpan
}

func foldWithOrigins(text string, mode folding) foldedText {
	folded := foldedText{
		content: make([]byte, 0, len(text)),
		origins: make([]core.TextSpan, 0, len(text)),
	}
	var parts []byte
	for index, character := range text {
		size := utf8.RuneLen(character)
		if character == utf8.RuneError {
			_, size = utf8.DecodeRuneInString(text[index:])
		}
		origin := core.TextSpan{Start: index, End: index + size}
		if unicode.Is(unicode.Mn, character) {
			folded.extendLastOrigin(origin.End)
		}
		parts = appendFolded(parts[:0], text[index:index+size], mode)
		for _, part := range parts {
			folded.content = append(folded.content, part)
			folded.origins = append(folded.origins, origin)
		}
	}
	return folded
}

// extendLastOrigin rattache un accent isolé à la lettre qui le précède, pour
// que les deux soient surlignés ensemble.
func (folded *foldedText) extendLastOrigin(end int) {
	if len(folded.origins) == 0 {
		return
	}
	last := folded.origins[len(folded.origins)-1]
	for index := len(folded.origins) - 1; index >= 0 && folded.origins[index].Start == last.Start; index-- {
		folded.origins[index].End = end
	}
}

// originalSpan convertit une position du texte simplifié en position du texte
// d'origine.
func (folded *foldedText) originalSpan(start, end int) core.TextSpan {
	return core.TextSpan{Start: folded.origins[start].Start, End: folded.origins[end-1].End}
}
