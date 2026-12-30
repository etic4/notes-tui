package vault

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// withoutLinks imite FAT32 et exFAT, qui n'ont pas de liens.
func withoutLinks(t *testing.T) {
	original := linkFile
	t.Cleanup(func() { linkFile = original })
	linkFile = func(from, to string) error {
		return &os.LinkError{Op: "link", Old: from, New: to, Err: syscall.EPERM}
	}
}

// failingSync fait échouer la synchronisation des dossiers ou des fichiers.
func failingSync(t *testing.T, forDirectories bool, failure error) {
	original := syncFile
	t.Cleanup(func() { syncFile = original })
	syncFile = func(file *os.File) error {
		information, err := file.Stat()
		if err != nil {
			return err
		}
		if information.IsDir() == forDirectories {
			return &os.PathError{Op: "sync", Path: file.Name(), Err: failure}
		}
		return original(file)
	}
}

func expectOnlyFile(t *testing.T, path, expected string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil || string(content) != expected {
		t.Errorf("contenu : %q (%v)", content, err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("fichiers restants : %v", entries)
	}
}

func TestNewFileWithoutLinks(t *testing.T) {
	withoutLinks(t)
	path := filepath.Join(t.TempDir(), "notes.key")
	if err := writeNewFile(path, []byte("clé")); err != nil {
		t.Fatal(err)
	}
	expectOnlyFile(t, path, "clé")
	if information, _ := os.Stat(path); information.Mode().Perm() != 0o600 {
		t.Errorf("droits trop larges : %v", information.Mode())
	}
	if err := writeNewFile(path, []byte("autre")); !errors.Is(err, os.ErrExist) {
		t.Errorf("erreur inattendue : %v", err)
	}
	expectOnlyFile(t, path, "clé")
}

func TestIncompleteFileIsRemovedWithoutLinks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.key")
	failingSync(t, false, syscall.EIO)
	if err := writeExclusively(path, []byte("clé")); !errors.Is(err, syscall.EIO) {
		t.Errorf("erreur inattendue : %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("le fichier incomplet est resté : %v", err)
	}
}

// Une autre erreur que « non pris en charge » ne déclenche pas le repli.
func TestARealLinkFailureIsReported(t *testing.T) {
	withoutLinks(t)
	linkFile = func(string, string) error { return syscall.EIO }
	path := filepath.Join(t.TempDir(), "notes.key")
	if err := writeNewFile(path, []byte("clé")); !errors.Is(err, syscall.EIO) {
		t.Errorf("erreur inattendue : %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 0 {
		t.Errorf("fichiers restants : %v", entries)
	}
}

func TestDirectorySyncToleratesOnlyMissingSupport(t *testing.T) {
	for failure, isTolerated := range map[error]bool{
		syscall.EINVAL: true, syscall.ENOTSUP: true, syscall.ENOSYS: true,
		syscall.EIO: false, syscall.ENOSPC: false, syscall.EROFS: false,
	} {
		t.Run(failure.Error(), func(t *testing.T) {
			failingSync(t, true, failure)
			err := syncDirectory(t.TempDir())
			if (err == nil) != isTolerated {
				t.Errorf("résultat : %v", err)
			}
		})
	}
}
