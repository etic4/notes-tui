package core

import "time"

// NoteID identifie une note dans la base.
type NoteID int64

// NoteSummary contient ce qu'il faut pour afficher une note dans une liste.
// Le contenu en est absent : une liste de plusieurs milliers de notes reste
// ainsi rapide à charger.
type NoteSummary struct {
	ID         NoteID
	NotebookID NotebookID
	Title      string
	Priority   Priority
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Note est une note complète, avec son contenu.
type Note struct {
	NoteSummary
	Body string
}
