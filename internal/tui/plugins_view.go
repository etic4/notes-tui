package tui

import (
	"fmt"

	"github.com/charmbracelet/x/ansi"

	"notes-tui/internal/core"
)

// rows renvoie le nombre de lignes visibles : la saisie en occupe une.
func (p *pluginScreen) rows() int {
	return max(1, bodyHeight(p.height)-1)
}

func (p *pluginScreen) View() string {
	title := "Commandes des plugins"
	if p.isManaging {
		title = "Plugins"
	}
	content := frame{
		width:       p.width,
		height:      p.height,
		headerLeft:  styleTitle.Render(title),
		headerRight: styleFaint.Render(p.consentReminder()),
		top:         []string{styleKey.Render(searchPrompt) + p.input.View()},
		footer:      p.footer(),
	}
	if p.selected.count == 0 {
		content.right = p.emptyLines()
		return content.render()
	}
	if p.width < narrowWidth {
		content.right = p.listLines(p.width)
		return content.render()
	}
	content.leftWidth = listWidth(p.width)
	content.left = p.listLines(content.leftWidth)
	content.right = p.detailLines()
	return content.render()
}

func (p *pluginScreen) footer() string {
	switch {
	case p.isBusy:
		return "Un instant…   " + renderHints([]hint{{"Échap", "interrompre"}})
	case p.question != nil:
		return p.question.View(p.width)
	case p.status != "":
		return p.status
	}
	return renderHints(p.actions.hints(levelPlugins))
}

// consentReminder signale, depuis les commandes, les plugins à autoriser.
func (p *pluginScreen) consentReminder() string {
	count := countAwaiting(p.infos)
	if p.isManaging || count == 0 {
		return ""
	}
	return fmt.Sprintf("%d à autoriser", count)
}

func countAwaiting(infos []core.PluginInfo) int {
	count := 0
	for _, info := range infos {
		if info.Status.AwaitsConsent() {
			count++
		}
	}
	return count
}

func (p *pluginScreen) emptyLines() []string {
	width := max(1, p.width-2)
	switch {
	case len(p.infos) == 0 && p.plugins.Location() == "":
		return indent(wrapLines("\nAucun plugin : votre dossier personnel est inconnu.", width, 0))
	case len(p.infos) == 0:
		text := "\nAucun plugin. Chacun est un dossier avec un fichier main.lua, à placer dans :\n" + p.plugins.Location()
		return indent(wrapLines(text, width, 0))
	case !p.isManaging && len(p.commands) == 0:
		return indent(wrapLines("\nAucune commande. Tab montre les plugins.", width, 0))
	default:
		return []string{"", styleFaint.Render(margin + "Aucun résultat.")}
	}
}

func (p *pluginScreen) listLines(width int) []string {
	var lines []string
	first, end := p.selected.visibleRange()
	for index := first; index < end; index++ {
		left, right, rightLimit := "", "", width/2
		if p.isManaging {
			left, right = p.shownInfos[index].Name, p.shownInfos[index].Status.Label()
		} else {
			left, right, rightLimit = p.shownCommands[index].Name, p.shownCommands[index].Plugin, width/4
		}
		// Le nom d'une commande compte plus que celui de son plugin.
		right = margin + ansi.Truncate(printable(right), max(1, rightLimit), "…") + margin
		lines = append(lines, renderRow(margin+printable(left), right, width, index == p.selected.index, false))
	}
	return lines
}

// detailLines décrit la ligne choisie, dans la colonne de droite.
func (p *pluginScreen) detailLines() []string {
	width := previewTextWidth(p.width)
	if command, exists := p.currentCommand(); exists {
		return indent(wrapLines(command.Description, width, 0))
	}
	info, _ := p.currentPlugin()
	lines := wrapLines(capitalize(info.Status.Label())+"\n\nCode exécuté :\n"+info.Path, width, 0)
	if info.Error != "" {
		lines = append(lines, "")
		for _, line := range wrapLines(capitalize(info.Error), width, 0) {
			lines = append(lines, styleError.Render(line))
		}
	}
	if info.Status.AwaitsConsent() {
		advice := "\nUn plugin autorisé peut lire et modifier toutes vos notes. Lisez son code avant d'accepter."
		lines = append(lines, wrapLines(advice, width, 0)...)
	}
	return indent(lines)
}
