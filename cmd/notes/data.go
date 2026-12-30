package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"

	"notes-tui/internal/core"
	"notes-tui/internal/storage"
	"notes-tui/internal/tui"
	"notes-tui/internal/vault"
)

// dataFiles relie l'interface aux deux fichiers de l'application : la base
// chiffrée et le fichier de clé.
type dataFiles struct {
	directory string
}

var _ tui.Vault = (*dataFiles)(nil)

// openDataDirectory prépare le dossier et vérifie qu'il est cohérent.
func openDataDirectory(directory string) (*dataFiles, error) {
	directory, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	files := &dataFiles{directory: directory}
	hasDatabase, err := fileExists(files.databasePath())
	if err != nil {
		return nil, err
	}
	hasKey, err := fileExists(files.keyPath())
	if err != nil {
		return nil, err
	}
	// Une nouvelle clé ne pourrait pas relire la base existante.
	if hasDatabase && !hasKey {
		return nil, fmt.Errorf("%s existe mais notes.key est absent : restaurez-le depuis une sauvegarde", files.databasePath())
	}
	return files, nil
}

func (files *dataFiles) databasePath() string { return filepath.Join(files.directory, "notes.db") }
func (files *dataFiles) keyPath() string      { return filepath.Join(files.directory, "notes.key") }

func (files *dataFiles) Location() string { return files.directory }

func (files *dataFiles) Exists() bool {
	exists, _ := fileExists(files.keyPath())
	return exists
}

func (files *dataFiles) Create(passphrase string) (*core.Library, error) {
	key, err := vault.Create(files.keyPath(), passphrase)
	if err != nil {
		return nil, err
	}
	return files.openLibrary(key)
}

func (files *dataFiles) Unlock(passphrase string) (*core.Library, error) {
	key, err := vault.Open(files.keyPath(), passphrase)
	if err != nil {
		return nil, translateVaultError(err)
	}
	return files.openLibrary(key)
}

func (files *dataFiles) ChangePassphrase(current, replacement string) error {
	return translateVaultError(vault.ChangePassphrase(files.keyPath(), current, replacement))
}

func (files *dataFiles) openLibrary(key []byte) (*core.Library, error) {
	// Le calcul de la clé vient d'occuper 64 Mio, devenus inutiles : on les
	// rend tout de suite au système.
	debug.FreeOSMemory()

	database, err := storage.Open(context.Background(), files.databasePath(), key)
	if err != nil {
		return nil, err
	}
	return core.NewLibrary(database), nil
}

// translateVaultError donne à l'interface l'erreur qu'elle connaît.
func translateVaultError(err error) error {
	if errors.Is(err, vault.ErrWrongPassphrase) {
		return core.ErrWrongPassphrase
	}
	return err
}

func fileExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
