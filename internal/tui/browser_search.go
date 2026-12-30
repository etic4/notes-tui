package tui

import (
	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// search ouvre une recherche depuis l'endroit où l'on se trouve.
func (b *browser) search() (screen, tea.Cmd) {
	return newSearchScreen(b), nil
}

// newReaderFromSearch ouvre une note trouvée par une recherche. C'est un
// navigateur ordinaire, placé dans le bon carnet et sur la bonne note.
func newReaderFromSearch(origin *searchScreen, note core.NoteSummary) (*browser, error) {
	b := newBrowser(origin.services)
	b.actions = origin.actions
	b.notebookOrder = origin.back.notebookOrder
	b.noteOrder = origin.back.noteOrder
	b.openedFrom = origin
	if err := b.placeOn(note); err != nil {
		return nil, err
	}
	b.Resize(origin.width, origin.height)
	b.moveToFirstMatch()
	return b, nil
}

// placeOn ouvre une note en lecture, dans le bon carnet.
func (b *browser) placeOn(note core.NoteSummary) error {
	b.clearMarks()
	b.level = levelReader
	b.readerAt.moveTo(0)
	b.reloadNotebooks(note.NotebookID)
	b.reloadNotes(note.ID)
	if current, exists := b.currentNote(); !exists || current.ID != note.ID {
		return core.ErrNotFound
	}
	return nil
}

// moveToFirstMatch fait défiler la note jusqu'à la première correspondance.
func (b *browser) moveToFirstMatch() {
	highlights := b.engine.Highlight(b.note, b.openedFrom.shownQuery)
	isMatchInBody := len(highlights.Title) == 0 && len(highlights.Body) > 0
	if !isMatchInBody {
		return
	}
	headingHeight := len(layoutHeading(b.note, highlights, previewTextWidth(b.width)))
	match := headingHeight + firstHighlightedLine(b.noteLines[headingHeight:])
	b.readerAt.moveTo(match - contextLines)
}

// afterDeletionFromSearch revient aux résultats, sauf si la note est restée.
func (b *browser) afterDeletionFromSearch(err error) (screen, tea.Cmd) {
	if err != nil {
		return nil, nil
	}
	return b.openedFrom, nil
}

// refreshed relit les données au retour d'une recherche, qui a pu modifier ou
// supprimer des notes. Elle renvoie l'écran à montrer.
func (b *browser) refreshed() screen {
	notebook, _ := b.currentNotebook()
	note, _ := b.currentNote()
	b.reloadNotebooks(notebook.ID)
	if b.level == levelNotebooks {
		return b
	}
	b.reloadNotes(note.ID)
	current, _ := b.currentNote()
	isNoteGone := b.level == levelReader && current.ID != note.ID
	if !isNoteGone {
		return b
	}
	if b.openedFrom != nil {
		return b.openedFrom
	}
	b.level = levelNotes
	b.readerAt.moveTo(0)
	b.refreshPreview()
	return b
}
