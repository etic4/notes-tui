package core

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// ligatureReplacer remplace les ligatures que la décomposition Unicode
// laisse intactes, pour que « Œuvre » se range à la lettre O.
var ligatureReplacer = strings.NewReplacer("œ", "oe", "æ", "ae", "ß", "ss")

// SortKey transforme un texte en clé de tri : sans majuscules ni accents.
// Sans elle, « Été » se rangerait après « Zoo ».
func SortKey(text string) string {
	var key strings.Builder
	decomposed := norm.NFD.String(strings.ToLower(text))
	for _, character := range decomposed {
		isAccent := unicode.Is(unicode.Mn, character)
		if !isAccent {
			key.WriteRune(character)
		}
	}
	return ligatureReplacer.Replace(key.String())
}

// cleanName prépare un titre ou un nom de carnet : une seule ligne, sans
// caractère de contrôle, sans espaces superflus.
func cleanName(name string) string {
	withoutControls := strings.Map(func(character rune) rune {
		if unicode.IsControl(character) {
			return ' '
		}
		return character
	}, name)
	singleSpaced := strings.Join(strings.Fields(withoutControls), " ")
	return norm.NFC.String(singleSpaced)
}

// cleanBody uniformise les fins de ligne et ne garde que du texte valide.
func cleanBody(body string) string {
	body = strings.ToValidUTF8(body, "\uFFFD")
	body = strings.ReplaceAll(body, "\r\n", "\n")
	return strings.ReplaceAll(body, "\r", "\n")
}
