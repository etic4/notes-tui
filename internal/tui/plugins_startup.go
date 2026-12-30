package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// pluginsStartedMsg annonce que les plugins autorisés ont démarré.
type pluginsStartedMsg struct{}

// pluginMessageMsg porte un message envoyé par un plugin de lui-même.
type pluginMessageMsg struct {
	text string
}

// startPlugins démarre les plugins en arrière-plan : les notes s'affichent
// sans les attendre.
func (app *application) startPlugins() tea.Cmd {
	host, library := app.plugins, app.library
	start := func() tea.Msg {
		host.Start(library)
		return pluginsStartedMsg{}
	}
	return tea.Batch(start, app.waitForPluginMessage())
}

func (app *application) waitForPluginMessage() tea.Cmd {
	messages := app.plugins.Messages()
	return func() tea.Msg {
		return pluginMessageMsg{text: <-messages}
	}
}

// notify montre un message, ou le garde jusqu'à un écran qui le permette.
func (app *application) notify(text string) {
	if text == "" {
		return
	}
	target, canShow := app.current.(notifiable)
	if !canShow {
		app.waitingNotice = text
		return
	}
	app.waitingNotice = ""
	target.ShowNotice(printable(text))
}

func consentNotice(infos []core.PluginInfo) string {
	switch count := countAwaiting(infos); count {
	case 0:
		return ""
	case 1:
		return "1 plugin à autoriser : touche « : »"
	default:
		return fmt.Sprintf("%d plugins à autoriser : touche « : »", count)
	}
}
