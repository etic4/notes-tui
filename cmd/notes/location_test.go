package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// installProgram crée un faux programme et le renvoie comme os.Executable.
func installProgram(t *testing.T) (directory string, executablePath func() (string, error)) {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(directory, "notes")
	if err := os.WriteFile(program, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	return directory, func() (string, error) { return program, nil }
}

func expectDirectory(t *testing.T, requested string, executablePath func() (string, error), expected string) {
	t.Helper()
	places, err := chooseLocations(requested, executablePath)
	if err != nil || places.data != expected {
		t.Errorf("dossier %q (%v), attendu %q", places.data, err, expected)
	}
}

func TestDataDirectoryOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	programDirectory, executablePath := installProgram(t)

	expectDirectory(t, "", executablePath, filepath.Join(home, ".local", "share", "notes"))
	t.Setenv("XDG_DATA_HOME", "/ailleurs")
	expectDirectory(t, "", executablePath, "/ailleurs/notes")

	portable := filepath.Join(programDirectory, "donnees")
	if _, err := os.Stat(portable); !os.IsNotExist(err) {
		t.Fatal("le dossier portable a été créé tout seul")
	}
	if err := os.Mkdir(portable, 0o700); err != nil {
		t.Fatal(err)
	}
	expectDirectory(t, "", executablePath, portable)
	expectDirectory(t, "/choisi", executablePath, "/choisi")
}

func TestPortableDirectoryIsFoundThroughALink(t *testing.T) {
	programDirectory, executablePath := installProgram(t)
	portable := filepath.Join(programDirectory, "donnees")
	if err := os.Mkdir(portable, 0o700); err != nil {
		t.Fatal(err)
	}
	program, _ := executablePath()
	link := filepath.Join(t.TempDir(), "raccourci")
	if err := os.Symlink(program, link); err != nil {
		t.Fatal(err)
	}
	expectDirectory(t, "", func() (string, error) { return link, nil }, portable)
}

func TestPortableNameTakenByAFile(t *testing.T) {
	programDirectory, executablePath := installProgram(t)
	if err := os.WriteFile(filepath.Join(programDirectory, "donnees"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := chooseLocations("", executablePath)
	if err == nil || !strings.Contains(err.Error(), "n'est pas un dossier") {
		t.Errorf("erreur inattendue : %v", err)
	}
}

func TestPluginDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	programDirectory, executablePath := installProgram(t)
	expect := func(requested, expected string) {
		t.Helper()
		places, err := chooseLocations(requested, executablePath)
		if err != nil || places.plugins != expected {
			t.Errorf("plugins dans %q (%v), attendu %q", places.plugins, err, expected)
		}
	}
	expect("", filepath.Join(home, ".config", "notes", "plugins"))
	t.Setenv("XDG_CONFIG_HOME", "/reglages")
	expect("", "/reglages/notes/plugins")

	if err := os.Mkdir(filepath.Join(programDirectory, "donnees"), 0o700); err != nil {
		t.Fatal(err)
	}
	expect("", filepath.Join(programDirectory, "plugins"))
	expect("/choisi", "/reglages/notes/plugins")

	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "") // -dossier doit suffire, même sans dossier personnel.
	expect("/choisi", "")
}
