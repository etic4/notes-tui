package tui

import (
	"fmt"

	"github.com/charmbracelet/x/ansi"
)

const searchPrompt = margin + "› "

// ansiWidth mesure un texte en colonnes de terminal.
func ansiWidth(text string) int {
	return ansi.StringWidth(text)
}

// rows renvoie le nombre de résultats visibles : la saisie occupe une ligne.
func (search *searchScreen) rows() int {
	return max(1, bodyHeight(search.height)-1)
}

func (search *searchScreen) View() string {
	content := frame{
		width:       search.width,
		height:      search.height,
		headerLeft:  styleTitle.Render(search.headerTitle()),
		headerRight: styleFaint.Render(search.countLabel()),
		top:         []string{styleKey.Render(searchPrompt) + search.input.View()},
		footer:      search.footer(),
	}
	if search.width < narrowWidth {
		content.right = search.resultLines(search.width)
		return content.render()
	}
	content.leftWidth = listWidth(search.width)
	content.left = search.resultLines(content.leftWidth)
	content.right = search.preview
	return content.render()
}

func (search *searchScreen) headerTitle() string {
	scope := "tous les carnets"
	if !search.isGlobal {
		scope = printable(search.notebook.Name)
	}
	return "Recherche · " + search.mode.Label() + " · " + scope
}

// countLabel annonce le nombre de résultats, et si la liste est coupée.
func (search *searchScreen) countLabel() string {
	switch {
	case !search.hasResults || search.totalCount == 0:
		return ""
	case search.totalCount > len(search.results):
		return fmt.Sprintf("%d sur %d", len(search.results), search.totalCount)
	case search.totalCount == 1:
		return "1 résultat"
	default:
		return fmt.Sprintf("%d résultats", search.totalCount)
	}
}

func (search *searchScreen) footer() string {
	if search.status != "" {
		return search.status
	}
	return renderHints(search.actions.hints(levelSearch))
}

func (search *searchScreen) resultLines(width int) []string {
	if len(search.results) == 0 {
		if !search.hasResults {
			return nil
		}
		return []string{"", styleFaint.Render(margin + "Aucun résultat.")}
	}
	var lines []string
	first, end := search.resultAt.visibleRange()
	for index := first; index < end; index++ {
		result := search.results[index]
		notebookName := margin
		if search.shownQuery.NotebookID == 0 {
			// Le nom du carnet ne prend jamais plus du tiers de la ligne.
			name := ansi.Truncate(printable(result.NotebookName), max(1, width/3), "…")
			notebookName = margin + name + margin
		}
		isSelected := index == search.resultAt.index
		lines = append(lines, renderRow(margin+printable(result.Note.Title), notebookName, width, isSelected, false))
	}
	return lines
}
