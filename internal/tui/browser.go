package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// browser est l'écran principal : les carnets, leurs notes et la lecture.
type browser struct {
	*services
	actions *actionRegistry

	// openedFrom est la recherche qui a ouvert cette note, s'il y en a une.
	// On y revient au lieu de revenir à la liste.
	openedFrom *searchScreen

	level         level
	notebooks     []core.Notebook
	notebookOrder core.SortOrder
	notebookAt    selection

	notes     []core.NoteSummary
	noteOrder core.SortOrder
	noteAt    selection

	// Éléments sélectionnés pour l'export.
	markedNotebooks markSet[core.NotebookID]
	markedNotes     markSet[core.NoteID]

	// Contenu de la colonne de droite.
	notebookPreview []core.NoteSummary
	note            core.Note
	hasNote         bool
	noteLines       []string
	readerAt        selection

	question dialog
	status   string // Message affiché jusqu'à la prochaine touche.

	width, height int
}

func newBrowser(shared *services) *browser {
	b := &browser{
		services:      shared,
		actions:       defaultActions(),
		notebookOrder: core.SortByTitle,
		noteOrder:     core.SortByDate,

		markedNotebooks: markSet[core.NotebookID]{},
		markedNotes:     markSet[core.NoteID]{},
	}
	b.reloadNotebooks(0)
	return b
}

func (b *browser) Resize(width, height int) {
	b.width, b.height = width, height
	rows := bodyHeight(height)
	b.notebookAt.setHeight(rows)
	b.noteAt.setHeight(rows)
	b.readerAt.setHeight(rows)
	b.refreshPreview()
}

func (b *browser) Update(message tea.Msg) (screen, tea.Cmd) {
	if finished, isFinished := message.(externalEditorFinishedMsg); isFinished {
		b.receiveExternalText(finished)
		return b, nil
	}
	if b.question != nil {
		return b.updateQuestion(message)
	}
	key, isKey := message.(tea.KeyPressMsg)
	if !isKey {
		return b, nil
	}
	b.status = ""
	if found, exists := b.actions.find(key.String(), b.level); exists {
		return found.run(b)
	}
	return b, nil
}

func (b *browser) updateQuestion(message tea.Msg) (screen, tea.Cmd) {
	isDone, next, command := b.question.Update(message)
	if isDone {
		b.question = nil
	}
	if next == nil {
		next = b
	}
	return next, command
}

// --- Messages ---

func (b *browser) showSuccess(text string) {
	b.status = styleSuccess.Render(text)
}

// ShowNotice montre un message venu d'un plugin.
func (b *browser) ShowNotice(text string) { b.status = text }

func (b *browser) showError(err error) {
	b.status = styleError.Render(capitalize(err.Error()))
}

// --- Chargement ---

// reloadNotebooks relit les carnets et garde le même carnet choisi, même si
// son rang a changé.
func (b *browser) reloadNotebooks(selected core.NotebookID) {
	notebooks, err := b.library.Notebooks(context.Background(), b.notebookOrder)
	if err != nil {
		b.showError(err)
		return
	}
	b.notebooks = notebooks
	b.notebookAt.setCount(len(notebooks))
	existing := make(map[core.NotebookID]bool, len(notebooks))
	for index, notebook := range notebooks {
		existing[notebook.ID] = true
		if notebook.ID == selected {
			b.notebookAt.moveTo(index)
		}
	}
	b.markedNotebooks.keepOnly(existing)
	b.refreshPreview()
}

// reloadNotes relit les notes du carnet ouvert et garde la même note choisie.
func (b *browser) reloadNotes(selected core.NoteID) {
	notebook, exists := b.currentNotebook()
	if !exists {
		return
	}
	query := core.NoteQuery{NotebookID: notebook.ID, Order: b.noteOrder}
	notes, err := b.library.Notes(context.Background(), query)
	if err != nil {
		b.showError(err)
		return
	}
	b.notes = notes
	b.noteAt.setCount(len(notes))
	existing := make(map[core.NoteID]bool, len(notes))
	for index, note := range notes {
		existing[note.ID] = true
		if note.ID == selected {
			b.noteAt.moveTo(index)
		}
	}
	b.markedNotes.keepOnly(existing)
	b.refreshPreview()
}

// refreshPreview charge ce que montre la colonne de droite.
func (b *browser) refreshPreview() {
	if b.height == 0 {
		return
	}
	if b.level == levelNotebooks {
		b.refreshNotebookPreview()
		return
	}
	b.refreshNotePreview()
}

func (b *browser) refreshNotebookPreview() {
	b.notebookPreview = nil
	notebook, exists := b.currentNotebook()
	if !exists {
		return
	}
	query := core.NoteQuery{NotebookID: notebook.ID, Order: b.noteOrder, Limit: bodyHeight(b.height)}
	notes, err := b.library.Notes(context.Background(), query)
	if err != nil {
		b.showError(err)
		return
	}
	b.notebookPreview = notes
}

