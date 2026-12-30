package vault

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Ces deux opérations manquent à certains systèmes de fichiers. Les tests les
// remplacent pour imiter une clé USB.
var (
	linkFile = os.Link
	syncFile = (*os.File).Sync
)

// writeNewFile écrit un fichier complet, sans jamais en remplacer un autre.
func writeNewFile(path string, content []byte) error {
	temporaryPath, err := writeTemporaryFile(path, content)
	if err != nil {
		return err
	}
	defer os.Remove(temporaryPath)
	// Contrairement à Rename, Link échoue si le fichier existe déjà.
	err = linkFile(temporaryPath, path)
	if isLinkUnsupported(err) {
		err = writeExclusively(path, content)
	}
	if err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

// isLinkUnsupported reconnaît un système de fichiers sans liens, comme FAT32
// et exFAT. Linux répond alors EPERM.
func isLinkUnsupported(err error) bool {
	return errors.Is(err, syscall.EPERM) ||
		errors.Is(err, syscall.ENOTSUP) ||
		errors.Is(err, syscall.ENOSYS)
}

// writeExclusively écrit directement le fichier final, en exigeant qu'il
// n'existe pas. Une coupure pendant l'écriture peut laisser un fichier
// incomplet, mais la base n'est créée qu'ensuite : aucune note n'est perdue.
func writeExclusively(path string, content []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err // Un fichier existant n'est pas à nous : on n'y touche pas.
	}
	if err := writeAndClose(file, content); err != nil {
		os.Remove(path)
		return err
	}
	return nil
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
	if err := writeAndClose(file, content); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

// writeAndClose ne réussit que si le contenu est bien arrivé sur le disque.
func writeAndClose(file *os.File, content []byte) error {
	_, writeError := file.Write(content)
	syncError := syncFile(file)
	closeError := file.Close()
	return errors.Join(writeError, syncError, closeError)
}

// syncDirectory s'assure que le nouveau nom est bien inscrit sur le disque.
// Certains systèmes de fichiers ne savent pas le faire pour un dossier : ce
// n'est pas une erreur. Une vraie panne, elle, est signalée.
func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	err = syncFile(directory)
	isUnsupported := errors.Is(err, syscall.EINVAL) ||
		errors.Is(err, syscall.ENOTSUP) ||
		errors.Is(err, syscall.ENOSYS)
	if isUnsupported {
		return nil
	}
	return err
}
