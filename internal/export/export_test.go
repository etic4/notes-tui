package export

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"notes-tui/internal/core"
	"notes-tui/internal/storage"
)

type fixture struct {
	t           testing.TB
	library     *core.Library
	destination string
}

func newFixture(t testing.TB) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notes.db")
	database, err := storage.Open(context.Background(), path, bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	library := core.NewLibrary(database)
	t.Cleanup(func() { library.Close() })
	return &fixture{t: t, library: library, destination: filepath.Join(t.TempDir(), "export")}
}

func (f *fixture) addNotebook(name string, titles ...string) (core.NotebookID, []core.NoteID) {
	f.t.Helper()
	ctx := context.Background()
	notebookID, err := f.library.CreateNotebook(ctx, name)
	if err != nil {
		f.t.Fatal(err)
	}
	var noteIDs []core.NoteID
	for _, title := range titles {
		id, err := f.library.CreateNote(ctx, notebookID, title)
		if err != nil {
			f.t.Fatal(err)
		}
		if err := f.library.SaveNote(ctx, id, title, "contenu de "+title); err != nil {
			f.t.Fatal(err)
		}
		noteIDs = append(noteIDs, id)
	}
	return notebookID, noteIDs
}

func (f *fixture) plan(request core.ExportRequest) core.ExportPlan {
	f.t.Helper()
	request.Directory = f.destination
	plan, err := NewExporter().Plan(context.Background(), f.library, request)
	if err != nil {
		f.t.Fatal(err)
	}
	return plan
}

func (f *fixture) write(plan core.ExportPlan) {
	f.t.Helper()
	count, err := NewExporter().Write(context.Background(), f.library, plan, func(int) {})
	if err != nil || count != len(plan.Files) {
		f.t.Fatalf("%d fichiers écrits sur %d (%v)", count, len(plan.Files), err)
	}
}

// expectTree compare les chemins trouvés. Un dossier finit par « / ».
func (f *fixture) expectTree(expected ...string) {
	f.t.Helper()
	var found []string
	filepath.WalkDir(f.destination, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == f.destination {
			return nil
		}
		relative, _ := filepath.Rel(f.destination, path)
		if entry.IsDir() {
			relative += "/"
		}
		found = append(found, relative)
		return nil
	})
	slices.Sort(expected)
	slices.Sort(found)
	if !slices.Equal(found, expected) {
		f.t.Errorf("fichiers : %q\nattendu : %q", found, expected)
	}
}

func (f *fixture) read(name string) string {
	f.t.Helper()
	content, err := os.ReadFile(filepath.Join(f.destination, name))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(content)
}

func TestSelectedNotesGoStraightToTheDirectory(t *testing.T) {
	f := newFixture(t)
	notebookID, noteIDs := f.addNotebook("Carnet", "Un", "Deux", "un")
	// « un » garde son numéro, même exporté sans « Un ».
	plan := f.plan(core.ExportRequest{NotebookIDs: []core.NotebookID{notebookID}, NoteIDs: noteIDs[1:]})
	f.write(plan)
	f.expectTree("Deux.md", "un (2).md")
	if content := f.read("Deux.md"); content != "# Deux\n\ncontenu de Deux\n" {
		t.Errorf("contenu : %q", content)
	}
	information, _ := os.Stat(filepath.Join(f.destination, "Deux.md"))
	directory, _ := os.Stat(f.destination)
	if information.Mode().Perm() != 0o600 || directory.Mode().Perm() != 0o700 {
		t.Errorf("droits : fichier %v, dossier %v", information.Mode(), directory.Mode())
	}
}

func TestEachNotebookHasItsDirectory(t *testing.T) {
	f := newFixture(t)
	first, _ := f.addNotebook("Travail", "Note")
	f.addNotebook("Non exporté", "Secret")
	second, _ := f.addNotebook("travail", "Note")
	empty, _ := f.addNotebook("Vide")
	f.write(f.plan(core.ExportRequest{NotebookIDs: []core.NotebookID{empty, second, first}, HasMetadata: true}))
	f.expectTree("Travail/", "Travail/Note.md", "travail (2)/", "travail (2)/Note.md", "Vide/")
	if content := f.read("travail (2)/Note.md"); !strings.Contains(content, `notebook: "travail"`) {
		t.Errorf("en-tête : %q", content)
	}
}

