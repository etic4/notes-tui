// Package tui affiche l'application dans le terminal et réagit aux touches.
// Il ne parle qu'au cœur : ni SQLite ni le chiffrement ne sont visibles ici.
package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// Vault ouvre les données à l'aide de la phrase de passe.
type Vault interface {
	// Exists indique si des données chiffrées existent déjà.
	Exists() bool
	// Create prépare une base vide, protégée par la phrase de passe.
	Create(passphrase string) (*core.Library, error)
	// Unlock ouvre la base existante.
	Unlock(passphrase string) (*core.Library, error)
	// ChangePassphrase remplace la phrase de passe.
	ChangePassphrase(current, replacement string) error
	// Location est le dossier des données, montré à l'utilisateur.
	Location() string
}

// screen est un écran complet. Un seul est affiché à la fois. Update renvoie
// l'écran à montrer ensuite, souvent le même.
type screen interface {
	Resize(width, height int)
	Update(message tea.Msg) (screen, tea.Cmd)
	View() string
}

// closer est un écran qui a du travail à enregistrer avant de disparaître.
type closer interface {
	SaveBeforeClosing() error
}

// worker est un écran qui travaille en arrière-plan tant qu'il est affiché.
type worker interface {
	// Resume est appelé quand l'écran apparaît, Pause quand il disparaît ou
	// que l'application se ferme.
	Resume() tea.Cmd
	Pause()
}

// notifiable est un écran qui peut montrer un message venu d'un plugin.
type notifiable interface {
	ShowNotice(text string)
}

// Components réunit ce que l'application reçoit au démarrage.
type Components struct {
	Vault    Vault
	Engine   core.SearchEngine
	Exporter core.Exporter
	Plugins  core.PluginHost
}

// services réunit ce dont les écrans ont besoin pour travailler.
type services struct {
	library        *core.Library
	vault          Vault
	engine         core.SearchEngine
	exporter       core.Exporter
	plugins        core.PluginHost
	exportSettings *exportSettings
}

// application relie Bubble Tea à l'écran en cours.
type application struct {
	services // library est vide tant que la base est fermée.
	current  screen
	width    int
	height   int

	// waitingNotice attend un écran qui puisse le montrer.
	waitingNotice string
}

// libraryOpenedMsg annonce que la phrase de passe a ouvert les données.
type libraryOpenedMsg struct {
	library *core.Library
}

// Run affiche l'application jusqu'à ce que l'utilisateur la quitte.
func Run(ctx context.Context, components Components) error {
	app := newApplication(components)
	_, runError := tea.NewProgram(app, tea.WithContext(ctx)).Run()

	// Si le terminal a été fermé brutalement, le texte en cours est encore
	// là : on l'enregistre avant de fermer la base.
	closeError := app.close()

	wasInterrupted := errors.Is(runError, tea.ErrInterrupted) || ctx.Err() != nil
	if wasInterrupted {
		return closeError
	}
	return errors.Join(runError, closeError)
}

func newApplication(components Components) *application {
	app := &application{services: services{
		vault:          components.Vault,
		engine:         components.Engine,
		exporter:       components.Exporter,
		plugins:        components.Plugins,
		exportSettings: defaultExportSettings(),
	}}
	if app.vault.Exists() {
		app.current = newUnlockForm(app.vault)
	} else {
		app.current = newCreationForm(app.vault)
	}
	return app
}

func (app *application) close() error {
	// Une recherche, un export ou une commande doit avoir cessé de lire la base avant sa fermeture.
	if working, isWorking := app.current.(worker); isWorking {
		working.Pause()
	}
	var saveError error
	if editing, needsSaving := app.current.(closer); needsSaving {
		saveError = editing.SaveBeforeClosing()
	}
	if app.library == nil {
		return saveError
	}
	app.plugins.Stop()
	return errors.Join(saveError, app.library.Close())
}

func (app *application) Init() tea.Cmd {
	return startCursor
}

func (app *application) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		app.width, app.height = message.Width, message.Height
		app.current.Resize(app.width, app.height)
		return app, nil

	case libraryOpenedMsg:
		app.library = message.library
		return app, tea.Batch(app.show(newBrowser(&app.services)), app.startPlugins())

	case pluginsStartedMsg:
		app.notify(consentNotice(app.plugins.Plugins()))

	case pluginMessageMsg:
		app.notify(message.text)
		return app, app.waitForPluginMessage()

	case tea.KeyPressMsg:
		if message.String() == "ctrl+c" {
			return app.quitSafely()
		}
	}

	next, command := app.current.Update(message)
	if next != app.current {
		command = tea.Batch(command, app.show(next))
	}
	return app, command
}

// quitSafely ne quitte que si le texte en cours a pu être enregistré.
func (app *application) quitSafely() (tea.Model, tea.Cmd) {
	if editing, needsSaving := app.current.(closer); needsSaving {
		if err := editing.SaveBeforeClosing(); err != nil {
			return app, nil
		}
	}
	return app, tea.Quit
}

func (app *application) show(next screen) tea.Cmd {
	if working, isWorking := app.current.(worker); isWorking {
		working.Pause()
	}
	app.current = next
	app.current.Resize(app.width, app.height)
	app.notify(app.waitingNotice)
	if working, isWorking := app.current.(worker); isWorking {
		return working.Resume()
	}
	return nil
}

func (app *application) View() tea.View {
	content := ""
	if app.width > 0 && app.height > 0 {
		content = app.current.View()
	}
	view := tea.NewView(content)
	view.AltScreen = true
	view.WindowTitle = "Notes"
	return view
}
