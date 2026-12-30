package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"notes-tui/internal/core"
	"notes-tui/internal/export"
	"notes-tui/internal/plugins"
	"notes-tui/internal/search"
	"notes-tui/internal/storage"
)

// fakeVault ouvre une vraie base, sans le calcul lent de la clé.
type fakeVault struct {
	t          *testing.T
	path       string
	passphrase string
}

func (vault *fakeVault) Exists() bool     { return vault.passphrase != "" }
func (vault *fakeVault) Location() string { return "/tmp/notes" }

func (vault *fakeVault) open() (*core.Library, error) {
	database, err := storage.Open(context.Background(), vault.path, make([]byte, 32))
	if err != nil {
		return nil, err
	}
	return core.NewLibrary(database), nil
}

func (vault *fakeVault) Create(passphrase string) (*core.Library, error) {
	vault.passphrase = passphrase
	return vault.open()
}

func (vault *fakeVault) Unlock(passphrase string) (*core.Library, error) {
	if passphrase != vault.passphrase {
		return nil, core.ErrWrongPassphrase
	}
	return vault.open()
}

func (vault *fakeVault) ChangePassphrase(current, replacement string) error {
	if current != vault.passphrase {
		return core.ErrWrongPassphrase
	}
	vault.passphrase = replacement
	return nil
}

const noPlugins = "" // Aucun dossier de plugins.

func testComponents(vault Vault, pluginDirectory string) Components {
	exporter := export.NewExporter()
	return Components{
		Vault: vault, Engine: search.Engine{}, Exporter: exporter,
		Plugins: plugins.NewHost(pluginDirectory, exporter),
	}
}

// terminal joue le rôle de l'utilisateur : il tape et regarde l'écran.
type terminal struct {
	t   *testing.T
	app *application
}

func newTerminal(t *testing.T, width, height int) *terminal {
	return newTerminalWithPlugins(t, width, height, noPlugins)
}

func newTerminalWithPlugins(t *testing.T, width, height int, pluginDirectory string) *terminal {
	vault := &fakeVault{t: t, path: filepath.Join(t.TempDir(), "notes.db"), passphrase: "phrase de test"}
	term := &terminal{t: t, app: newApplication(testComponents(vault, pluginDirectory))}
	t.Cleanup(func() { term.app.close() })
	term.resize(width, height)
	term.typeText("phrase de test")
	term.press("enter")
	return term
}

func (term *terminal) resize(width, height int) {
	term.app.Update(tea.WindowSizeMsg{Width: width, Height: height})
}

var specialKeys = map[string]tea.KeyPressMsg{
	"enter":  {Code: tea.KeyEnter},
	"esc":    {Code: tea.KeyEscape},
	"up":     {Code: tea.KeyUp},
	"down":   {Code: tea.KeyDown},
	"ctrl+q": {Code: 'q', Mod: tea.ModCtrl},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
	"ctrl+t": {Code: 't', Mod: tea.ModCtrl},
	"tab":    {Code: tea.KeyTab},
	"f1":     {Code: tea.KeyF1},
}

func (term *terminal) press(keys ...string) {
	for _, key := range keys {
		message, isSpecial := specialKeys[key]
		if !isSpecial {
			message = tea.KeyPressMsg{Text: key, Code: []rune(key)[0]}
		}
		_, command := term.app.Update(message)
		// Seul l'envoi d'une phrase de passe a un résultat à attendre. Les
		// autres commandes sont des minuteries, sans intérêt ici.
		if form, isForm := term.app.current.(*passphraseForm); isForm && form.isBusy {
			_, command = term.app.Update(command())
			if command != nil {
				if message := command(); message != nil {
					term.app.Update(message)
				}
			}
		}
	}
}

// waitForMessage exécute les commandes groupées jusqu'au message attendu.
func waitForMessage[T tea.Msg](t *testing.T, command tea.Cmd) T {
	t.Helper()
	messages := make(chan tea.Msg, 16)
	var run func(tea.Cmd)
	run = func(command tea.Cmd) {
		if command == nil {
			return
		}
		message := command()
		if group, isGroup := message.(tea.BatchMsg); isGroup {
			for _, item := range group {
				go run(item)
			}
			return
		}
		messages <- message
	}
	go run(command)
	timeout := time.After(10 * time.Second)
	for {
		select {
		case message := <-messages:
			if expected, isExpected := message.(T); isExpected {
				return expected
			}
		case <-timeout:
			t.Fatal("le message attendu n'est pas arrivé")
		}
	}
}

func (term *terminal) typeText(text string) {
	for _, character := range text {
		term.press(string(character))
	}
}

func (term *terminal) screen() string {
	return ansi.Strip(term.app.View().Content)
}

