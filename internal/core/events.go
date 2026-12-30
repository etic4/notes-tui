package core

import "sync"

// EventKind nomme ce qui vient de se produire dans les données.
type EventKind string

const (
	EventNotebookCreated EventKind = "notebook.created"
	EventNotebookRenamed EventKind = "notebook.renamed"
	EventNotebookDeleted EventKind = "notebook.deleted"
	EventNoteCreated     EventKind = "note.created"
	EventNoteUpdated     EventKind = "note.updated"
	EventNoteDeleted     EventKind = "note.deleted"
	EventNotesExported   EventKind = "notes.exported"
)

// Event décrit un changement. NoteID vaut zéro pour un événement de carnet.
type Event struct {
	Kind       EventKind
	NotebookID NotebookID
	NoteID     NoteID

	// Pour un export seulement : le dossier et le nombre de fichiers écrits.
	Directory string
	FileCount int

	// FromPlugin distingue ce qu'un plugin a changé. Les plugins ne reçoivent
	// pas ces événements : deux d'entre eux pourraient se répondre sans fin.
	FromPlugin bool
}

// EventHandler réagit à un événement.
type EventHandler func(Event)

// EventBus prévient les abonnés de chaque changement réussi.
// Les plugins l'écoutent.
type EventBus struct {
	mutex    sync.RWMutex
	handlers []EventHandler
}

// Subscribe ajoute un abonné. Il est appelé pendant l'enregistrement : il
// doit répondre tout de suite, et confier un travail long à une autre goroutine.
func (bus *EventBus) Subscribe(handler EventHandler) {
	bus.mutex.Lock()
	defer bus.mutex.Unlock()
	bus.handlers = append(bus.handlers, handler)
}

func (bus *EventBus) publish(event Event) {
	bus.mutex.RLock()
	defer bus.mutex.RUnlock()
	for _, handler := range bus.handlers {
		handler(event)
	}
}
