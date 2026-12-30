package tui

import "strings"

const (
	// narrowWidth est la largeur sous laquelle une seule colonne s'affiche.
	narrowWidth = 70
	// frameHeight compte les lignes fixes : titre, deux filets et aide.
	frameHeight = 4
	// margin est l'espace laissé à gauche de chaque texte.
	margin = " "
)

// frame décrit un écran complet : un titre, un corps et une ligne d'aide.
type frame struct {
	width, height int
	headerLeft    string
	headerRight   string
	top           []string // Lignes placées au-dessus des colonnes.
	left          []string
	leftWidth     int // Zéro quand il n'y a qu'une colonne.
	right         []string
	footer        string
}

// bodyHeight renvoie le nombre de lignes disponibles pour le corps.
func bodyHeight(height int) int {
	return max(1, height-frameHeight)
}

// listWidth renvoie la largeur de la colonne de gauche.
func listWidth(width int) int {
	if width < narrowWidth {
		return width
	}
	return min(44, width*2/5)
}

// previewTextWidth renvoie la largeur du texte d'une note : celle de la
// colonne de droite, ou de tout l'écran s'il est étroit.
func previewTextWidth(width int) int {
	if width >= narrowWidth {
		width -= listWidth(width) + 1
	}
	return max(1, width-2)
}

// render assemble l'écran, ligne par ligne.
func (content frame) render() string {
	hasTwoColumns := content.leftWidth > 0
	rows := max(1, bodyHeight(content.height)-len(content.top))
	lines := make([]string, 0, content.height)

	lines = append(lines, fitBetween(margin+content.headerLeft, content.headerRight+margin, content.width))
	for _, line := range content.top {
		lines = append(lines, fit(line, content.width))
	}
	lines = append(lines, content.rule("┬"))
	for row := range rows {
		if !hasTwoColumns {
			lines = append(lines, fit(lineAt(content.right, row), content.width))
			continue
		}
		rightWidth := content.width - content.leftWidth - 1
		left := fit(lineAt(content.left, row), content.leftWidth)
		right := fit(lineAt(content.right, row), rightWidth)
		lines = append(lines, left+styleFaint.Render("│")+right)
	}
	lines = append(lines, content.rule("┴"))
	lines = append(lines, fit(margin+content.footer, content.width))
	return strings.Join(lines, "\n")
}

// rule trace un filet, avec une jonction au niveau de la séparation.
func (content frame) rule(junction string) string {
	if content.leftWidth == 0 {
		return styleFaint.Render(strings.Repeat("─", content.width))
	}
	rightWidth := content.width - content.leftWidth - 1
	return styleFaint.Render(strings.Repeat("─", content.leftWidth) + junction + strings.Repeat("─", max(0, rightWidth)))
}

func lineAt(lines []string, row int) string {
	if row < len(lines) {
		return lines[row]
	}
	return ""
}

// indent ajoute la marge devant chaque ligne.
func indent(lines []string) []string {
	indented := make([]string, len(lines))
	for index, line := range lines {
		indented[index] = margin + line
	}
	return indented
}