func (term *terminal) expect(texts ...string) {
	term.t.Helper()
	for _, text := range texts {
		if !strings.Contains(term.screen(), text) {
			term.t.Fatalf("%q est absent de l'écran :\n%s", text, term.screen())
		}
	}
}

func (term *terminal) refuse(texts ...string) {
	term.t.Helper()
	for _, text := range texts {
		if strings.Contains(term.screen(), text) {
			term.t.Fatalf("%q ne devrait pas être à l'écran :\n%s", text, term.screen())
		}
	}
}

// createNote suppose qu'un carnet est ouvert.
func (term *terminal) createNote(title, body string) {
	term.press("n")
	term.typeText(title)
	term.press("enter")
	term.typeText(body)
	term.press("esc")
}

func (term *terminal) createNotebook(name string) {
	term.press("n")
	term.typeText(name)
	term.press("enter")
}

func TestWrongPassphraseCanBeRetried(t *testing.T) {
	term := newTerminal(t, 80, 24)
	vault := term.app.vault
	other := &terminal{t: t, app: newApplication(testComponents(vault, noPlugins))}
	defer other.app.close()
	other.resize(80, 24)
	other.typeText("mauvaise phrase")
	other.refuse("mauvaise")
	other.press("enter")
	other.expect("Phrase de passe incorrecte")
	other.typeText("phrase de test")
	other.press("enter")
	other.expect("Carnets", "Aucun carnet")
}

func TestFirstLaunchChecksThePassphrase(t *testing.T) {
	vault := &fakeVault{t: t, path: filepath.Join(t.TempDir(), "notes.db")}
	term := &terminal{t: t, app: newApplication(testComponents(vault, noPlugins))}
	defer term.app.close()
	term.resize(80, 24)
	term.expect("Bienvenue", "Confirmation")
	term.typeText("court")
	term.press("enter")
	term.typeText("court")
	term.press("enter")
	term.expect("au moins 8 caractères")
	term.typeText("phrase longue")
	term.press("enter")
	term.typeText("phrase longue")
	term.press("enter")
	term.expect("Aucun carnet")
}

func TestNotebookAndNoteLifecycle(t *testing.T) {
	term := newTerminal(t, 100, 24)
	term.createNotebook("Travail")
	term.press("enter")
	term.createNote("Réunion budget", "Chiffres du trimestre")
	term.expect("Travail", "Réunion budget", "Chiffres du trimestre", "tri : date")

	term.press("p", "p", "p")
	term.expect("!!!", "Priorité haute")

	term.press("r")
	term.typeText(" 2027")
	term.press("enter")
	term.expect("Réunion budget 2027", "Chiffres du trimestre")

	term.press("d")
	term.expect("Supprimer « Réunion budget 2027 » ?")
	term.press("n")
	term.expect("Réunion budget 2027")
	term.press("d", "o")
	term.expect("Aucune note")

	term.press("esc", "d", "o")
	term.expect("Aucun carnet")
}

func TestHelpShowsWhereTheDataIs(t *testing.T) {
	term := newTerminal(t, 80, 24)
	term.press("?")
	term.expect("Vos données : /tmp/notes", "Créer un carnet")
}

func TestDuplicateNotebookKeepsTheQuestionOpen(t *testing.T) {
	term := newTerminal(t, 100, 24)
	term.createNotebook("Travail")
	term.createNotebook("Travail")
	term.expect("Un carnet porte déjà ce nom", "Nouveau carnet : Travail")
}

func TestSelectionFollowsTheNoteWhenSortingChanges(t *testing.T) {
	term := newTerminal(t, 100, 24)
	term.createNotebook("Carnet")
	term.press("enter")
	term.createNote("Zèbre", "contenu du zèbre")
	term.createNote("Abeille", "contenu de l'abeille")
	term.press("s")
	term.expect("tri : A-Z", "contenu de l'abeille")
	term.press("down")
	term.expect("contenu du zèbre")
	term.press("s", "p")
	term.expect("tri : priorité", "contenu du zèbre")
}

func TestDiscardRestoresTheOriginalText(t *testing.T) {
	term := newTerminal(t, 100, 24)
	term.createNotebook("Carnet")
	term.press("enter")
	term.createNote("Note", "texte de départ")

	term.press("e")
	term.typeText(" modifié")
	edit := term.app.current.(*editor)
	term.app.Update(autosaveMsg{target: edit})
	if !edit.hasSaved {
		t.Fatal("l'enregistrement régulier n'a pas eu lieu")
	}
	term.press("ctrl+q")
	term.expect("Abandonner")
	term.press("o")
	term.expect("texte de départ")
	term.refuse("modifié")
}

