package core

import "context"

// NoteQuery décrit une liste de notes à charger.
type NoteQuery struct {
	NotebookID NotebookID
	Order      SortOrder
	// Limit borne le nombre de résultats. Zéro signifie : toutes les notes.
	Limit int
}

// NoteBatchQuery décrit un lot de notes complètes, dans l'ordre des
// identifiants.
type NoteBatchQuery struct {
	// NotebookID limite le lot à un carnet. Zéro signifie : tous.
	NotebookID NotebookID
	// After est l'identifiant de la dernière note du lot précédent.
	After NoteID
	Limit int
}

// Repository est ce que le cœur attend d'un stockage. Le cœur ne sait pas
// qu'il s'agit de SQLite, ni que les données sont chiffrées.
type Repository interface {
	ListNotebooks(ctx context.Context, order SortOrder) ([]Notebook, error)
	InsertNotebook(ctx context.Context, notebook Notebook) (NotebookID, error)
	RenameNotebook(ctx context.Context, notebook Notebook) error
	DeleteNotebook(ctx context.Context, id NotebookID) error

	ListNotes(ctx context.Context, query NoteQuery) ([]NoteSummary, error)
	LoadNote(ctx context.Context, id NoteID) (Note, error)
	LoadNoteBatch(ctx context.Context, query NoteBatchQuery) ([]Note, error)
	InsertNote(ctx context.Context, note Note) (NoteID, error)
	UpdateNoteContent(ctx context.Context, note Note) error
	UpdateNotePriority(ctx context.Context, id NoteID, priority Priority) error
	DeleteNote(ctx context.Context, id NoteID) error

	LoadPluginData(ctx context.Context, plugin, key string) (value string, exists bool, err error)
	SavePluginData(ctx context.Context, plugin, key, value string) error
	DeletePluginData(ctx context.Context, plugin, key string) error

	Close() error
}
