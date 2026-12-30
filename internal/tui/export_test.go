package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// confirmExport valide le dossier et joue l'export jusqu'à sa fin, ou
// jusqu'à la question sur les fichiers existants.
func (term *terminal) confirmExport() {
	term.t.Helper()
	_, command := term.app.Update(specialKeys["enter"])
	_, command = term.app.Update(waitForMessage[exportPlannedMsg](term.t, command))
	if command != nil {
		term.app.Update(waitForMessage[exportFinishedMsg](term.t, command))
	}
}

// acceptReplacement répond oui et attend la fin de l'export.
func (term *terminal) acceptReplacement() {
	term.t.Helper()
	_, command := term.app.Update(tea.KeyPressMsg{Text: "o", Code: 'o'})
	term.app.Update(waitForMessage[exportFinishedMsg](term.t, command))
}

// newExportTerminal prépare un carnet ouvert et un dossier personnel vide.
func newExportTerminal(t *testing.T, titles ...string) (*terminal, string) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	term := newTerminal(t, 120, 24)
	term.createNotebook("Carnet")
	term.press("enter")
	for _, title := range titles {
		term.createNote(title, "contenu de "+title)
	}
	return term, filepath.Join(home, "notes-export")
}

func expectFiles(t *testing.T, directory string, expected ...string) {
	t.Helper()
	entries, _ := os.ReadDir(directory)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if strings.Join(names, "|") != strings.Join(expected, "|") {
		t.Errorf("fichiers dans %s : %q, attendu %q", directory, names, expected)
	}
}

func TestExportingTheCurrentNote(t *testing.T) {
	term, directory := newExportTerminal(t, "Un", "Deux")
	term.press("x")
	term.expect("Exporter 1 note en clair vers : ~/notes-export", "YAML : oui")
	term.press("tab")
	term.expect("YAML : non")
	term.confirmExport()
	term.expect("1 fichier exporté dans " + directory)
	expectFiles(t, directory, "Deux.md")
	if content, _ := os.ReadFile(filepath.Join(directory, "Deux.md")); string(content) != "# Deux\n\ncontenu de Deux\n" {
		t.Errorf("contenu : %q", content)
	}
	term.press("x") // Le dernier choix est retenu.
	term.expect("YAML : non")
}

func TestSelectionIsExportedThenCleared(t *testing.T) {
	term, directory := newExportTerminal(t, "Un", "Deux", "Trois")
	term.press(" ", "down", "down", " ")
	term.expect("Carnet · 2 sélectionnées", "•    Trois", "•    Un", "vider la sélection")
	term.press("s") // La sélection suit les notes quand le tri change.
	term.expect("tri : A-Z", "•    Trois", "•    Un")
	term.refuse("•    Deux")

	var events []core.Event
	term.app.library.Events.Subscribe(func(event core.Event) { events = append(events, event) })
	term.press("x")
	term.expect("Exporter 2 notes")
	term.confirmExport()
	term.expect("2 fichiers exportés")
	term.refuse("sélectionnées", "•")
	expectFiles(t, directory, "Trois.md", "Un.md")
	if len(events) != 1 || events[0].Kind != core.EventNotesExported || events[0].FileCount != 2 || events[0].Directory != directory {
		t.Errorf("événements : %+v", events)
	}
}

func TestEscapeClearsTheSelectionFirst(t *testing.T) {
	term, _ := newExportTerminal(t, "Un")
	term.press(" ", "esc")
	term.expect("Carnet", "contenu de Un")
	term.refuse("sélectionnée")
	term.press("esc")
	term.expect("Carnets")
	term.press(" ")
	term.expect("Carnets · 1 sélectionné")
	term.press("enter", "esc")
	term.refuse("sélectionné")
}

func TestOtherActionsIgnoreTheSelection(t *testing.T) {
	term, _ := newExportTerminal(t, "Un", "Deux", "Trois")
	term.press(" ", "down", " ", "down") // Trois et Deux sont sélectionnées, Un est courante.
	term.press("p")
	term.expect("Priorité basse pour « Un » seulement")
	term.press("d")
	term.expect("Supprimer seulement « Un » ?")
	term.press("o")
	term.expect("Deux", "Trois", "2 sélectionnées")
	term.press("d", "o") // Une note supprimée quitte la sélection.
	term.expect("1 sélectionnée")
}

