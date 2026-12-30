package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestKeySurvivesReopening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.key")
	created, err := Create(path, "une phrase évidente")
	if err != nil {
		t.Fatal(err)
	}
	// Le même texte, avec des accents décomposés.
	opened, err := Open(path, "une phrase e\u0301vidente")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(created, opened) {
		t.Error("la clé relue diffère de la clé créée")
	}
	information, _ := os.Stat(path)
	if information.Mode().Perm() != 0o600 {
		t.Errorf("droits trop larges : %v", information.Mode())
	}
}

func TestWrongPassphraseIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.key")
	if _, err := Create(path, "la bonne phrase"); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, "une autre phrase"); !errors.Is(err, ErrWrongPassphrase) {
		t.Errorf("erreur inattendue : %v", err)
	}
}

func TestCreateNeverReplacesAKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.key")
	if _, err := Create(path, "première phrase"); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	if _, err := Create(path, "seconde phrase"); !errors.Is(err, os.ErrExist) {
		t.Errorf("erreur inattendue : %v", err)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Error("le fichier de clé a été modifié")
	}
}

func TestChangePassphraseKeepsTheKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.key")
	original, err := Create(path, "ancienne phrase")
	if err != nil {
		t.Fatal(err)
	}
	if err := ChangePassphrase(path, "ancienne phrase", "nouvelle phrase"); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, "ancienne phrase"); !errors.Is(err, ErrWrongPassphrase) {
		t.Errorf("l'ancienne phrase fonctionne encore : %v", err)
	}
	reopened, err := Open(path, "nouvelle phrase")
	if err != nil || !bytes.Equal(original, reopened) {
		t.Errorf("clé perdue : %v", err)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("des fichiers temporaires restent : %v", entries)
	}
}

func TestAlteredFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.key")
	if _, err := Create(path, "une phrase"); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(path)
	var file keyFile
	if err := json.Unmarshal(content, &file); err != nil {
		t.Fatal(err)
	}
	file.Derivation.MemoryKiB = 1 << 30
	altered, _ := json.Marshal(file)
	if _, err := unseal(altered, "une phrase"); !errors.Is(err, ErrInvalidKeyFile) {
		t.Errorf("réglages déraisonnables acceptés : %v", err)
	}
	if _, err := unseal([]byte("{"), "une phrase"); !errors.Is(err, ErrInvalidKeyFile) {
		t.Errorf("fichier tronqué accepté : %v", err)
	}
}
