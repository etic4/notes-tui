package core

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
}

// EventHandler réagit à un événement.
type EventHandler func(Event)

// EventBus prévient les abonnés de chaque changement réussi.
// C'est l'un des points d'accroche du futur système de plugins.
type EventBus struct {
	handlers []EventHandler
}

// Subscribe ajoute un abonné. Les abonnements se font au démarrage,
// avant la première modification.
func (bus *EventBus) Subscribe(handler EventHandler) {
	bus.handlers = append(bus.handlers, handler)
}

func (bus *EventBus) publish(event Event) {
	for _, handler := range bus.handlers {
		handler(event)
	}
}
