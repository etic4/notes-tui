package core

import "time"

// NotebookID identifie un carnet dans la base.
type NotebookID int64

// Notebook est un carnet : un nom et un ensemble de notes.
type Notebook struct {
	ID        NotebookID
	Name      string
	NoteCount int
	CreatedAt time.Time
	UpdatedAt time.Time
}
