package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func writePlugin(t *testing.T, location, name, source string) {
	t.Helper()
	directory := filepath.Join(location, name)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "main.lua"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
}

const greetingPlugin = `
notes.register_command{name = "Saluer", description = "Dit bonjour", run = function() notes.message("Bonjour") end}
notes.register_command{name = "Écrire", description = "Crée une note", run = function()
	notes.open(notes.create(notes.current().notebook_id, "Venue du plugin", "corps"))
end}
notes.register_command{name = "Boucler", description = "Ne finit pas", run = function() while true do end end}
notes.register_command{name = "Casser", description = "Échoue", run = function() error("cassé\27[31m") end}
notes.on("note.created", function() notes.message("note vue") end)
`

// newPluginTerminal ouvre un carnet, avec un plugin en attente d'accord.
func newPluginTerminal(t *testing.T, source string) *terminal {
	t.Helper()
	location := t.TempDir()
	writePlugin(t, location, "salut", source)
	term := newTerminalWithPlugins(t, 100, 24, location)
	term.startPlugins()
	term.createNotebook("Carnet")
	term.press("enter")
	return term
}

func (term *terminal) startPlugins() {
	term.app.plugins.Start(term.app.library)
	term.app.Update(pluginsStartedMsg{})
}

// authorize donne l'accord depuis l'écran, puis revient en arrière.
func (term *terminal) authorize() {
	term.t.Helper()
	term.press(":", "enter")
	term.expect("Autoriser « salut » à lire et modifier")
	_, command := term.app.Update(tea.KeyPressMsg{Text: "o", Code: 'o'})
	term.expect("Un instant…")
	term.app.Update(waitForMessage[pluginDecisionAppliedMsg](term.t, command))
	term.expect("salut est autorisé", "actif")
	term.press("esc")
}

// runPluginCommand filtre la liste des commandes et lance la première.
func (term *terminal) runPluginCommand(filter string) {
	term.t.Helper()
	term.press(":")
	term.typeText(filter)
	_, command := term.app.Update(specialKeys["enter"])
	term.app.Update(waitForMessage[pluginCommandFinishedMsg](term.t, command))
}

func TestWithoutPluginsTheScreenExplainsWhereToPutThem(t *testing.T) {
	term := newTerminalWithPlugins(t, 80, 24, "/dossier/des/plugins")
	term.startPlugins()
	term.refuse("plugin")
	term.press("?")
	term.expect("Commandes et réglages des plugins")
	term.press("esc", ":")
	term.expect("Aucun plugin", "main.lua", "/dossier/des/plugins")
	term.press("enter", "tab", "enter", "esc")
	term.expect("Aucun carnet")
}

func TestAuthorizingThenRunningCommands(t *testing.T) {
	term := newPluginTerminal(t, greetingPlugin)
	term.press("esc")
	term.startPlugins()
	term.expect("1 plugin à autoriser")
	term.press(":")
	term.expect("Plugins", "salut", "à autoriser", "Lisez son code")
	term.press("enter", "n")
	if len(term.app.plugins.Commands()) != 0 {
		t.Fatal("le refus n'a pas été respecté")
	}
	term.press("esc", "enter")
	term.authorize()

	term.press(":")
	term.expect("Commandes des plugins", "Saluer", "Boucler", "Dit bonjour")
	term.typeText("ecrire")
	term.expect("Écrire", "Crée une note")
	term.refuse("Saluer")
	term.press("esc")

	term.runPluginCommand("saluer")
	term.expect("Aucune note", "Bonjour")
	term.runPluginCommand("ecrire")
	term.expect("Venue du plugin", "corps")
	if term.app.current.(*browser).level != levelReader {
		t.Error("la note n'est pas ouverte")
	}
	term.press("esc")
	term.expect("Venue du plugin", "nouvelle")

	term.runPluginCommand("casser")
	term.expect("Salut : main.lua:", "cassé")
	term.press("tab")
	_, command := term.app.Update(specialKeys["enter"])
	term.app.Update(waitForMessage[pluginDecisionAppliedMsg](t, command))
	term.expect("salut est désactivé")
	term.press("tab")
	term.expect("Aucune commande")
}

func TestTheChosenPluginStaysChosenAfterADecision(t *testing.T) {
	term := newPluginTerminal(t, greetingPlugin)
	writePlugin(t, term.app.plugins.Location(), "zoo", "")
	term.startPlugins()
	term.authorize() // « salut » passe derrière « zoo », qui attend encore.
	term.press(":", "tab")
	term.expect("zoo", "salut")
	term.press("down")
	_, command := term.app.Update(specialKeys["enter"])
	term.app.Update(waitForMessage[pluginDecisionAppliedMsg](t, command))
	if info, _ := term.app.current.(*pluginScreen).currentPlugin(); info.Name != "salut" {
		t.Errorf("plugin choisi : %s", info.Name)
	}
}

