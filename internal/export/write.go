package export

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"notes-tui/internal/core"
)

// Le texte exporté est en clair : seul l'utilisateur peut le lire.
const directoryPermissions = 0o700

// Write écrit les fichiers prévus. Les notes sont lues une par une : la base
// reste disponible, et une seule note est en mémoire.
func (exporter *Exporter) Write(ctx context.Context, library *core.Library, plan core.ExportPlan, progress func(writtenCount int)) (int, error) {
	format, err := exporter.findFormat(plan.Request.Format)
	if err != nil {
		return 0, err
	}
	if err := createDirectories(ctx, plan); err != nil {
		return 0, err
	}
	for writtenCount, file := range plan.Files {
		if err := ctx.Err(); err != nil {
			return writtenCount, err
		}
		if err := writeNote(ctx, library, plan, file, format); err != nil {
			return writtenCount, err
		}
		progress(writtenCount + 1)
	}
	// Une seule synchronisation à la fin : une par fichier serait très lente
	// sur une clé USB.
	return len(plan.Files), syncDisk(plan.Directory)
}

func createDirectories(ctx context.Context, plan core.ExportPlan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, directory := range append([]string{plan.Directory}, plan.Subdirectories...) {
		if err := os.MkdirAll(directory, directoryPermissions); err != nil {
			return describeFileError(directory, err)
		}
	}
	return nil
}

func writeNote(ctx context.Context, library *core.Library, plan core.ExportPlan, file core.PlannedFile, format core.ExportFormat) error {
	note, err := library.Note(ctx, file.NoteID)
	if err != nil {
		return err
	}
	content, err := format.Render(ctx, core.ExportDocument{
		Note:         note,
		NotebookName: file.NotebookName,
		HasMetadata:  plan.Request.HasMetadata,
	})
	if err != nil {
		return err
	}
	return writeFile(file, content)
}

// writeFile écrit à côté, puis renomme : le fichier final est toujours
// complet. Renommer remplace un lien symbolique au lieu de le suivre.
func writeFile(file core.PlannedFile, content []byte) error {
	// CreateTemp réserve le fichier au seul utilisateur.
	temporary, err := os.CreateTemp(filepath.Dir(file.Path), ".notes-export-*")
	if err != nil {
		return describeFileError(file.Path, err)
	}
	_, writeError := temporary.Write(content)
	closeError := temporary.Close()
	err = errors.Join(writeError, closeError)
	if err == nil {
		err = moveIntoPlace(temporary.Name(), file)
	}
	if err != nil {
		os.Remove(temporary.Name())
		return describeFileError(file.Path, err)
	}
	return nil
}

// moveIntoPlace ne remplace un fichier que si l'utilisateur l'a accepté.
func moveIntoPlace(temporaryPath string, file core.PlannedFile) error {
	if !file.ReplacesFile {
		if _, exists, err := inspect(file.Path); err != nil {
			return err
		} else if exists {
			return fmt.Errorf("%s vient d'apparaître : il n'a pas été remplacé", file.Path)
		}
	}
	return os.Rename(temporaryPath, file.Path)
}

// syncDisk attend que tout soit inscrit sur le disque de la destination.
func syncDisk(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return describeFileError(path, err)
	}
	defer directory.Close()
	if err := unix.Syncfs(int(directory.Fd())); err != nil {
		return describeFileError(path, err)
	}
	return nil
}
