package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// hint est un rappel de touche, affiché sur la dernière ligne.
type hint struct {
	key   string
	label string
}

func renderHints(hints []hint) string {
	parts := make([]string, len(hints))
	for index, item := range hints {
		parts[index] = styleKey.Render(item.key) + " " + item.label
	}
	return strings.Join(parts, "   ")
}

// startCursor lance le clignotement du curseur.
func startCursor() tea.Msg {
	return textinput.Blink()
}

// capitalize met une majuscule au début d'un message.
func capitalize(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return text
	}
	return string(unicode.ToUpper(first)) + text[size:]
}
