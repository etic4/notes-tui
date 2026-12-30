package export

import (
	"bytes"
	"fmt"
	"strings"
	"time"
	"unicode"

	"notes-tui/internal/core"
)

// writeMetadata écrit un en-tête YAML, que lisent Obsidian, Hugo ou Pandoc.
func writeMetadata(content *bytes.Buffer, document core.ExportDocument) {
	note := document.Note
	content.WriteString("---\n")
	fmt.Fprintf(content, "title: %s\n", quoteYAML(note.Title))
	fmt.Fprintf(content, "notebook: %s\n", quoteYAML(document.NotebookName))
	fmt.Fprintf(content, "priority: %s\n", quoteYAML(note.Priority.Label()))
	fmt.Fprintf(content, "created: %s\n", note.CreatedAt.Format(time.RFC3339))
	fmt.Fprintf(content, "updated: %s\n", note.UpdatedAt.Format(time.RFC3339))
	content.WriteString("---\n")
}

// quoteYAML met toujours un texte entre guillemets. Sans eux, « true »
// deviendrait un booléen et « a: b » une structure.
func quoteYAML(text string) string {
	var quoted strings.Builder
	quoted.WriteByte('"')
	for _, character := range text {
		switch {
		case character == '"' || character == '\\':
			quoted.WriteByte('\\')
			quoted.WriteRune(character)
		case mustBeEscaped(character):
			fmt.Fprintf(&quoted, `\u%04X`, character)
		default:
			quoted.WriteRune(character)
		}
	}
	quoted.WriteByte('"')
	return quoted.String()
}

// mustBeEscaped reconnaît les caractères que YAML interdit, ou prend pour une
// fin de ligne. Tous tiennent sur quatre chiffres.
func mustBeEscaped(character rune) bool {
	switch character {
	case '\u2028', '\u2029', '\ufeff', '\ufffe', '\uffff':
		return true
	}
	return unicode.IsControl(character)
}
