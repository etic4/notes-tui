package tui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// printable retire les caractères de contrôle. Une note collée depuis le web
// ne peut donc pas envoyer de commandes cachées au terminal.
func printable(text string) string {
	text = strings.ReplaceAll(text, "\t", "    ")
	return strings.Map(func(character rune) rune {
		if character != '\n' && unicode.IsControl(character) {
			return -1
		}
		return character
	}, text)
}

// fit donne exactement la largeur voulue à une ligne, en coupant ou en
// complétant avec des espaces.
func fit(line string, width int) string {
	if width <= 0 {
		return ""
	}
	line = ansi.Truncate(line, width, "…")
	return line + strings.Repeat(" ", max(0, width-ansi.StringWidth(line)))
}

// fitBetween place un texte à gauche et un autre à droite d'une même ligne.
func fitBetween(left, right string, width int) string {
	rightWidth := ansi.StringWidth(right)
	if rightWidth >= width {
		return fit(left, width)
	}
	return fit(left, width-rightWidth) + right
}

// wrapLines coupe un texte à la largeur voulue. Elle s'arrête après limit
// lignes, pour ne pas mettre en page un long texte dont on ne voit que le
// début. Une limite nulle signifie : tout le texte.
func wrapLines(text string, width, limit int) []string {
	var lines []string
	for paragraph := range strings.SplitSeq(printable(text), "\n") {
		wrapped := ansi.Wrap(paragraph, max(1, width), "")
		lines = append(lines, strings.Split(wrapped, "\n")...)
		if limit > 0 && len(lines) >= limit {
			return lines[:limit]
		}
	}
	return lines
}
