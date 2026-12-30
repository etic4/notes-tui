package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runMake lance le vrai Makefile. Le programme est compilé dans un dossier
// temporaire : celui du projet n'est pas remplacé.
func runMake(t *testing.T, arguments ...string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make n'est pas installé")
	}
	binary := filepath.Join(t.TempDir(), "notes")
	// Make retient la dernière valeur : un argument peut changer VERSION.
	arguments = append([]string{"BINARY=" + binary, "VERSION=essai-1"}, arguments...)
	command := exec.Command("make", arguments...)
	command.Dir = filepath.Join("..", "..")
	// Les réglages d'un « make check » en cours ne doivent pas se transmettre.
	command.Env = append(os.Environ(), "MAKEFLAGS=", "MAKELEVEL=", "MAKEOVERRIDES=")
	output, err := command.CombinedOutput()
	return string(output), err
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
}

func expectVersion(t *testing.T, program string) {
	t.Helper()
	output, err := exec.Command(program, "-version").Output()
	if err != nil || strings.TrimSpace(string(output)) != "notes essai-1" {
		t.Errorf("version : %q (%v)", output, err)
	}
}

func TestMakePortableCreatesThenUpdates(t *testing.T) {
	key := filepath.Join(t.TempDir(), "ma clé $HOME 'usb'")
	if err := os.Mkdir(key, 0o700); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(key, "notes", "notes")
	data := filepath.Join(key, "notes", "donnees")

	// Make double les signes $ pour ne pas les interpréter.
	destination := "DEST=" + strings.ReplaceAll(key, "$", "$$")
	if output, err := runMake(t, "portable", destination); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	expectVersion(t, program)
	if entries, err := os.ReadDir(data); err != nil || len(entries) != 0 {
		t.Fatalf("dossier des données : %v (%v)", entries, err)
	}

	writeFile(t, filepath.Join(data, "notes.db"), "base")
	writeFile(t, filepath.Join(data, "notes.key"), "clé")
	writeFile(t, program, "ancienne version")
	if output, err := runMake(t, "portable", destination); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	expectVersion(t, program)
	for name, expected := range map[string]string{"notes.db": "base", "notes.key": "clé"} {
		content, err := os.ReadFile(filepath.Join(data, name))
		if err != nil || string(content) != expected {
			t.Errorf("%s après la mise à jour : %q (%v)", name, content, err)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(key, "notes")); len(entries) != 2 {
		t.Errorf("fichiers restants : %v", entries)
	}
}

func TestMakePortableRefusesABadDestination(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absente")
	for _, arguments := range [][]string{{"portable"}, {"portable", "DEST="}, {"portable", "DEST=" + missing}} {
		output, err := runMake(t, arguments...)
		if err == nil || !strings.Contains(output, "DEST") {
			t.Errorf("%v accepté :\n%s", arguments, output)
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Error("la destination absente a été créée")
	}
}

func TestMakeInstallFollowsPrefixAndDestdir(t *testing.T) {
	root := filepath.Join(t.TempDir(), "paquet en cours")
	if output, err := runMake(t, "install", "DESTDIR="+root, "PREFIX=/usr"); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	expectVersion(t, filepath.Join(root, "usr", "bin", "notes"))
}
