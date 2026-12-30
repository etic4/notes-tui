package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// portableDirectoryName est le dossier qui rend l'application portable, quand
// il se trouve à côté du programme.
const portableDirectoryName = "donnees"

// chooseDataDirectory est le seul endroit qui décide où sont les données.
// Dans l'ordre :
//
//  1. le dossier donné par -dossier ;
//  2. le dossier « donnees » à côté du vrai programme, s'il existe : c'est le
//     mode portable. Un lien symbolique vers le programme est suivi. Ce
//     dossier n'est jamais créé ici ;
//  3. $XDG_DATA_HOME/notes, si cette variable contient un chemin absolu ;
//  4. ~/.local/share/notes.
//
// Une mise à jour remplace le programme et rien d'autre : aucune de ces règles
// ne dépend de la version ni de la façon dont le programme a été installé.
func chooseDataDirectory(requested string, executablePath func() (string, error)) (string, error) {
	if requested != "" {
		return requested, nil
	}
	portable, isPortable, err := findPortableDirectory(executablePath)
	if err != nil {
		return "", fmt.Errorf("dossier des données : %w (l'option -dossier permet de le choisir)", err)
	}
	if isPortable {
		return portable, nil
	}
	return usualDataDirectory()
}

func findPortableDirectory(executablePath func() (string, error)) (string, bool, error) {
	program, err := executablePath()
	if err != nil {
		return "", false, err
	}
	if program, err = filepath.EvalSymlinks(program); err != nil {
		return "", false, err
	}
	directory := filepath.Join(filepath.Dir(program), portableDirectoryName)
	information, err := os.Stat(directory)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if !information.IsDir() {
		return "", false, fmt.Errorf("%s existe mais n'est pas un dossier", directory)
	}
	return directory, true, nil
}

// usualDataDirectory suit l'usage de Linux.
func usualDataDirectory() (string, error) {
	if dataHome := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dataHome) {
		return filepath.Join(dataHome, "notes"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "notes"), nil
}
