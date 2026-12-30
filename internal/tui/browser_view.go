package tui

import (
	"strconv"
	"strings"

	"notes-tui/internal/core"
)

const dateFormat = "02/01/2006 15:04"

func (b *browser) View() string {
	content := frame{
		width:       b.width,
		height:      b.height,
		headerLeft:  styleTitle.Render(b.headerTitle()),
		headerRight: styleFaint.Render("tri : " + b.currentOrder().Label()),
		footer:      b.footer(),
	}

	isNarrow := b.width < narrowWidth
	switch {
	case !isNarrow:
		content.leftWidth = listWidth(b.width)
		content.left = b.listLines(content.leftWidth)
		content.right = b.previewLines()
	case b.level == levelReader:
		content.right = b.previewLines()
	default:
		content.right = b.listLines(b.width)
	}
	return content.render()
}

func (b *browser) headerTitle() string {
	if b.level == levelNotebooks {
		return "Carnets"
	}
	notebook, _ := b.currentNotebook()
	return notebook.Name
}

func (b *browser) currentOrder() core.SortOrder {
	if b.level == levelNotebooks {
		return b.notebookOrder
	}
	return b.noteOrder
}

func (b *browser) footer() string {
	if b.question != nil {
		return b.question.View(b.width)
	}
	if b.status != "" {
		return b.status
	}
	return renderHints(b.actions.hints(b.level))
}

// listLines dessine la colonne de gauche : les carnets ou les notes.
func (b *browser) listLines(width int) []string {
	if b.level == levelNotebooks {
		return b.notebookLines(width)
	}
	return b.noteListLines(width)
}

func (b *browser) notebookLines(width int) []string {
	if len(b.notebooks) == 0 {
		return []string{"", styleFaint.Render(margin + "Aucun carnet. n pour en créer un.")}
	}
	var lines []string
	first, end := b.notebookAt.visibleRange()
	for index := first; index < end; index++ {
		notebook := b.notebooks[index]
		count := strconv.Itoa(notebook.NoteCount) + margin
		isSelected := index == b.notebookAt.index
		lines = append(lines, b.renderRow(margin+notebook.Name, count, width, isSelected))
	}
	return lines
}

func (b *browser) noteListLines(width int) []string {
	if len(b.notes) == 0 {
		return []string{"", styleFaint.Render(margin + "Aucune note. n pour en créer une.")}
	}
	var lines []string
	first, end := b.noteAt.visibleRange()
	for index := first; index < end; index++ {
		isSelected := index == b.noteAt.index
		lines = append(lines, b.renderRow(noteLabel(b.notes[index]), margin, width, isSelected))
	}
	return lines
}

// renderRow dessine une ligne de liste. La ligne choisie est en évidence, un
// peu moins quand on est en train de lire la note.
func (b *browser) renderRow(left, right string, width int, isSelected bool) string {
	switch {
	case !isSelected:
		return fitBetween(left, styleFaint.Render(right), width)
	case b.level == levelReader:
		return styleInactive.Render(fitBetween(left, right, width))
	default:
		return styleSelected.Render(fitBetween(left, right, width))
	}
}

// noteLabel place la priorité devant le titre, dans une colonne fixe.
func noteLabel(note core.NoteSummary) string {
	marks := strings.Repeat("!", int(note.Priority))
	return margin + fit(marks, 3) + " " + note.Title
}

// previewLines dessine la colonne de droite : le début du carnet choisi, ou
// la note choisie.
func (b *browser) previewLines() []string {
	if b.level == levelNotebooks {
		var lines []string
		for _, note := range b.notebookPreview {
			lines = append(lines, styleFaint.Render(noteLabel(note)))
		}
		return lines
	}
	if !b.hasNote {
		return nil
	}
	return b.noteLines[min(b.readerAt.index, len(b.noteLines)):]
}

// layoutNote prépare le titre, la date et le contenu d'une note.
func (b *browser) layoutNote(note core.Note, lineLimit int) []string {
	width := b.width
	if width >= narrowWidth {
		width -= listWidth(b.width) + 1
	}
	textWidth := max(1, width-2)

	details := "Modifiée le " + note.UpdatedAt.Format(dateFormat)
	if note.Priority != core.PriorityNone {
		details += " · priorité " + note.Priority.Label()
	}
	var lines []string
	for _, line := range wrapLines(note.Title, textWidth, 0) {
		lines = append(lines, styleTitle.Render(line))
	}
	lines = append(lines, styleFaint.Render(details), "")
	lines = append(lines, wrapLines(note.Body, textWidth, lineLimit)...)
	return indent(lines)
}
