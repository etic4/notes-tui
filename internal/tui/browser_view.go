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
		return b.markedNotebooks.title("Carnets", "sélectionné", "sélectionnés")
	}
	notebook, _ := b.currentNotebook()
	return b.markedNotes.title(notebook.Name, "sélectionnée", "sélectionnées")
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
	if b.hasMarks() {
		return renderHints(b.actions.selectionHints(b.level))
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
		lines = append(lines, renderRow(b.markedNotebooks.symbol(notebook.ID)+notebook.Name, count, width, isSelected, false))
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
		note := b.notes[index]
		isSelected := index == b.noteAt.index
		lines = append(lines, renderRow(b.markedNotes.symbol(note.ID)+noteLabel(note), margin, width, isSelected, b.level == levelReader))
	}
	return lines
}

// renderRow dessine une ligne de liste. La ligne choisie est en évidence, un
// peu moins quand on est en train de lire la note.
func renderRow(left, right string, width int, isSelected, isReading bool) string {
	switch {
	case !isSelected:
		return fitBetween(left, styleFaint.Render(right), width)
	case isReading:
		return styleInactive.Render(fitBetween(left, right, width))
	default:
		return styleSelected.Render(fitBetween(left, right, width))
	}
}

// noteLabel place la priorité devant le titre, dans une colonne fixe.
func noteLabel(note core.NoteSummary) string {
	marks := strings.Repeat("!", int(note.Priority))
	return fit(marks, 3) + " " + note.Title
}

// previewLines dessine la colonne de droite : le début du carnet choisi, ou
// la note choisie.
func (b *browser) previewLines() []string {
	if b.level == levelNotebooks {
		var lines []string
		for _, note := range b.notebookPreview {
			lines = append(lines, styleFaint.Render(margin+noteLabel(note)))
		}
		return lines
	}
	if !b.hasNote {
		return nil
	}
	return b.noteLines[min(b.readerAt.index, len(b.noteLines)):]
}