func TestExistingFilesNeedAnAgreement(t *testing.T) {
	term, directory := newExportTerminal(t, "Un")
	path := filepath.Join(directory, "Un.md")
	os.Mkdir(directory, 0o700)
	os.WriteFile(path, []byte("ancien"), 0o600)

	term.press("x")
	term.confirmExport()
	term.expect("1 fichier existe déjà. Le remplacer ?")
	term.press("n")
	term.expect("Export annulé, rien n'a été écrit")
	if content, _ := os.ReadFile(path); string(content) != "ancien" {
		t.Errorf("fichier remplacé malgré le refus : %q", content)
	}

	term.press("x")
	term.confirmExport()
	term.acceptReplacement()
	term.expect("1 fichier exporté")
	if content, _ := os.ReadFile(path); !strings.Contains(string(content), "contenu de Un") {
		t.Errorf("fichier non remplacé : %q", content)
	}
}

func TestExportingNotebooks(t *testing.T) {
	term, directory := newExportTerminal(t, "Un")
	term.press("esc")
	term.createNotebook("Vide")
	term.press(" ", "up", " ", "x")
	term.expect("Exporter 2 carnets")
	term.confirmExport()
	term.expect("1 fichier exporté")
	expectFiles(t, directory, "Carnet", "Vide")
	expectFiles(t, filepath.Join(directory, "Carnet"), "Un.md")
}

func TestExportingANoteFoundByASearch(t *testing.T) {
	term, directory := newExportTerminal(t, "Un", "Deux")
	term.press("/")
	term.search("contenu de Un")
	term.press("enter", "x")
	term.expect("Exporter 1 note")
	term.confirmExport()
	expectFiles(t, directory, "Un.md")
	term.press("esc")
	term.expect("› contenu de Un")
}

func TestABadDirectoryCanBeCorrected(t *testing.T) {
	term, directory := newExportTerminal(t, "Un")
	os.WriteFile(directory, nil, 0o600)
	term.press("x")
	term.confirmExport()
	term.expect("existe mais n'est pas un dossier")
	term.typeText("-2")
	term.expect("~/notes-export-2")
	term.confirmExport()
	expectFiles(t, directory+"-2", "Un.md")
}

// slowExporter écrit un fichier, puis attend l'annulation ou échoue.
type slowExporter struct {
	started chan struct{}
	failure error
	isDone  bool
}

func (exporter *slowExporter) Formats() []string { return []string{"markdown"} }

func (exporter *slowExporter) Plan(_ context.Context, _ *core.Library, request core.ExportRequest) (core.ExportPlan, error) {
	return core.ExportPlan{Request: request, Directory: "/dossier", Files: make([]core.PlannedFile, 3)}, nil
}

func (exporter *slowExporter) Write(ctx context.Context, _ *core.Library, _ core.ExportPlan, progress func(int)) (int, error) {
	progress(1)
	close(exporter.started)
	if exporter.failure != nil {
		return 1, exporter.failure
	}
	<-ctx.Done()
	exporter.isDone = true
	return 1, ctx.Err()
}

// startSlowExport s'arrête quand un fichier sur trois est écrit.
func startSlowExport(t *testing.T, failure error) (*terminal, *slowExporter, chan exportFinishedMsg) {
	term, _ := newExportTerminal(t, "Un")
	exporter := &slowExporter{started: make(chan struct{}), failure: failure}
	term.app.exporter = exporter
	term.press("x")
	_, command := term.app.Update(specialKeys["enter"])
	_, command = term.app.Update(waitForMessage[exportPlannedMsg](t, command))
	finished := make(chan exportFinishedMsg, 1)
	go func() { finished <- waitForMessage[exportFinishedMsg](t, command) }()
	<-exporter.started
	return term, exporter, finished
}

func TestARunningExportCanBeCancelled(t *testing.T) {
	term, _, finished := startSlowExport(t, nil)
	term.expect("Export : 1 sur 3", "annuler")
	term.press("d") // Les autres touches attendent la fin.
	term.refuse("Supprimer")
	term.press("esc")
	term.app.Update(<-finished)
	term.expect("Export annulé : 1 fichier écrit sur 3 dans /dossier")
}

func TestAFailureSaysHowManyFilesWereWritten(t *testing.T) {
	term, _, finished := startSlowExport(t, errors.New("le disque est plein"))
	term.app.Update(<-finished)
	term.expect("Export interrompu, 1 fichier écrit sur 3 : le disque est plein")
}

func TestClosingStopsTheExportFirst(t *testing.T) {
	term, exporter, _ := startSlowExport(t, nil)
	if err := term.app.close(); err != nil {
		t.Fatal(err)
	}
	if !exporter.isDone {
		t.Error("la base a été fermée pendant l'export")
	}
}
