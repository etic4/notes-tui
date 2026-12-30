package plugins

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"notes-tui/internal/core"
)

const (
	// mainFileName est le seul fichier lu et exécuté dans un plugin.
	mainFileName      = "main.lua"
	maximumSourceSize = 256 << 10
)

// validPluginName garde des noms simples : ils sont affichés, et identifient
// les données du plugin dans la base.
var validPluginName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,39}$`)

// discover cherche les plugins : un dossier chacun, avec un fichier main.lua.
// Un dossier absent n'est pas une erreur, c'est le cas le plus courant.
func discover(location string) ([]*plugin, error) {
	if location == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(location)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("dossier des plugins : %w", err)
	}
	var found []*plugin
	for _, entry := range entries {
		directory := filepath.Join(location, entry.Name())
		information, err := os.Stat(directory)
		isPlugin := err == nil && information.IsDir() && !strings.HasPrefix(entry.Name(), ".")
		if isPlugin {
			found = append(found, inspect(entry.Name(), directory))
		}
	}
	return found, nil
}

// inspect lit un plugin sans l'exécuter.
func inspect(name, directory string) *plugin {
	inspected := &plugin{info: core.PluginInfo{Name: name, Path: filepath.Join(directory, mainFileName)}}
	source, err := readSource(directory)
	if !validPluginName.MatchString(name) {
		err = errors.New("le nom du dossier ne doit contenir que des lettres sans accent, des chiffres, - et _ (40 au plus)")
	}
	if err != nil {
		inspected.info.Status = core.PluginInvalid
		inspected.info.Error = err.Error()
		return inspected
	}
	inspected.source = source
	inspected.info.Fingerprint = fingerprint(source)
	return inspected
}

func fingerprint(source []byte) string {
	sum := sha256.Sum256(source)
	return hex.EncodeToString(sum[:])
}

// readSource lit main.lua. os.Root refuse un lien symbolique qui sortirait du
// dossier du plugin.
func readSource(directory string) ([]byte, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	// O_NONBLOCK évite d'attendre sans fin si main.lua est un tube nommé.
	file, err := root.OpenFile(mainFileName, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("le fichier %s est absent", mainFileName)
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	information, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !information.Mode().IsRegular() {
		return nil, fmt.Errorf("%s n'est pas un fichier ordinaire", mainFileName)
	}
	source, err := io.ReadAll(io.LimitReader(file, maximumSourceSize+1))
	if err != nil {
		return nil, err
	}
	if len(source) > maximumSourceSize {
		return nil, fmt.Errorf("%s dépasse %d Kio", mainFileName, maximumSourceSize>>10)
	}
	return source, nil
}
