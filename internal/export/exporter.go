// Package export écrit des notes dans des fichiers lisibles par d'autres
// logiciels. Le texte y est en clair.
//
// Un export se fait en deux temps : plan.go prépare la liste des fichiers,
// puis write.go les écrit.
package export

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"notes-tui/internal/core"
)

// maximumFormatNameLength garde les noms lisibles sur la ligne de question.
const maximumFormatNameLength = 20

// validExtension n'accepte que des extensions simples : elles terminent un
// nom de fichier, et peuvent venir d'un plugin.
var validExtension = regexp.MustCompile(`^\.[a-z0-9]{1,10}$`)

// Exporter applique core.Exporter aux formats enregistrés.
type Exporter struct {
	mutex   sync.RWMutex // Un plugin s'enregistre en arrière-plan.
	formats []core.ExportFormat
}

var (
	_ core.Exporter       = (*Exporter)(nil)
	_ core.FormatRegistry = (*Exporter)(nil)
)

// NewExporter connaît le Markdown, qui est le format par défaut.
func NewExporter() *Exporter {
	return &Exporter{formats: []core.ExportFormat{Markdown{}}}
}

// Register ajoute un format.
func (exporter *Exporter) Register(format core.ExportFormat) error {
	name := format.Name()
	hasControl := strings.ContainsFunc(name, unicode.IsControl)
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > maximumFormatNameLength || hasControl {
		return fmt.Errorf("le nom de format %q n'est pas valable", name)
	}
	if !validExtension.MatchString(format.Extension()) {
		return fmt.Errorf("l'extension %q n'est pas valable", format.Extension())
	}
	exporter.mutex.Lock()
	defer exporter.mutex.Unlock()
	if exporter.indexOf(name) >= 0 {
		return fmt.Errorf("le format %q existe déjà", name)
	}
	exporter.formats = append(exporter.formats, format)
	return nil
}

// Unregister retire un format ajouté. Le format par défaut reste toujours.
func (exporter *Exporter) Unregister(name string) {
	exporter.mutex.Lock()
	defer exporter.mutex.Unlock()
	if index := exporter.indexOf(name); index > 0 {
		exporter.formats = slices.Delete(exporter.formats, index, index+1)
	}
}

// Formats renvoie les noms des formats. Le premier est celui par défaut.
func (exporter *Exporter) Formats() []string {
	exporter.mutex.RLock()
	defer exporter.mutex.RUnlock()
	var names []string
	for _, format := range exporter.formats {
		names = append(names, format.Name())
	}
	return names
}

func (exporter *Exporter) findFormat(name string) (core.ExportFormat, error) {
	exporter.mutex.RLock()
	defer exporter.mutex.RUnlock()
	if name == "" {
		return exporter.formats[0], nil
	}
	index := exporter.indexOf(name)
	if index < 0 {
		return nil, fmt.Errorf("le format %q n'existe pas", name)
	}
	return exporter.formats[index], nil
}

// indexOf suppose que le verrou est tenu.
func (exporter *Exporter) indexOf(name string) int {
	return slices.IndexFunc(exporter.formats, func(format core.ExportFormat) bool {
		return format.Name() == name
	})
}
