package storage

import (
	"context"
	"database/sql"
	"errors"
)

// LoadPluginData lit une valeur conservée pour un plugin.
func (database *Database) LoadPluginData(ctx context.Context, plugin, key string) (value string, exists bool, err error) {
	err = database.connection.QueryRowContext(ctx,
		"SELECT value FROM plugin_data WHERE plugin = ? AND key = ?", plugin, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return value, err == nil, err
}

// SavePluginData enregistre ou remplace une valeur.
func (database *Database) SavePluginData(ctx context.Context, plugin, key, value string) error {
	_, err := database.connection.ExecContext(ctx, `
		INSERT INTO plugin_data (plugin, key, value) VALUES (?, ?, ?)
		ON CONFLICT (plugin, key) DO UPDATE SET value = excluded.value`, plugin, key, value)
	return err
}

// DeletePluginData efface une valeur, si elle existe.
func (database *Database) DeletePluginData(ctx context.Context, plugin, key string) error {
	_, err := database.connection.ExecContext(ctx,
		"DELETE FROM plugin_data WHERE plugin = ? AND key = ?", plugin, key)
	return err
}
