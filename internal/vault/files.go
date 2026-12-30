package vault

import (
	"os"
	"path/filepath"
)

// writeNewFile écrit un fichier complet, sans jamais en remplacer un autre.
func writeNewFile(path string, content []byte) error {
	temporaryPath, err := writeTemporaryFile(path, content)
	if err != nil {
		return err
	}
	defer os.Remove(temporaryPath)
	// Contrairement à Rename, Link échoue si le fichier existe déjà.
	if err := os.Link(temporaryPath, path); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

// replaceFile remplace un fichier en une seule fois : après une coupure, on
// retrouve l'ancien contenu ou le nouveau, jamais un mélange.
func replaceFile(path string, content []byte) error {
	temporaryPath, err := writeTemporaryFile(path, content)
	if err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		os.Remove(temporaryPath)
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

// writeTemporaryFile écrit le contenu à côté du fichier final. CreateTemp
// réserve la lecture et l'écriture au seul utilisateur.
func writeTemporaryFile(path string, content []byte) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(path), ".notes-key-*")
	if err != nil {
		return "", err
	}
	_, writeError := file.Write(content)
	syncError := file.Sync()
	closeError := file.Close()
	for _, err := range []error{writeError, syncError, closeError} {
		if err != nil {
			os.Remove(file.Name())
			return "", err
		}
	}
	return file.Name(), nil
}

// syncDirectory s'assure que le nouveau nom est bien inscrit sur le disque.
func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
