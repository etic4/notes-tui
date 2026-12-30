package plugins

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"notes-tui/internal/core"
)

func (shop *workshop) loadExample(name string) {
	shop.t.Helper()
	source, err := os.ReadFile(filepath.Join("..", "..", "exemples", "plugins", name, mainFileName))
	if err != nil {
		shop.t.Fatal(err)
	}
	shop.load(name, string(source))
}

func TestStatisticsExample(t *testing.T) {
	shop := newWorkshop(t)
	shop.loadExample("statistiques")
	ctx := context.Background()
	command := shop.host.Commands()[0]
	if outcome, err := shop.host.Run(ctx, command, core.PluginPlace{}); err != nil || outcome.Message != "Créez d'abord un carnet" {
		t.Errorf("sans carnet : %+v (%v)", outcome, err)
	}
	notebookID, _ := shop.library.CreateNotebook(ctx, "Travail")
	const noteCount = 1000
	body := strings.Repeat("deux mots\n", 100)
	for index := range noteCount {
		id, err := shop.library.CreateNote(ctx, notebookID, fmt.Sprint("Note ", index))
		if err != nil {
			t.Fatal(err)
		}
		if err := shop.library.SaveNote(ctx, id, "Note", body); err != nil {
			t.Fatal(err)
		}
	}
	outcome, err := shop.host.Run(ctx, command, core.PluginPlace{NotebookID: notebookID})
	if err != nil || outcome.Message != "Travail : 1000 notes, 200000 mots" {
		t.Errorf("message %q (%v)", outcome.Message, err)
	}
}

func TestJournalExample(t *testing.T) {
	shop := newWorkshop(t)
	shop.loadExample("journal")
	ctx := context.Background()
	command := shop.host.Commands()[0]
	if outcome, err := shop.host.Run(ctx, command, core.PluginPlace{}); err != nil || !strings.Contains(outcome.Message, "« Journal »") {
		t.Errorf("sans carnet : %+v (%v)", outcome, err)
	}
	if _, err := shop.library.CreateNotebook(ctx, "Journal"); err != nil {
		t.Fatal(err)
	}
	first, err := shop.host.Run(ctx, command, core.PluginPlace{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := shop.host.Run(ctx, command, core.PluginPlace{})
	if err != nil || first.OpenNote == 0 || first.OpenNote != second.OpenNote {
		t.Errorf("notes ouvertes : %d puis %d (%v)", first.OpenNote, second.OpenNote, err)
	}
	if note, err := shop.library.Note(ctx, first.OpenNote); err != nil || note.Title != shop.host.now().Format(dayFormat) {
		t.Errorf("titre %q (%v)", note.Title, err)
	}
}