func TestExistingFilesAreCountedThenReplaced(t *testing.T) {
	f := newFixture(t)
	notebookID, noteIDs := f.addNotebook("Carnet", "Un", "Deux", "Trois")
	outside := filepath.Join(t.TempDir(), "cible.txt")
	os.Mkdir(f.destination, 0o755)
	os.WriteFile(outside, []byte("intact"), 0o600)
	os.WriteFile(filepath.Join(f.destination, "Un.md"), []byte("ancien"), 0o644)
	os.WriteFile(filepath.Join(f.destination, "autre.txt"), []byte("autre"), 0o644)
	if err := os.Symlink(outside, filepath.Join(f.destination, "Deux.md")); err != nil {
		t.Fatal(err)
	}

	plan := f.plan(core.ExportRequest{NotebookIDs: []core.NotebookID{notebookID}, NoteIDs: noteIDs})
	if plan.ReplacedCount() != 2 {
		t.Errorf("%d fichiers à remplacer", plan.ReplacedCount())
	}
	f.expectTree("Un.md", "Deux.md", "autre.txt") // Préparer n'écrit rien.
	f.write(plan)
	f.expectTree("Un.md", "Deux.md", "Trois.md", "autre.txt")
	if content, _ := os.ReadFile(outside); string(content) != "intact" {
		t.Errorf("le lien a été suivi : %q", content)
	}
	information, _ := os.Lstat(filepath.Join(f.destination, "Deux.md"))
	if !information.Mode().IsRegular() || !strings.Contains(f.read("Un.md"), "contenu de Un") {
		t.Error("les anciens fichiers n'ont pas été remplacés")
	}
}

func TestAFileThatAppearsLateIsNotReplaced(t *testing.T) {
	f := newFixture(t)
	notebookID, noteIDs := f.addNotebook("Carnet", "Un", "Deux")
	plan := f.plan(core.ExportRequest{NotebookIDs: []core.NotebookID{notebookID}, NoteIDs: noteIDs})
	os.Mkdir(f.destination, 0o700)
	os.WriteFile(filepath.Join(f.destination, "Deux.md"), []byte("arrivé après"), 0o600)
	count, err := NewExporter().Write(context.Background(), f.library, plan, func(int) {})
	if err == nil || count != 1 {
		t.Errorf("%d fichiers (%v)", count, err)
	}
	f.expectTree("Un.md", "Deux.md") // Aucun fichier temporaire ne reste.
	if f.read("Deux.md") != "arrivé après" {
		t.Error("le fichier a été remplacé sans accord")
	}
}

func TestCancellationKeepsOnlyCompleteFiles(t *testing.T) {
	f := newFixture(t)
	notebookID, _ := f.addNotebook("Carnet", "Un", "Deux", "Trois")
	plan := f.plan(core.ExportRequest{NotebookIDs: []core.NotebookID{notebookID}})
	ctx, cancel := context.WithCancel(context.Background())
	count, err := NewExporter().Write(ctx, f.library, plan, func(int) { cancel() })
	if !errors.Is(err, context.Canceled) || count != 1 {
		t.Errorf("%d fichiers (%v)", count, err)
	}
	f.expectTree("Carnet/", "Carnet/Un.md")

	f.destination += "-bis"
	plan = f.plan(core.ExportRequest{NotebookIDs: []core.NotebookID{notebookID}})
	if _, err := NewExporter().Write(ctx, f.library, plan, func(int) {}); !errors.Is(err, context.Canceled) {
		t.Errorf("erreur inattendue : %v", err)
	}
	if _, err := os.Stat(f.destination); !errors.Is(err, os.ErrNotExist) {
		t.Error("un export annulé d'avance a créé un dossier")
	}
}

func TestForbiddenDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("l'administrateur peut écrire partout")
	}
	f := newFixture(t)
	notebookID, _ := f.addNotebook("Carnet", "Un")
	os.Mkdir(f.destination, 0o500)
	plan := f.plan(core.ExportRequest{NotebookIDs: []core.NotebookID{notebookID}})
	count, err := NewExporter().Write(context.Background(), f.library, plan, func(int) {})
	if !errors.Is(err, os.ErrPermission) || count != 0 || !strings.HasPrefix(err.Error(), "accès refusé") {
		t.Errorf("%d fichiers (%v)", count, err)
	}
}

