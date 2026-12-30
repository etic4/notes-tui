// Package export écrit des notes dans des fichiers lisibles par d'autres
// logiciels. Le texte y est en clair.
//
// Un export se fait en deux temps : plan.go prépare la liste des fichiers,
// puis write.go les écrit.
package export

import (
	"fmt"

	"notes-tui/internal/core"
)

// Document est une note prête à être mise en forme.
type Document struct {
	Note         core.Note
	NotebookName string
	HasMetadata  bool
}

// Format transforme une note en fichier.
type Format interface {
	// Name identifie le format, par exemple « markdown ».
	Name() string
	// Extension termine le nom des fichiers, point compris.
	Extension() string
	// Render renvoie le contenu du fichier.
	Render(document Document) []byte
}

// Exporter applique core.Exporter aux formats enregistrés.
type Exporter struct {
	formats []Format
}

var _ core.Exporter = (*Exporter)(nil)

// NewExporter connaît le Markdown, qui est le format par défaut.
func NewExporter() *Exporter {
	return &Exporter{formats: []Format{Markdown{}}}
}

// Register ajoute un format. C'est ici qu'un plugin pourra fournir le sien.
func (exporter *Exporter) Register(format Format) error {
	if _, err := exporter.findFormat(format.Name()); err == nil {
		return fmt.Errorf("le format %q existe déjà", format.Name())
	}
	exporter.formats = append(exporter.formats, format)
	return nil
}

func (exporter *Exporter) findFormat(name string) (Format, error) {
	if name == "" {
		return exporter.formats[0], nil
	}
	for _, format := range exporter.formats {
		if format.Name() == name {
			return format, nil
		}
	}
	return nil, fmt.Errorf("le format %q n'existe pas", name)
}
