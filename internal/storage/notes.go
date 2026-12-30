package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sqlite3 "github.com/ncruces/go-sqlite3"

	"notes-tui/internal/core"
)

// noteOrderClauses associe chaque tri à un index de la base.
var noteOrderClauses = map[core.SortOrder]string{
	core.SortByDate:     "updated_at DESC, id DESC",
	core.SortByTitle:    "sort_key, id",
	core.SortByPriority: "priority DESC, updated_at DESC, id DESC",
}

// ListNotes renvoie les notes d'un carnet, sans leur contenu.
func (database *Database) ListNotes(ctx context.Context, query core.NoteQuery) ([]core.NoteSummary, error) {
	limit := query.Limit
	if limit <= 0 {
		limit = -1 // Pour SQLite, une limite négative signifie : aucune.
	}
	rows, err := database.connection.QueryContext(ctx, `
		SELECT id, notebook_id, title, priority, created_at, updated_at
		FROM notes
		WHERE notebook_id = ?
		ORDER BY `+noteOrderClauses[query.Order]+`
		LIMIT ?`, query.NotebookID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var notes []core.NoteSummary
	for rows.Next() {
		var note core.NoteSummary
		var createdAt, updatedAt int64
		if err := rows.Scan(&note.ID, &note.NotebookID, &note.Title, &note.Priority, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		note.CreatedAt = time.UnixMilli(createdAt)
		note.UpdatedAt = time.UnixMilli(updatedAt)
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

// LoadNote renvoie une note avec son contenu.
func (database *Database) LoadNote(ctx context.Context, id core.NoteID) (core.Note, error) {
	var note core.Note
	var createdAt, updatedAt int64
	err := database.connection.QueryRowContext(ctx, `
		SELECT id, notebook_id, title, priority, created_at, updated_at, body
		FROM notes WHERE id = ?`, id).
		Scan(&note.ID, &note.NotebookID, &note.Title, &note.Priority, &createdAt, &updatedAt, &note.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Note{}, core.ErrNotFound
	}
	if err != nil {
		return core.Note{}, err
	}
	note.CreatedAt = time.UnixMilli(createdAt)
	note.UpdatedAt = time.UnixMilli(updatedAt)
	return note, nil
}

// InsertNote ajoute une note et rafraîchit la date de son carnet.
func (database *Database) InsertNote(ctx context.Context, note core.Note) (core.NoteID, error) {
	var id int64
	err := database.inTransaction(ctx, func(transaction *sql.Tx) error {
		result, err := transaction.ExecContext(ctx, `
			INSERT INTO notes (notebook_id, title, sort_key, priority, created_at, updated_at, body)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			note.NotebookID, note.Title, core.SortKey(note.Title), note.Priority,
			note.CreatedAt.UnixMilli(), note.UpdatedAt.UnixMilli(), note.Body)
		if errors.Is(err, sqlite3.CONSTRAINT_FOREIGNKEY) {
			return core.ErrNotFound
		}
		if err != nil {
			return err
		}
		if id, err = result.LastInsertId(); err != nil {
			return err
		}
		return touchNotebook(ctx, transaction, note)
	})
	return core.NoteID(id), err
}

// UpdateNoteContent enregistre le titre, le contenu et la date d'une note.
func (database *Database) UpdateNoteContent(ctx context.Context, note core.Note) error {
	return database.inTransaction(ctx, func(transaction *sql.Tx) error {
		result, err := transaction.ExecContext(ctx, `
			UPDATE notes SET title = ?, sort_key = ?, body = ?, updated_at = ? WHERE id = ?`,
			note.Title, core.SortKey(note.Title), note.Body, note.UpdatedAt.UnixMilli(), note.ID)
		if err := requireOneRow(result, err); err != nil {
			return err
		}
		return touchNotebook(ctx, transaction, note)
	})
}

// UpdateNotePriority change la priorité d'une note, et rien d'autre.
func (database *Database) UpdateNotePriority(ctx context.Context, id core.NoteID, priority core.Priority) error {
	result, err := database.connection.ExecContext(ctx, "UPDATE notes SET priority = ? WHERE id = ?", priority, id)
	return requireOneRow(result, err)
}

// DeleteNote supprime une note.
func (database *Database) DeleteNote(ctx context.Context, id core.NoteID) error {
	result, err := database.connection.ExecContext(ctx, "DELETE FROM notes WHERE id = ?", id)
	return requireOneRow(result, err)
}

// touchNotebook fait remonter le carnet dans le tri par date.
func touchNotebook(ctx context.Context, transaction *sql.Tx, note core.Note) error {
	_, err := transaction.ExecContext(ctx, "UPDATE notebooks SET updated_at = ? WHERE id = ?",
		note.UpdatedAt.UnixMilli(), note.NotebookID)
	return err
}

// inTransaction applique toutes les écritures d'une action, ou aucune.
func (database *Database) inTransaction(ctx context.Context, action func(*sql.Tx) error) error {
	transaction, err := database.connection.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	if err := action(transaction); err != nil {
		return err
	}
	return transaction.Commit()
}
