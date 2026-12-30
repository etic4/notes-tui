package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	// portableDirectoryName est le dossier qui rend l'application portable,
	// quand il se trouve à côté du programme.
	portableDirectoryName = "donnees"
	// pluginDirectoryName contient un dossier par plugin.
	pluginDirectoryName = "plugins"
)

// locations réunit les dossiers de l'application.
type locations struct {
	data    string
	plugins string // Vide si aucun dossier ne convient : il n'y a pas de plugins.
}

// chooseLocations est le seul endroit qui décide où sont les données et les
// plugins. Pour les données,
// dans l'ordre :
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
//
// Les plugins sont à côté du programme en mode portable, sinon dans
// $XDG_CONFIG_HOME/notes/plugins ou ~/.config/notes/plugins.
func chooseLocations(requested string, executablePath func() (string, error)) (locations, error) {
	if requested != "" {
		return locations{data: requested, plugins: usualPluginDirectory()}, nil
	}
	portable, isPortable, err := findPortableDirectory(executablePath)
	if err != nil {
		return locations{}, fmt.Errorf("dossier des données : %w (l'option -dossier permet de le choisir)", err)
	}
	if isPortable {
		beside := filepath.Join(filepath.Dir(portable), pluginDirectoryName)
		return locations{data: portable, plugins: beside}, nil
	}
	data, err := usualDataDirectory()
	return locations{data: data, plugins: usualPluginDirectory()}, err
}

// usualPluginDirectory renvoie un chemin vide si le dossier personnel est
// inconnu : l'application marche alors sans plugins.
func usualPluginDirectory() string {
	if configHome := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(configHome) {
		return filepath.Join(configHome, "notes", pluginDirectoryName)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "notes", pluginDirectoryName)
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