func TestQuittingWhileEditingSavesTheText(t *testing.T) {
	term := newTerminal(t, 100, 24)
	term.createNotebook("Carnet")
	term.press("enter")
	term.createNote("Note", "début")
	noteID := term.app.current.(*browser).note.ID

	term.press("e")
	term.typeText(" et suite")
	term.press("ctrl+c")
	note, err := term.app.library.Note(context.Background(), noteID)
	if err != nil || note.Body != "début et suite" {
		t.Errorf("contenu enregistré : %q (%v)", note.Body, err)
	}
}

func TestOpeningANoteWithTabsDoesNotChangeIt(t *testing.T) {
	term := newTerminal(t, 100, 24)
	term.createNotebook("Carnet")
	term.press("enter")
	term.createNote("Note", "x")
	b := term.app.current.(*browser)
	original := "cible:\n\tcommande\n"
	if err := term.app.library.SaveNote(context.Background(), b.note.ID, "Note", original); err != nil {
		t.Fatal(err)
	}
	b.reloadNotes(b.note.ID)
	term.press("e", "esc")
	note, _ := term.app.library.Note(context.Background(), b.note.ID)
	if note.Body != original {
		t.Errorf("contenu modifié : %q", note.Body)
	}
}

func TestVeryLongNoteIsNotTruncated(t *testing.T) {
	term := newTerminal(t, 100, 24)
	term.createNotebook("Carnet")
	term.press("enter")
	term.createNote("Note", "x")
	b := term.app.current.(*browser)
	original := strings.Repeat("ligne\n", maximumEditorLines+5)
	if err := term.app.library.SaveNote(context.Background(), b.note.ID, "Note", original); err != nil {
		t.Fatal(err)
	}
	b.reloadNotes(b.note.ID)
	term.press("e")
	term.expect("Note trop longue")
}

func TestExternalEditorSavesAndCleansUp(t *testing.T) {
	term := newTerminal(t, 100, 24)
	term.createNotebook("Carnet")
	term.press("enter")
	term.createNote("Note", "avant")
	b := term.app.current.(*browser)
	directory, err := writeTemporaryNote("après")
	if err != nil {
		t.Fatal(err)
	}
	term.app.Update(externalEditorFinishedMsg{note: b.note, directory: directory})
	term.expect("après")
	if matches, _ := filepath.Glob(directory); len(matches) != 0 {
		t.Error("le texte en clair n'a pas été effacé")
	}
}

func TestControlCharactersNeverReachTheTerminal(t *testing.T) {
	lines := wrapLines("rouge \x1b[31m\x07 fin\u009b", 80, 0)
	if strings.ContainsAny(lines[0], "\x1b\x07\u009b") {
		t.Errorf("séquence transmise : %q", lines[0])
	}
}

func TestEveryScreenFitsTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{120, 40}, {80, 24}, {69, 20}, {40, 10}, {20, 6}} {
		width, height := size[0], size[1]
		term := newTerminal(t, 100, 24)
		check := func(name string) {
			t.Helper()
			term.resize(width, height)
			lines := strings.Split(term.screen(), "\n")
			if len(lines) != height {
				t.Errorf("%s en %dx%d : %d lignes", name, width, height, len(lines))
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > width {
					t.Errorf("%s en %dx%d déborde : %q", name, width, height, line)
				}
			}
		}
		t.Setenv("HOME", t.TempDir())
		check("vide")
		term.createNotebook("Un carnet au nom vraiment très long, qui ne tient pas dans la colonne")
		check("carnets")
		term.press(" ")
		check("carnet sélectionné")
		term.press("x")
		check("question d'export")
		term.confirmExport()
		check("export terminé")
		term.press("x")
		term.typeText("/dossier/au/nom/vraiment/très/long/qui/dépasse")
		check("question d'export, long dossier")
		term.press("esc")
		term.press("enter")
		term.createNote("日本語 et un titre très long qui dépasse largement la colonne", strings.Repeat("mot 日本 ", 60))
		check("notes")
		term.press("x")
		term.confirmExport()
		term.press("x")
		term.confirmExport()
		check("fichiers à remplacer")
		term.press("n")
		check("export annulé")
		term.press("d")
		check("question")
		term.press("n", "enter")
		check("lecture")
		term.press("?")
		check("aide")
		term.press("esc", "e")
		check("éditeur")
		term.press("esc", "esc", "esc", "P")
		check("phrase de passe")
		term.press("esc", "/")
		check("recherche vide")
		term.search("mot 日本")
		check("recherche")
		term.press("f1")
		check("aide de la recherche")
		term.press("esc")
		term.finishSearch()
		term.press("enter")
		check("lecture depuis la recherche")
		term.press("esc")
		term.search("introuvable")
		check("recherche sans résultat")
	}
}
