// Package storage conserve les carnets et les notes dans une base SQLite
// entièrement chiffrée.
package storage

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"

	sqlite3 "github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/vfs/adiantum"

	"notes-tui/internal/core"
)

// ErrUnreadable signale une base qui ne correspond pas à la clé fournie.
var ErrUnreadable = errors.New("la base ne correspond pas au fichier de clé, ou elle est endommagée")

// Database applique core.Repository à SQLite.
type Database struct {
	connection *sql.DB
}

var _ core.Repository = (*Database)(nil)

// Open ouvre la base, la crée si besoin, puis met ses tables à jour.
func Open(ctx context.Context, path string, key []byte) (*Database, error) {
	if err := ensurePrivateFile(path); err != nil {
		return nil, fmt.Errorf("ouverture de la base : %w", err)
	}
	connection, err := sql.Open("sqlite3", dataSourceName(path, key))
	if err != nil {
		return nil, describeOpenError(err)
	}
	// Une seule connexion suffit à une interface, et limite la mémoire.
	connection.SetMaxOpenConns(1)

	database := &Database{connection: connection}
	if err := database.migrate(ctx); err != nil {
		connection.Close()
		return nil, describeOpenError(err)
	}
	return database, nil
}

// Close ferme la base.
func (database *Database) Close() error {
	return database.connection.Close()
}

// dataSourceName compose l'adresse de la base. La clé doit être le premier
// réglage, avant toute lecture du fichier.
func dataSourceName(path string, key []byte) string {
	parameters := url.Values{}
	parameters.Set("vfs", "adiantum")
	parameters["_pragma"] = []string{
		"hexkey('" + hex.EncodeToString(key) + "')",
		"busy_timeout(5000)",
		"foreign_keys(on)",
		"temp_store(memory)",
		"secure_delete(on)",
	}
	address := url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath(), RawQuery: parameters.Encode()}
	return address.String()
}

// ensurePrivateFile crée le fichier avec des droits limités à l'utilisateur.
func ensurePrivateFile(path string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	return file.Close()
}

// describeOpenError traduit l'erreur que SQLite renvoie avec une mauvaise clé.
func describeOpenError(err error) error {
	if errors.Is(err, sqlite3.NOTADB) {
		return ErrUnreadable
	}
	return fmt.Errorf("ouverture de la base : %w", err)
}
