package storage

import (
	"context"
	"time"

	"notes-tui/internal/core"
)

// noteBatchQuery parcourt la table dans l'ordre de ses identifiants. Le signe +
// interdit à SQLite de passer par un index du carnet : il devrait alors trier
// toutes ses notes à chaque lot, ce qui est quatre fois plus lent.
const noteBatchQuery = `
	SELECT id, notebook_id, title, priority, created_at, updated_at, body
	FROM notes
	WHERE id > ?1 AND (?2 = 0 OR +notebook_id = ?2)
	ORDER BY id
	LIMIT ?3`

// LoadNoteBatch renvoie un lot de notes complètes. La connexion est rendue
// avant le retour : une autre lecture, ou un enregistrement, peut passer
// entre deux lots.
func (database *Database) LoadNoteBatch(ctx context.Context, query core.NoteBatchQuery) ([]core.Note, error) {
	rows, err := database.connection.QueryContext(ctx, noteBatchQuery, query.After, query.NotebookID, query.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notes := make([]core.Note, 0, query.Limit)
	for rows.Next() {
		var note core.Note
		var createdAt, updatedAt int64
		err := rows.Scan(&note.ID, &note.NotebookID, &note.Title, &note.Priority, &createdAt, &updatedAt, &note.Body)
		if err != nil {
			return nil, err
		}
		note.CreatedAt = time.UnixMilli(createdAt)
		note.UpdatedAt = time.UnixMilli(updatedAt)
		notes = append(notes, note)
	}
	return notes, rows.Err()
}