func (b *browser) refreshNotePreview() {
	b.hasNote = false
	b.noteLines = nil
	summary, exists := b.currentNote()
	if !exists {
		return
	}
	note, err := b.library.Note(context.Background(), summary.ID)
	if err != nil {
		b.showError(err)
		return
	}
	b.note = note
	b.hasNote = true

	// En aperçu, seules les lignes visibles sont mises en page.
	lineLimit := bodyHeight(b.height)
	if b.level == levelReader {
		lineLimit = 0
	}
	var highlights core.Highlights
	if b.openedFrom != nil {
		highlights = b.engine.Highlight(note, b.openedFrom.shownQuery)
	}
	width := previewTextWidth(b.width)
	lines := layoutHeading(note, highlights, width)
	lines = append(lines, wrapHighlighted(note.Body, highlights.Body, width, lineLimit)...)
	b.noteLines = indent(lines)
	b.readerAt.count = max(1, len(b.noteLines)-bodyHeight(b.height)+1)
	b.readerAt.setHeight(1)
}

func (b *browser) currentNotebook() (core.Notebook, bool) {
	if b.notebookAt.index >= len(b.notebooks) {
		return core.Notebook{}, false
	}
	return b.notebooks[b.notebookAt.index], true
}

func (b *browser) currentNote() (core.NoteSummary, bool) {
	if b.noteAt.index >= len(b.notes) {
		return core.NoteSummary{}, false
	}
	return b.notes[b.noteAt.index], true
}

// --- Déplacements ---

// activeSelection renvoie la liste, ou le texte, que les flèches déplacent.
func (b *browser) activeSelection() *selection {
	switch b.level {
	case levelNotebooks:
		return &b.notebookAt
	case levelNotes:
		return &b.noteAt
	default:
		return &b.readerAt
	}
}

func (b *browser) moveSelectionTo(index int) (screen, tea.Cmd) {
	active := b.activeSelection()
	previous := active.index
	active.moveTo(index)
	hasMoved := active.index != previous
	if hasMoved && b.level != levelReader {
		b.refreshPreview()
	}
	return b, nil
}

func (b *browser) move(distance int) (screen, tea.Cmd) {
	return b.moveSelectionTo(b.activeSelection().index + distance)
}

func (b *browser) moveToStart() (screen, tea.Cmd) {
	return b.moveSelectionTo(0)
}

func (b *browser) moveToEnd() (screen, tea.Cmd) {
	return b.moveSelectionTo(b.activeSelection().count - 1)
}

func (b *browser) pageSize() int {
	return max(1, bodyHeight(b.height)-1)
}

func (b *browser) open() (screen, tea.Cmd) {
	switch b.level {
	case levelNotebooks:
		if _, exists := b.currentNotebook(); !exists {
			return b, nil
		}
		b.clearMarks()
		b.level = levelNotes
		b.noteAt = selection{height: b.noteAt.height}
		b.reloadNotes(0)
	case levelNotes:
		if _, exists := b.currentNote(); !exists {
			return b, nil
		}
		b.clearMarks()
		b.level = levelReader
		b.readerAt.moveTo(0)
		b.refreshPreview()
	}
	return b, nil
}

func (b *browser) goBack() (screen, tea.Cmd) {
	if b.hasMarks() {
		return b.unmarkAll()
	}
	switch b.level {
	case levelReader:
		if b.openedFrom != nil {
			return b.openedFrom, nil
		}
		b.level = levelNotes
		b.readerAt.moveTo(0)
		b.refreshPreview()
	case levelNotes:
		b.level = levelNotebooks
		notebook, _ := b.currentNotebook()
		b.reloadNotebooks(notebook.ID)
	}
	return b, nil
}

// --- Création, renommage et suppression ---

func (b *browser) ask(label, value string, accept func(string) (screen, tea.Cmd, error)) (screen, tea.Cmd) {
	question, command := newTextDialog(label, value, accept)
	b.question = question
	return b, command
}

func (b *browser) askNewNotebook() (screen, tea.Cmd) {
	return b.ask("Nouveau carnet", "", func(name string) (screen, tea.Cmd, error) {
		id, err := b.library.CreateNotebook(context.Background(), name)
		if err != nil {
			return nil, nil, err
		}
		b.reloadNotebooks(id)
		return nil, nil, nil
	})
}

func (b *browser) askNewNote() (screen, tea.Cmd) {
	notebook, exists := b.currentNotebook()
	if !exists {
		return b, nil
	}
	return b.ask("Titre de la note", "", func(title string) (screen, tea.Cmd, error) {
		id, err := b.library.CreateNote(context.Background(), notebook.ID, title)
		if err != nil {
			return nil, nil, err
		}
		b.reloadNotes(id)
		next, command := b.edit()
		return next, command, nil
	})
}

