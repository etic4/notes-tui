package tui

import (
	tea "charm.land/bubbletea/v2"
)

// helpScreen montre le dossier des données et les touches utilisables là où l'on se trouvait.
type helpScreen struct {
	back          screen
	location      string // Dossier des données.
	keyLines      []string
	lines         []string
	selected      selection
	width, height int
}

func newHelpScreen(back screen, actions *actionRegistry, current level, location string) *helpScreen {
	const keyColumnWidth = 10
	help := &helpScreen{back: back, location: location}
	for _, item := range actions.actions {
		for _, availableLevel := range item.levels {
			if availableLevel == current {
				key := styleKey.Render(fit(item.displayKeys, keyColumnWidth))
				help.keyLines = append(help.keyLines, key+item.description)
			}
		}
	}
	return help
}

func (help *helpScreen) Resize(width, height int) {
	help.width, help.height = width, height
	help.lines = wrapLines("Vos données : "+help.location, max(1, width-2), 0)
	help.lines = append(help.lines, "")
	help.lines = append(help.lines, help.keyLines...)
	help.selected.count = max(1, len(help.lines)-bodyHeight(height)+1)
	help.selected.setHeight(1)
}

func (help *helpScreen) Update(message tea.Msg) (screen, tea.Cmd) {
	key, isKey := message.(tea.KeyPressMsg)
	if !isKey {
		return help, nil
	}
	switch key.String() {
	case "up", "k":
		help.selected.moveTo(help.selected.index - 1)
	case "down", "j":
		help.selected.moveTo(help.selected.index + 1)
	case "esc", "?", "f1", "q", "enter":
		return help.back, nil
	}
	return help, nil
}

func (help *helpScreen) View() string {
	return frame{
		width:      help.width,
		height:     help.height,
		headerLeft: styleTitle.Render("Aide"),
		right:      indent(help.lines[help.selected.index:]),
		footer:     renderHints([]hint{{"↑ ↓", "défiler"}, {"Échap", "retour"}}),
	}.render()
}
