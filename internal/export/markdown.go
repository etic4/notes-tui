package export

import (
	"bytes"
	"context"
	"strings"

	"notes-tui/internal/core"
)

// Markdown écrit le titre, puis le contenu tel quel.
type Markdown struct{}

var _ core.ExportFormat = Markdown{}

func (Markdown) Name() string      { return "markdown" }
func (Markdown) Extension() string { return ".md" }

// Render ne peut pas échouer.
func (Markdown) Render(_ context.Context, document core.ExportDocument) ([]byte, error) {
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
	return content.Bytes(), nil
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