func TestRefusedPlans(t *testing.T) {
	f := newFixture(t)
	notebookID, noteIDs := f.addNotebook("Carnet", "Un")
	os.MkdirAll(filepath.Join(f.destination, "Un.md"), 0o700)
	file := filepath.Join(t.TempDir(), "fichier")
	os.WriteFile(file, nil, 0o600)
	notebooks := []core.NotebookID{notebookID}
	for name, request := range map[string]core.ExportRequest{
		"dossier vide":        {NotebookIDs: notebooks, Directory: "  "},
		"autre utilisateur":   {NotebookIDs: notebooks, Directory: "~root/x"},
		"destination fichier": {NotebookIDs: notebooks, Directory: file},
		"dossier du même nom": {NotebookIDs: notebooks, NoteIDs: noteIDs, Directory: f.destination},
		"format inconnu":      {NotebookIDs: notebooks, Directory: f.destination, Format: "docx"},
		"carnet absent":       {NotebookIDs: []core.NotebookID{99}, Directory: f.destination},
		"note absente":        {NotebookIDs: notebooks, NoteIDs: []core.NoteID{99}, Directory: f.destination},
		"rien":                {Directory: f.destination},
	} {
		if _, err := NewExporter().Plan(context.Background(), f.library, request); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
}

func TestHomeDirectoryIsUnderstood(t *testing.T) {
	t.Setenv("HOME", "/maison")
	for typed, expected := range map[string]string{"~": "/maison", " ~/notes export/ ": "/maison/notes export", "/a/../b": "/b"} {
		if directory, err := resolveDirectory(typed); err != nil || directory != expected {
			t.Errorf("%q devient %q (%v)", typed, directory, err)
		}
	}
}

// titleOnly est un format minimal, comme un plugin pourrait en ajouter.
type titleOnly struct{}

func (titleOnly) Name() string      { return "titre" }
func (titleOnly) Extension() string { return ".txt" }
func (titleOnly) Render(_ context.Context, document core.ExportDocument) ([]byte, error) {
	return []byte(document.Note.Title), nil
}

type badExtension struct{ titleOnly }

func (badExtension) Name() string      { return "piège" }
func (badExtension) Extension() string { return "/../x" }

func TestAnotherFormatCanBeRegistered(t *testing.T) {
	f := newFixture(t)
	notebookID, _ := f.addNotebook("Carnet", "Un")
	exporter := NewExporter()
	if err := exporter.Register(titleOnly{}); err != nil {
		t.Fatal(err)
	}
	if err := exporter.Register(titleOnly{}); err == nil {
		t.Error("un format enregistré deux fois est accepté")
	}
	if err := exporter.Register(badExtension{}); err == nil {
		t.Error("une extension dangereuse est acceptée")
	}
	request := core.ExportRequest{NotebookIDs: []core.NotebookID{notebookID}, Directory: f.destination, Format: "titre"}
	plan, err := exporter.Plan(context.Background(), f.library, request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exporter.Write(context.Background(), f.library, plan, func(int) {}); err != nil {
		t.Fatal(err)
	}
	if f.read("Carnet/Un.txt") != "Un" {
		t.Error("contenu inattendu")
	}
	exporter.Unregister("titre")
	exporter.Unregister("markdown") // Celui-ci reste toujours.
	if formats := exporter.Formats(); !slices.Equal(formats, []string{"markdown"}) {
		t.Errorf("formats restants : %v", formats)
	}
}

func BenchmarkExportTenThousandNotes(b *testing.B) {
	f := newFixture(b)
	notebookID, err := f.library.CreateNotebook(context.Background(), "Grand carnet")
	if err != nil {
		b.Fatal(err)
	}
	body := strings.Repeat("quelques mots de texte pour remplir la note\n", 30)
	for index := range 10_000 {
		title := fmt.Sprintf("Note numéro %d", index)
		id, err := f.library.CreateNote(context.Background(), notebookID, title)
		if err != nil {
			b.Fatal(err)
		}
		if err := f.library.SaveNote(context.Background(), id, title, body); err != nil {
			b.Fatal(err)
		}
	}
	root := f.destination
	request := core.ExportRequest{NotebookIDs: []core.NotebookID{notebookID}, HasMetadata: true}
	b.Run("Préparer", func(b *testing.B) {
		for b.Loop() {
			f.plan(request)
		}
	})
	b.Run("Écrire", func(b *testing.B) {
		run := 0
		for b.Loop() {
			run++
			f.destination = fmt.Sprintf("%s-%d", root, run)
			f.write(f.plan(request))
		}
	})
}