func TestARunningPluginCommandBlocksTheScreen(t *testing.T) {
	term := newPluginTerminal(t, greetingPlugin)
	term.authorize()
	term.press(":")
	term.typeText("boucler")
	_, command := term.app.Update(specialKeys["enter"])
	finished := make(chan pluginCommandFinishedMsg, 1)
	go func() { finished <- waitForMessage[pluginCommandFinishedMsg](t, command) }()
	term.expect("Un instant…", "interrompre")
	term.press("enter", "tab", "e")
	term.expect("Un instant…", "› boucler")
	term.press("esc")
	term.app.Update(<-finished)
	term.expect("Interrompu", "› boucler")
}

func TestClosingStopsARunningPluginCommand(t *testing.T) {
	term := newPluginTerminal(t, greetingPlugin)
	term.authorize()
	term.press(":")
	term.typeText("boucler")
	_, command := term.app.Update(specialKeys["enter"])
	go command()
	if err := term.app.close(); err != nil {
		t.Fatal(err)
	}
}

func TestPluginMessagesReachTheScreen(t *testing.T) {
	term := newPluginTerminal(t, greetingPlugin)
	term.authorize()
	term.createNote("Une note", "texte")
	term.app.Update(term.app.waitForPluginMessage()())
	term.expect("salut : note vue")

	term.press("?") // L'aide ne montre pas de message : il attend.
	term.app.Update(pluginMessageMsg{text: "salut : \x1b[31mplus tard"})
	term.refuse("plus tard")
	term.press("esc")
	term.expect("salut : [31mplus tard")

	term.press("e")
	editing := term.app.current.(*editor)
	editing.status = "Non enregistré"
	term.app.Update(pluginMessageMsg{text: "salut : bavardage"})
	term.expect("Non enregistré")
}

func TestChoosingAPluginFormat(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	term := newPluginTerminal(t, `notes.register_format{name = "texte brut", extension = ".txt", render = function(note)
		return note.title .. ": " .. note.body
	end}`)
	term.createNote("Une note", "corps")
	term.press("x")
	term.refuse("Ctrl+T")
	term.press("esc")
	term.authorize()

	term.press("x")
	term.expect("Ctrl+T markdown")
	term.press("ctrl+t")
	term.expect("Ctrl+T texte brut")
	term.confirmExport()
	term.expect("1 fichier exporté")
	expectFiles(t, filepath.Join(home, "notes-export"), "Une note.txt")
	term.press("x")
	term.expect("Ctrl+T texte brut")
	term.press("esc")

	if err := term.app.plugins.Disable(context.Background(), "salut"); err != nil {
		t.Fatal(err)
	}
	term.press("x") // Le format a disparu : retour au format par défaut.
	term.refuse("Ctrl+T")
	term.confirmExport()
	expectFiles(t, filepath.Join(home, "notes-export"), "Une note.md", "Une note.txt")
}

func TestPluginScreensFitTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{120, 40}, {80, 24}, {69, 20}, {40, 10}, {20, 6}} {
		term := newPluginTerminal(t, greetingPlugin)
		writePlugin(t, term.app.plugins.Location(), "un-nom-de-plugin-vraiment-tres-long", "erreur de syntaxe")
		term.startPlugins()
		check := func(name string) {
			t.Helper()
			term.resize(size[0], size[1])
			lines := strings.Split(term.screen(), "\n")
			if len(lines) != size[1] {
				t.Errorf("%s en %v : %d lignes", name, size, len(lines))
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > size[0] {
					t.Errorf("%s en %v déborde : %q", name, size, line)
				}
			}
		}
		check("annonce")
		term.press(":")
		check("plugins")
		term.press("enter")
		check("question")
		term.press("n", "f1")
		check("aide")
		term.press("esc", "esc")
		if err := term.app.plugins.Authorize(context.Background(), "salut"); err != nil {
			t.Fatal(err)
		}
		if err := term.app.plugins.Authorize(context.Background(), "un-nom-de-plugin-vraiment-tres-long"); err == nil {
			t.Fatal("erreur de syntaxe acceptée")
		}
		term.press(":")
		check("commandes")
		term.press("tab", "down")
		check("plugin en erreur")
		term.app.current.(*pluginScreen).isBusy = true
		check("commande en cours")
		term.app.current.(*pluginScreen).isBusy = false
		term.press("tab")
		term.typeText("introuvable")
		check("aucun résultat")
	}
}
