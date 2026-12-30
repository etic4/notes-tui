package export

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	// maximumNameLength est la limite de Linux, en octets. Celles de FAT32 et
	// d'exFAT, en caractères, sont alors respectées aussi.
	maximumNameLength = 255
	// fallbackName remplace un titre dont il ne reste rien.
	fallbackName = "sans titre"
)

// uniqueNames attribue les noms d'un dossier. Deux noms qui ne diffèrent que
// par les majuscules sont des doublons : FAT32 et exFAT les confondent.
type uniqueNames struct {
	extension string
	taken     map[string]bool
	// nextNumber évite de recompter depuis 2 quand mille notes portent le
	// même titre.
	nextNumber map[string]int
}

func newUniqueNames(extension string) *uniqueNames {
	return &uniqueNames{extension: extension, taken: map[string]bool{}, nextNumber: map[string]int{}}
}

// assign renvoie un nom de fichier libre, tiré du titre. Un doublon reçoit un
// numéro : « Titre (2).md ».
func (names *uniqueNames) assign(title string) string {
	base := safeName(title)
	baseKey := comparisonKey(base)
	for number := max(1, names.nextNumber[baseKey]); ; number++ {
		suffix := names.extension
		if number > 1 {
			suffix = fmt.Sprintf(" (%d)%s", number, names.extension)
		}
		name := truncateName(base, maximumNameLength-len(suffix)) + suffix
		key := comparisonKey(name)
		if !names.taken[key] {
			names.taken[key] = true
			names.nextNumber[baseKey] = number + 1
			return name
		}
	}
}

func comparisonKey(name string) string {
	return strings.ToLower(strings.ToUpper(norm.NFC.String(name)))
}

// safeName transforme un titre en nom valable sur Linux, FAT32 et exFAT.
func safeName(title string) string {
	replaced := strings.Map(func(character rune) rune {
		switch {
		case strings.ContainsRune(`/\:*?"<>|`, character):
			return '-'
		case unicode.IsControl(character), isInvisibleDirection(character):
			return -1
		default:
			return character
		}
	}, strings.ToValidUTF8(title, ""))
	name := truncateName(norm.NFC.String(replaced), maximumNameLength)
	// Un tiret au début passerait pour une option dans un terminal.
	name = strings.TrimLeft(name, " .-")
	if name == "" {
		return fallbackName
	}
	if isReservedName(name) {
		return "_" + name
	}
	return name
}

// isInvisibleDirection reconnaît les caractères qui inversent le sens de
// lecture. Ils peuvent faire passer un nom de fichier pour un autre.
func isInvisibleDirection(character rune) bool {
	return unicode.Is(unicode.Bidi_Control, character)
}

// truncateName raccourcit un nom sans couper un caractère, et retire les
// signes finaux que FAT32 et exFAT n'acceptent pas ou qui n'apportent rien.
func truncateName(name string, maximumLength int) string {
	if len(name) > maximumLength {
		end := maximumLength
		for end > 0 && !utf8.RuneStart(name[end]) {
			end--
		}
		name = name[:end]
	}
	return strings.TrimRight(name, " .-")
}

// isReservedName reconnaît les noms que Windows garde pour ses périphériques,
// même suivis d'une extension.
func isReservedName(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.ToUpper(strings.TrimSpace(stem))
	switch stem {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	number, isPort := strings.CutPrefix(stem, "COM")
	if !isPort {
		number, isPort = strings.CutPrefix(stem, "LPT")
	}
	return isPort && utf8.RuneCountInString(number) == 1 && strings.Contains("0123456789¹²³", number)
}
