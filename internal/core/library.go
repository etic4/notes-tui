// Package core contient les règles de l'application : carnets, notes, tris
// et événements. Il ne connaît ni l'écran, ni la base, ni le chiffrement.
package core

import (
	"context"
	"time"
)

// Library réunit toutes les actions possibles sur les carnets et les notes.
// Elle vérifie les données, puis confie leur conservation au Repository.
type Library struct {
	Events *EventBus

	repository Repository
	now        func() time.Time
	// isPlugin marque les changements comme venant d'un plugin.
	isPlugin bool
}

// NewLibrary crée une bibliothèque au-dessus d'un stockage.
func NewLibrary(repository Repository) *Library {
	return &Library{Events: &EventBus{}, repository: repository, now: time.Now}
}

// ForPlugins renvoie la même bibliothèque, dont les changements sont annoncés
// comme venant d'un plugin.
func (library *Library) ForPlugins() *Library {
	copied := *library
	copied.isPlugin = true
	return &copied
}

func (library *Library) publish(event Event) {
	event.FromPlugin = library.isPlugin
	library.Events.publish(event)
}

// Close ferme le stockage.
func (library *Library) Close() error {
	return library.repository.Close()
}

// Notebooks renvoie tous les carnets dans l'ordre demandé.
func (library *Library) Notebooks(ctx context.Context, order SortOrder) ([]Notebook, error) {
	return library.repository.ListNotebooks(ctx, order)
}

// CreateNotebook crée un carnet vide.
func (library *Library) CreateNotebook(ctx context.Context, name string) (NotebookID, error) {
	name = cleanName(name)
	if name == "" {
		return 0, ErrEmptyName
	}
	now := library.now()
	id, err := library.repository.InsertNotebook(ctx, Notebook{Name: name, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		return 0, err
	}
	library.publish(Event{Kind: EventNotebookCreated, NotebookID: id})
	return id, nil
}

// RenameNotebook change le nom d'un carnet.
func (library *Library) RenameNotebook(ctx context.Context, id NotebookID, name string) error {
	name = cleanName(name)
	if name == "" {
		return ErrEmptyName
	}
	err := library.repository.RenameNotebook(ctx, Notebook{ID: id, Name: name, UpdatedAt: library.now()})
	if err != nil {
		return err
	}
	library.publish(Event{Kind: EventNotebookRenamed, NotebookID: id})
	return nil
}

// DeleteNotebook supprime un carnet et toutes ses notes.
func (library *Library) DeleteNotebook(ctx context.Context, id NotebookID) error {
	if err := library.repository.DeleteNotebook(ctx, id); err != nil {
		return err
	}
	library.publish(Event{Kind: EventNotebookDeleted, NotebookID: id})
	return nil
}

// Notes renvoie les notes d'un carnet, sans leur contenu.
func (library *Library) Notes(ctx context.Context, query NoteQuery) ([]NoteSummary, error) {
	return library.repository.ListNotes(ctx, query)
}

// Note charge une note complète.
func (library *Library) Note(ctx context.Context, id NoteID) (Note, error) {
	return library.repository.LoadNote(ctx, id)
}

// noteBatchSize est le nombre de notes chargées à la fois par EachNote.
const noteBatchSize = 500

// EachNote présente une à une les notes complètes d'un carnet, ou de tous si
// l'identifiant vaut zéro. Un seul lot est en mémoire à la fois, et le
// stockage reste disponible entre deux lots.
func (library *Library) EachNote(ctx context.Context, notebookID NotebookID, visit func(Note) error) error {
	query := NoteBatchQuery{NotebookID: notebookID, Limit: noteBatchSize}
	for {
		notes, err := library.repository.LoadNoteBatch(ctx, query)
		if err != nil {
			return err
		}
		for _, note := range notes {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := visit(note); err != nil {
				return err
			}
		}
		if len(notes) < query.Limit {
			return nil
		}
		query.After = notes[len(notes)-1].ID
	}
}

// CreateNote crée une note vide dans un carnet.
func (library *Library) CreateNote(ctx context.Context, notebookID NotebookID, title string) (NoteID, error) {
	title = cleanName(title)
	if title == "" {
		return 0, ErrEmptyName
	}
	now := library.now()
	note := Note{NoteSummary: NoteSummary{
		NotebookID: notebookID,
		Title:      title,
		CreatedAt:  now,
		UpdatedAt:  now,
	}}
	id, err := library.repository.InsertNote(ctx, note)
	if err != nil {
		return 0, err
	}
	library.publish(Event{Kind: EventNoteCreated, NotebookID: notebookID, NoteID: id})
	return id, nil
}

// SaveNote enregistre le titre et le contenu d'une note.
func (library *Library) SaveNote(ctx context.Context, id NoteID, title, body string) error {
	title = cleanName(title)
	if title == "" {
		return ErrEmptyName
	}
	note, err := library.repository.LoadNote(ctx, id)
	if err != nil {
		return err
	}
	body = cleanBody(body)
	if note.Title == title && note.Body == body {
		return nil
	}
	note.Title = title
	note.Body = body
	note.UpdatedAt = library.now()
	if err := library.repository.UpdateNoteContent(ctx, note); err != nil {
		return err
	}
	library.publish(Event{Kind: EventNoteUpdated, NotebookID: note.NotebookID, NoteID: id})
	return nil
}

// SetNotePriority change la priorité d'une note. La date de modification ne
// bouge pas : elle ne concerne que le titre et le contenu.
func (library *Library) SetNotePriority(ctx context.Context, note NoteSummary, priority Priority) error {
	if !priority.IsValid() {
		return ErrInvalidPriority
	}
	if err := library.repository.UpdateNotePriority(ctx, note.ID, priority); err != nil {
		return err
	}
	library.publish(Event{Kind: EventNoteUpdated, NotebookID: note.NotebookID, NoteID: note.ID})
	return nil
}

// DeleteNote supprime une note.
func (library *Library) DeleteNote(ctx context.Context, note NoteSummary) error {
	if err := library.repository.DeleteNote(ctx, note.ID); err != nil {
		return err
	}
	library.publish(Event{Kind: EventNoteDeleted, NotebookID: note.NotebookID, NoteID: note.ID})
	return nil
}

// PluginData lit une valeur conservée pour un plugin.
func (library *Library) PluginData(ctx context.Context, plugin, key string) (value string, exists bool, err error) {
	return library.repository.LoadPluginData(ctx, plugin, key)
}

// SetPluginData conserve une valeur pour un plugin.
func (library *Library) SetPluginData(ctx context.Context, plugin, key, value string) error {
	return library.repository.SavePluginData(ctx, plugin, key, value)
}

// DeletePluginData efface une valeur conservée pour un plugin.
func (library *Library) DeletePluginData(ctx context.Context, plugin, key string) error {
	return library.repository.DeletePluginData(ctx, plugin, key)
}