func (b *browser) askRename() (screen, tea.Cmd) {
	if b.level == levelNotebooks {
		return b.askRenameNotebook()
	}
	return b.askRenameNote()
}

func (b *browser) askRenameNotebook() (screen, tea.Cmd) {
	notebook, exists := b.currentNotebook()
	if !exists {
		return b, nil
	}
	return b.ask("Nom du carnet", notebook.Name, func(name string) (screen, tea.Cmd, error) {
		if err := b.library.RenameNotebook(context.Background(), notebook.ID, name); err != nil {
			return nil, nil, err
		}
		b.reloadNotebooks(notebook.ID)
		return nil, nil, nil
	})
}

func (b *browser) askRenameNote() (screen, tea.Cmd) {
	if !b.hasNote {
		return b, nil
	}
	note := b.note
	return b.ask("Titre de la note", note.Title, func(title string) (screen, tea.Cmd, error) {
		if err := b.library.SaveNote(context.Background(), note.ID, title, note.Body); err != nil {
			return nil, nil, err
		}
		b.reloadNotes(note.ID)
		return nil, nil, nil
	})
}

func (b *browser) askDelete() (screen, tea.Cmd) {
	if b.level == levelNotebooks {
		return b.askDeleteNotebook()
	}
	return b.askDeleteNote()
}

func (b *browser) askDeleteNotebook() (screen, tea.Cmd) {
	notebook, exists := b.currentNotebook()
	if !exists {
		return b, nil
	}
	b.question = &confirmDialog{
		question: b.deletionQuestion(deleteNotebookQuestion(notebook)),
		accept: func() (screen, tea.Cmd) {
			if err := b.library.DeleteNotebook(context.Background(), notebook.ID); err != nil {
				b.showError(err)
			}
			b.reloadNotebooks(0)
			return nil, nil
		},
	}
	return b, nil
}

func (b *browser) askDeleteNote() (screen, tea.Cmd) {
	note, exists := b.currentNote()
	if !exists {
		return b, nil
	}
	b.question = &confirmDialog{
		question: b.deletionQuestion(fmt.Sprintf("Supprimer « %s » ?", note.Title)),
		accept: func() (screen, tea.Cmd) {
			err := b.library.DeleteNote(context.Background(), note)
			if err != nil {
				b.showError(err)
			}
			if b.openedFrom != nil {
				return b.afterDeletionFromSearch(err)
			}
			b.level = levelNotes
			b.reloadNotes(0)
			return nil, nil
		},
	}
	return b, nil
}

// --- Tri et priorité ---

func (b *browser) changeOrder() (screen, tea.Cmd) {
	if b.level == levelNotebooks {
		notebook, _ := b.currentNotebook()
		b.notebookOrder = b.notebookOrder.NextForNotebooks()
		b.reloadNotebooks(notebook.ID)
		return b, nil
	}
	note, _ := b.currentNote()
	b.noteOrder = b.noteOrder.NextForNotes()
	b.reloadNotes(note.ID)
	return b, nil
}

func (b *browser) changePriority() (screen, tea.Cmd) {
	note, exists := b.currentNote()
	if !exists {
		return b, nil
	}
	priority := note.Priority.Next()
	if err := b.library.SetNotePriority(context.Background(), note, priority); err != nil {
		b.showError(err)
		return b, nil
	}
	b.reloadNotes(note.ID)
	message := "Priorité " + priority.Label()
	if b.hasMarks() {
		message += " pour « " + note.Title + " » seulement"
	}
	b.showSuccess(message)
	return b, nil
}

// --- Autres écrans ---

func (b *browser) edit() (screen, tea.Cmd) {
	if !b.hasNote {
		return b, nil
	}
	editor, command, err := newEditor(b.library, b.note, b)
	if err != nil {
		b.showError(err)
		return b, nil
	}
	return editor, command
}

func (b *browser) changePassphrase() (screen, tea.Cmd) {
	return newChangeForm(b.vault, b), startCursor
}

func (b *browser) showHelp() (screen, tea.Cmd) {
	return newHelpScreen(b, b.actions, b.level, b.vault.Location()), nil
}

func (b *browser) quit() (screen, tea.Cmd) {
	return b, tea.Quit
}

// deletionQuestion précise, quand il y a une sélection, que la suppression ne
// la concerne pas : elle n'agit que sur l'élément courant.
func (b *browser) deletionQuestion(question string) string {
	if !b.hasMarks() {
		return question
	}
	return strings.Replace(question, "Supprimer", "Supprimer seulement", 1)
}

func deleteNotebookQuestion(notebook core.Notebook) string {
	switch notebook.NoteCount {
	case 0:
		return fmt.Sprintf("Supprimer « %s », vide ?", notebook.Name)
	case 1:
		return fmt.Sprintf("Supprimer « %s » et sa note ?", notebook.Name)
	default:
		return fmt.Sprintf("Supprimer « %s » et ses %d notes ?", notebook.Name, notebook.NoteCount)
	}
}
