package storage

import (
	"context"
	"embed"
	"fmt"
)

//go:embed schema/*.sql
var schemaFiles embed.FS

// migrations liste les étapes du schéma, dans l'ordre. On n'en modifie
// jamais une qui a déjà servi : on en ajoute une à la fin.
var migrations = []string{
	"schema/001_initial.sql",
}

// migrate amène la base à la dernière version du schéma. SQLite retient le
// nombre d'étapes déjà appliquées dans user_version.
func (database *Database) migrate(ctx context.Context) error {
	var appliedCount int
	if err := database.connection.QueryRowContext(ctx, "PRAGMA user_version").Scan(&appliedCount); err != nil {
		return err
	}
	if appliedCount > len(migrations) {
		return fmt.Errorf("cette base a été créée par une version plus récente de l'application")
	}
	for index := appliedCount; index < len(migrations); index++ {
		if err := database.applyMigration(ctx, index); err != nil {
			return fmt.Errorf("mise à jour %s : %w", migrations[index], err)
		}
	}
	return nil
}

// applyMigration exécute une étape et note son passage, ou n'écrit rien.
func (database *Database) applyMigration(ctx context.Context, index int) error {
	script, err := schemaFiles.ReadFile(migrations[index])
	if err != nil {
		return err
	}
	transaction, err := database.connection.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer transaction.Rollback()

	if _, err := transaction.ExecContext(ctx, string(script)); err != nil {
		return err
	}
	if _, err := transaction.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", index+1)); err != nil {
		return err
	}
	return transaction.Commit()
}
