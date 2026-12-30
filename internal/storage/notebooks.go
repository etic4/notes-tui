package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sqlite3 "github.com/ncruces/go-sqlite3"

	"notes-tui/internal/core"
)

// ListNotebooks renvoie les carnets avec leur nombre de notes.
func (database *Database) ListNotebooks(ctx context.Context, order core.SortOrder) ([]core.Notebook, error) {
	orderClause := "updated_at DESC, id DESC"
	if order == core.SortByTitle {
		orderClause = "sort_key, id"
	}
	rows, err := database.connection.QueryContext(ctx, `
		SELECT id, name, created_at, updated_at,
		       (SELECT count(*) FROM notes WHERE notebook_id = notebooks.id)
		FROM notebooks
		ORDER BY `+orderClause)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var notebooks []core.Notebook
	for rows.Next() {
		var notebook core.Notebook
		var createdAt, updatedAt int64
		if err := rows.Scan(&notebook.ID, &notebook.Name, &createdAt, &updatedAt, &notebook.NoteCount); err != nil {
			return nil, err
		}
		notebook.CreatedAt = time.UnixMilli(createdAt)
		notebook.UpdatedAt = time.UnixMilli(updatedAt)
		notebooks = append(notebooks, notebook)
	}
	return notebooks, rows.Err()
}

// InsertNotebook ajoute un carnet et renvoie son identifiant.
func (database *Database) InsertNotebook(ctx context.Context, notebook core.Notebook) (core.NotebookID, error) {
	result, err := database.connection.ExecContext(ctx, `
		INSERT INTO notebooks (name, sort_key, created_at, updated_at)
		VALUES (?, ?, ?, ?)`,
		notebook.Name, core.SortKey(notebook.Name), notebook.CreatedAt.UnixMilli(), notebook.UpdatedAt.UnixMilli())
	if err != nil {
		return 0, describeNameConflict(err)
	}
	id, err := result.LastInsertId()
	return core.NotebookID(id), err
}

// RenameNotebook change le nom d'un carnet.
func (database *Database) RenameNotebook(ctx context.Context, notebook core.Notebook) error {
	result, err := database.connection.ExecContext(ctx, `
		UPDATE notebooks SET name = ?, sort_key = ?, updated_at = ? WHERE id = ?`,
		notebook.Name, core.SortKey(notebook.Name), notebook.UpdatedAt.UnixMilli(), notebook.ID)
	return requireOneRow(result, describeNameConflict(err))
}

// DeleteNotebook supprime un carnet. SQLite supprime ses notes avec lui.
func (database *Database) DeleteNotebook(ctx context.Context, id core.NotebookID) error {
	result, err := database.connection.ExecContext(ctx, "DELETE FROM notebooks WHERE id = ?", id)
	return requireOneRow(result, err)
}

// describeNameConflict reconnaît un nom de carnet déjà pris.
func describeNameConflict(err error) error {
	if errors.Is(err, sqlite3.CONSTRAINT_UNIQUE) {
		return core.ErrNotebookExists
	}
	return err
}

// requireOneRow signale qu'une modification n'a trouvé aucun élément.
func requireOneRow(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	changedCount, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changedCount == 0 {
		return core.ErrNotFound
	}
	return nil
}
