package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// --- Sélection ---

// hasMarks indique si des éléments de la liste affichée sont sélectionnés.
func (b *browser) hasMarks() bool {
	switch b.level {
	case levelNotebooks:
		return len(b.markedNotebooks) > 0
	case levelNotes:
		return len(b.markedNotes) > 0
	default:
		return false
	}
}

// clearMarks vide la sélection. Elle ne survit pas à la liste qui la montre.
func (b *browser) clearMarks() {
	clear(b.markedNotebooks)
	clear(b.markedNotes)
}

func (b *browser) toggleMark() (screen, tea.Cmd) {
	if b.level == levelNotebooks {
		if notebook, exists := b.currentNotebook(); exists {
			b.markedNotebooks.toggle(notebook.ID)
		}
		return b, nil
	}
	if note, exists := b.currentNote(); exists {
		b.markedNotes.toggle(note.ID)
	}
	return b, nil
}

func (b *browser) unmarkAll() (screen, tea.Cmd) {
	b.clearMarks()
	return b, nil
}

// --- Export ---

// askExport demande où exporter la sélection, ou l'élément courant.
func (b *browser) askExport() (screen, tea.Cmd) {
	request, label, exists := b.exportTarget()
	if !exists {
		return b, nil
	}
	question, command := newExportDialog(b, request, label)
	b.question = question
	return b, command
}

// exportTarget décrit ce qui sera exporté, et comment le nommer à l'écran.
func (b *browser) exportTarget() (request core.ExportRequest, label string, exists bool) {
	notebook, hasNotebook := b.currentNotebook()
	if !hasNotebook {
		return request, "", false
	}
	if b.level == levelNotebooks {
		request.NotebookIDs = b.chosenNotebooks(notebook)
		return request, countLabel(len(request.NotebookIDs), "carnet", "carnets"), true
	}
	note, hasNote := b.currentNote()
	if !hasNote {
		return request, "", false
	}
	request.NotebookIDs = []core.NotebookID{notebook.ID}
	request.NoteIDs = b.chosenNotes(note)
	return request, countLabel(len(request.NoteIDs), "note", "notes"), true
}

func (b *browser) chosenNotebooks(current core.Notebook) []core.NotebookID {
	if len(b.markedNotebooks) == 0 {
		return []core.NotebookID{current.ID}
	}
	var ids []core.NotebookID
	for id := range b.markedNotebooks {
		ids = append(ids, id)
	}
	return ids
}

func (b *browser) chosenNotes(current core.NoteSummary) []core.NoteID {
	if len(b.markedNotes) == 0 {
		return []core.NoteID{current.ID}
	}
	var ids []core.NoteID
	for id := range b.markedNotes {
		ids = append(ids, id)
	}
	return ids
}

// Resume et Pause font du navigateur un worker : fermer l'application pendant
// un export l'interrompt avant de fermer la base.
func (b *browser) Resume() tea.Cmd { return nil }

func (b *browser) Pause() {
	if question, isExport := b.question.(*exportDialog); isExport {
		question.task.stop()
	}
}

func countLabel(count int, singular, plural string) string {
	if count <= 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}
	return fmt.Sprintf("%d %s", count, plural)
}
