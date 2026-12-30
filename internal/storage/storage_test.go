package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"notes-tui/internal/core"
)

var testKey = bytes.Repeat([]byte{7}, 32)

func openLibrary(t testing.TB, path string) *core.Library {
	t.Helper()
	database, err := Open(context.Background(), path, testKey)
	if err != nil {
		t.Fatal(err)
	}
	library := core.NewLibrary(database)
	t.Cleanup(func() { library.Close() })
	return library
}

func must[T any](t testing.TB) func(T, error) T {
	return func(value T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

func titles(notes []core.NoteSummary) []string {
	var result []string
	for _, note := range notes {
		result = append(result, note.Title)
	}
	return result
}

func TestContentSurvivesReopeningAndIsEncrypted(t *testing.T) {
	ctx := context.Background()
	// Un chemin piégeux : espace, accent, et signes réservés des adresses.
	directory := filepath.Join(t.TempDir(), "mes notes é ?#%20")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "notes.db")

	library := openLibrary(t, path)
	notebookID := must[core.NotebookID](t)(library.CreateNotebook(ctx, "Carnet-secret"))
	noteID := must[core.NoteID](t)(library.CreateNote(ctx, notebookID, "Titre-secret"))
	if err := library.SaveNote(ctx, noteID, "Titre-secret", "Contenu-secret"); err != nil {
		t.Fatal(err)
	}
	library.Close()

	entries, _ := os.ReadDir(directory)
	if len(entries) != 1 {
		t.Errorf("fichiers inattendus : %v", entries)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, readable := range []string{"SQLite format", "secret", "notebooks"} {
		if bytes.Contains(content, []byte(readable)) {
			t.Errorf("%q est lisible dans le fichier", readable)
		}
	}
	information, _ := os.Stat(path)
	if information.Mode().Perm() != 0o600 {
		t.Errorf("droits trop larges : %v", information.Mode())
	}

	note := must[core.Note](t)(openLibrary(t, path).Note(ctx, noteID))
	if note.Body != "Contenu-secret" {
		t.Errorf("contenu relu : %q", note.Body)
	}
}

func TestWrongKeyLeavesTheFileUntouched(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "notes.db")
	openLibrary(t, path).Close()
	before, _ := os.ReadFile(path)

	wrongKey := bytes.Repeat([]byte{8}, 32)
	_, err := Open(ctx, path, wrongKey)
	if !errors.Is(err, ErrUnreadable) {
		t.Errorf("erreur inattendue : %v", err)
	}
	if strings.Contains(fmt.Sprint(err), "0808") {
		t.Error("le message d'erreur révèle la clé")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Error("la base a été modifiée")
	}
}

func TestNotesAreSorted(t *testing.T) {
	ctx := context.Background()
	library := openLibrary(t, filepath.Join(t.TempDir(), "notes.db"))
	notebookID := must[core.NotebookID](t)(library.CreateNotebook(ctx, "Carnet"))
	for _, title := range []string{"Zoo", "été", "Abricot"} {
		must[core.NoteID](t)(library.CreateNote(ctx, notebookID, title))
	}
	list := func(order core.SortOrder) []core.NoteSummary {
		return must[[]core.NoteSummary](t)(library.Notes(ctx, core.NoteQuery{NotebookID: notebookID, Order: order}))
	}
	byTitle := list(core.SortByTitle)
	if got := titles(byTitle); !slices.Equal(got, []string{"Abricot", "été", "Zoo"}) {
		t.Errorf("tri A-Z : %v", got)
	}
	if got := titles(list(core.SortByDate)); !slices.Equal(got, []string{"Abricot", "été", "Zoo"}) {
		t.Errorf("tri par date : %v", got)
	}
	if err := library.SetNotePriority(ctx, byTitle[2], core.PriorityHigh); err != nil {
		t.Fatal(err)
	}
	if got := titles(list(core.SortByPriority)); !slices.Equal(got, []string{"Zoo", "Abricot", "été"}) {
		t.Errorf("tri par priorité : %v", got)
	}
}

func TestNotebookRules(t *testing.T) {
	ctx := context.Background()
	library := openLibrary(t, filepath.Join(t.TempDir(), "notes.db"))
	var events []core.EventKind
	library.Events.Subscribe(func(event core.Event) { events = append(events, event.Kind) })

	id := must[core.NotebookID](t)(library.CreateNotebook(ctx, "Travail"))
	if _, err := library.CreateNotebook(ctx, " Travail "); !errors.Is(err, core.ErrNotebookExists) {
		t.Errorf("doublon accepté : %v", err)
	}
	if _, err := library.CreateNotebook(ctx, "  "); !errors.Is(err, core.ErrEmptyName) {
		t.Errorf("nom vide accepté : %v", err)
	}
	other := must[core.NotebookID](t)(library.CreateNotebook(ctx, "Maison"))
	if err := library.RenameNotebook(ctx, other, "Travail"); !errors.Is(err, core.ErrNotebookExists) {
		t.Errorf("renommage en doublon accepté : %v", err)
	}
	noteID := must[core.NoteID](t)(library.CreateNote(ctx, id, "Note"))
	if err := library.DeleteNotebook(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := library.Note(ctx, noteID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("la note a survécu à son carnet : %v", err)
	}
	if _, err := library.CreateNote(ctx, id, "Orpheline"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("note créée dans un carnet absent : %v", err)
	}
	expected := []core.EventKind{core.EventNotebookCreated, core.EventNotebookCreated, core.EventNoteCreated, core.EventNotebookDeleted}
	if !slices.Equal(events, expected) {
		t.Errorf("événements : %v", events)
	}
}

// fillLibrary crée un grand carnet, en une transaction pour aller vite.
func fillLibrary(b *testing.B, database *Database, count int) core.NotebookID {
	ctx := context.Background()
	notebookID := must[core.NotebookID](b)(core.NewLibrary(database).CreateNotebook(ctx, "Grand carnet"))
	body := strings.Repeat("quelques mots de texte pour remplir la note ", 30)
	transaction, err := database.connection.Begin()
	if err != nil {
		b.Fatal(err)
	}
	for index := range count {
		title := fmt.Sprintf("Note numéro %d", index)
		_, err := transaction.Exec(`INSERT INTO notes (notebook_id, title, sort_key, priority, created_at, updated_at, body)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, notebookID, title, core.SortKey(title), index%4, index, index, body)
		if err != nil {
			b.Fatal(err)
		}
	}
	if err := transaction.Commit(); err != nil {
		b.Fatal(err)
	}
	return notebookID
}

func BenchmarkTenThousandNotes(b *testing.B) {
	ctx := context.Background()
	path := filepath.Join(b.TempDir(), "notes.db")
	database, err := Open(ctx, path, testKey)
	if err != nil {
		b.Fatal(err)
	}
	notebookID := fillLibrary(b, database, 10_000)
	library := core.NewLibrary(database)
	defer library.Close()

	for _, order := range []core.SortOrder{core.SortByDate, core.SortByTitle, core.SortByPriority} {
		b.Run("Lister/"+order.Label(), func(b *testing.B) {
			for b.Loop() {
				must[[]core.NoteSummary](b)(library.Notes(ctx, core.NoteQuery{NotebookID: notebookID, Order: order}))
			}
		})
	}
	b.Run("Lire", func(b *testing.B) {
		for b.Loop() {
			must[core.Note](b)(library.Note(ctx, 5_000))
		}
	})
	b.Run("Enregistrer", func(b *testing.B) {
		revision := 0
		for b.Loop() {
			revision++
			if err := library.SaveNote(ctx, 5_000, "Note", fmt.Sprintf("révision %d", revision)); err != nil {
				b.Fatal(err)
			}
		}
	})
}
