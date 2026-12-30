package export

import (
	"bytes"
	"strings"
)

// Markdown écrit le titre, puis le contenu tel quel.
type Markdown struct{}

var _ Format = Markdown{}

func (Markdown) Name() string      { return "markdown" }
func (Markdown) Extension() string { return ".md" }

func (Markdown) Render(document Document) []byte {
	var content bytes.Buffer
	if document.HasMetadata {
		writeMetadata(&content, document)
		content.WriteString("\n")
	}
	body := strings.TrimRight(document.Note.Body, "\n")
	if !startsWithMainHeading(body) {
		content.WriteString("# " + document.Note.Title + "\n")
		if body != "" {
			content.WriteString("\n")
		}
	}
	if body != "" {
		content.WriteString(body + "\n")
	}
	return content.Bytes()
}

// startsWithMainHeading indique que le contenu a déjà son titre de niveau 1,
// écrit « # Titre » ou souligné par des signes égal.
func startsWithMainHeading(body string) bool {
	first, rest, _ := strings.Cut(strings.TrimLeft(body, "\n"), "\n")
	second, _, _ := strings.Cut(rest, "\n")

	withoutIndent := strings.TrimLeft(first, " ")
	if indent := len(first) - len(withoutIndent); indent > 3 {
		return false // Quatre espaces annoncent du code.
	}
	if after, hasMark := strings.CutPrefix(withoutIndent, "#"); hasMark {
		return after == "" || after[0] == ' ' || after[0] == '\t'
	}
	underline := strings.TrimSpace(second)
	isUnderlined := underline != "" && strings.Trim(underline, "=") == ""
	return isUnderlined && strings.TrimSpace(first) != ""
}
