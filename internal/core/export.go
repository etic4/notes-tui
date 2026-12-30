package core

import "context"

// ExportRequest décrit ce que l'on veut exporter, et où.
type ExportRequest struct {
	// NotebookIDs désigne les carnets à exporter en entier.
	NotebookIDs []NotebookID
	// NoteIDs, s'il n'est pas vide, limite l'export à ces notes. Elles
	// viennent alors toutes du seul carnet de NotebookIDs.
	NoteIDs []NoteID
	// Directory est le dossier de destination, tel qu'il a été saisi.
	Directory string
	// Format est le nom d'un format. Vide : celui par défaut.
	Format string
	// HasMetadata ajoute un en-tête avec le carnet, la priorité et les dates.
	HasMetadata bool
}

// ExportPlan est la liste complète de ce qu'un export va écrire. Elle est
// prête avant la première écriture, pour pouvoir demander un accord.
type ExportPlan struct {
	Request ExportRequest
	// Directory est le chemin complet du dossier de destination.
	Directory string
	// Subdirectories contient un dossier par carnet exporté en entier.
	Subdirectories []string
	Files          []PlannedFile
}

// PlannedFile est un fichier à écrire.
type PlannedFile struct {
	Path         string
	NoteID       NoteID
	NotebookName string
	// ReplacesFile indique qu'un fichier porte déjà ce nom.
	ReplacesFile bool
}

// ReplacedCount compte les fichiers existants que l'export remplacerait.
func (plan ExportPlan) ReplacedCount() int {
	count := 0
	for _, file := range plan.Files {
		if file.ReplacesFile {
			count++
		}
	}
	return count
}

// ExportDocument est une note prête à être mise en forme.
type ExportDocument struct {
	Note         Note
	NotebookName string
	HasMetadata  bool
}

// ExportFormat transforme une note en fichier.
type ExportFormat interface {
	// Name identifie le format, par exemple « markdown ».
	Name() string
	// Extension termine le nom des fichiers, point compris.
	Extension() string
	// Render renvoie le contenu du fichier.
	Render(ctx context.Context, document ExportDocument) ([]byte, error)
}

// FormatRegistry reçoit les formats ajoutés par les plugins.
type FormatRegistry interface {
	Register(format ExportFormat) error
	Unregister(name string)
}

// Exporter écrit des notes dans des fichiers.
type Exporter interface {
	// Formats renvoie les noms des formats. Le premier est celui par défaut.
	Formats() []string
	// Plan prépare la liste des fichiers, sans rien écrire.
	Plan(ctx context.Context, library *Library, request ExportRequest) (ExportPlan, error)
	// Write écrit les fichiers prévus et renvoie leur nombre, même en cas
	// d'erreur ou d'annulation. progress reçoit ce nombre après chaque fichier.
	Write(ctx context.Context, library *Library, plan ExportPlan, progress func(writtenCount int)) (int, error)
}

// ReportExport prévient les abonnés qu'un export a réussi.
func (library *Library) ReportExport(plan ExportPlan) {
	library.publish(Event{
		Kind:      EventNotesExported,
		Directory: plan.Directory,
		FileCount: len(plan.Files),
	})
}
