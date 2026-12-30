package export

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"notes-tui/internal/core"
)

func renderNote(title, body string, hasMetadata bool) string {
	date := time.Date(2026, 12, 30, 21, 0, 0, 0, time.FixedZone("", 3600))
	note := core.Note{Body: body, NoteSummary: core.NoteSummary{
		Title: title, Priority: core.PriorityHigh, CreatedAt: date, UpdatedAt: date.Add(time.Hour),
	}}
	document := core.ExportDocument{Note: note, NotebookName: title, HasMetadata: hasMetadata}
	content, _ := Markdown{}.Render(context.Background(), document)
	return string(content)
}

func TestHeadingAndFinalNewline(t *testing.T) {
	cases := []struct{ body, expected string }{
		{"", "# T\n"},
		{"texte", "# T\n\ntexte\n"},
		{"texte  \n\n\n", "# T\n\ntexte  \n"},
		{"# Déjà là\nsuite", "# Déjà là\nsuite\n"},
		{"\n  # Déjà là", "\n  # Déjà là\n"},
		{"Déjà là\n===\nsuite", "Déjà là\n===\nsuite\n"},
		{"## Niveau deux", "# T\n\n## Niveau deux\n"},
		{"#étiquette", "# T\n\n#étiquette\n"},
		{"    # du code", "# T\n\n    # du code\n"},
		{"---\nligne", "# T\n\n---\nligne\n"},
		{"```\n\tcode\n```", "# T\n\n```\n\tcode\n```\n"},
	}
	for _, item := range cases {
		if content := renderNote("T", item.body, false); content != item.expected {
			t.Errorf("%q devient %q, attendu %q", item.body, content, item.expected)
		}
	}
}

// Les en-têtes sont relus avec un vrai analyseur YAML.
func TestMetadataSurvivesAnyTitle(t *testing.T) {
	titles := []string{
		"Réunion d'été", "true", "null", "---", "12", "2026-12-30", "a: b", "a #b", "- liste", "[x]", "{y}",
		`dit "oui" \ non`, "deux\nlignes\r\n", "tab\tici", "* & ! | > % @ `", "\u2028\u2029\u0085\ufeff\x00\x7f\x1b", "日本 🎉", "", " espaces ",
	}
	for _, title := range titles {
		content := renderNote(title, "---\ntexte", true)
		parts := strings.SplitN(content, "---\n", 3)
		if len(parts) != 3 || parts[0] != "" {
			t.Errorf("%q : en-tête mal délimité :\n%s", title, content)
			continue
		}
		var metadata struct {
			Title, Notebook, Priority string
			Created, Updated          time.Time
		}
		decoder := yaml.NewDecoder(strings.NewReader(parts[1]))
		decoder.KnownFields(true)
		if err := decoder.Decode(&metadata); err != nil {
			t.Errorf("%q : %v", title, err)
			continue
		}
		if metadata.Title != title || metadata.Notebook != title || metadata.Priority != "haute" {
			t.Errorf("%q relu : %+v", title, metadata)
		}
		if metadata.Updated.Sub(metadata.Created) != time.Hour {
			t.Errorf("dates relues : %v et %v", metadata.Created, metadata.Updated)
		}
	}
}
