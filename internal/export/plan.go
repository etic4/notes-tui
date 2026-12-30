package export

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"notes-tui/internal/core"
)

// Plan prépare la liste des fichiers, sans rien écrire.
func (exporter *Exporter) Plan(ctx context.Context, library *core.Library, request core.ExportRequest) (core.ExportPlan, error) {
	format, err := exporter.findFormat(request.Format)
	if err != nil {
		return core.ExportPlan{}, err
	}
	directory, err := resolveDirectory(request.Directory)
	if err != nil {
		return core.ExportPlan{}, err
	}
	notebooks, err := chooseNotebooks(ctx, library, request.NotebookIDs)
	if err != nil {
		return core.ExportPlan{}, err
	}

	plan := core.ExportPlan{Request: request, Directory: directory}
	if len(request.NoteIDs) > 0 {
		err = planNotes(ctx, library, &plan, notebooks, format)
	} else {
		err = planNotebooks(ctx, library, &plan, notebooks, format)
	}
	if err != nil {
		return core.ExportPlan{}, err
	}
	return plan, checkExistingFiles(ctx, &plan)
}

// namedNotebook est un carnet à exporter, et le nom de son dossier.
type namedNotebook struct {
	core.Notebook
	directoryName string
}

// chooseNotebooks nomme tous les carnets avant de garder ceux demandés : le
// numéro d'un doublon ne dépend donc pas de ce que l'on exporte.
func chooseNotebooks(ctx context.Context, library *core.Library, ids []core.NotebookID) ([]namedNotebook, error) {
	notebooks, err := library.Notebooks(ctx, core.SortByTitle)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(notebooks, func(a, b core.Notebook) int { return cmp.Compare(a.ID, b.ID) })

	names := newUniqueNames("")
	var chosen []namedNotebook
	for _, notebook := range notebooks {
		name := names.assign(notebook.Name)
		if slices.Contains(ids, notebook.ID) {
			chosen = append(chosen, namedNotebook{Notebook: notebook, directoryName: name})
		}
	}
	if len(chosen) == 0 || len(chosen) != len(ids) {
		return nil, core.ErrNotFound
	}
	return chosen, nil
}

// planNotes prévoit les notes choisies d'un carnet, directement dans le
// dossier de destination.
func planNotes(ctx context.Context, library *core.Library, plan *core.ExportPlan, notebooks []namedNotebook, format core.ExportFormat) error {
	if len(notebooks) != 1 {
		return errors.New("les notes à exporter doivent venir d'un seul carnet")
	}
	files, err := planFiles(ctx, library, notebooks[0], plan.Directory, format)
	if err != nil {
		return err
	}
	wanted := make(map[core.NoteID]bool, len(plan.Request.NoteIDs))
	for _, id := range plan.Request.NoteIDs {
		wanted[id] = true
	}
	for _, file := range files {
		if wanted[file.NoteID] {
			plan.Files = append(plan.Files, file)
		}
	}
	if len(plan.Files) != len(wanted) {
		return core.ErrNotFound
	}
	return nil
}

// planNotebooks prévoit un dossier par carnet.
func planNotebooks(ctx context.Context, library *core.Library, plan *core.ExportPlan, notebooks []namedNotebook, format core.ExportFormat) error {
	for _, notebook := range notebooks {
		directory := filepath.Join(plan.Directory, notebook.directoryName)
		files, err := planFiles(ctx, library, notebook, directory, format)
		if err != nil {
			return err
		}
		plan.Subdirectories = append(plan.Subdirectories, directory)
		plan.Files = append(plan.Files, files...)
	}
	return nil
}

// planFiles nomme toutes les notes d'un carnet, dans l'ordre de leur création.
// Une nouvelle note ne change donc jamais le nom des précédentes.
func planFiles(ctx context.Context, library *core.Library, notebook namedNotebook, directory string, format core.ExportFormat) ([]core.PlannedFile, error) {
	notes, err := library.Notes(ctx, core.NoteQuery{NotebookID: notebook.ID})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(notes, func(a, b core.NoteSummary) int { return cmp.Compare(a.ID, b.ID) })

	names := newUniqueNames(format.Extension())
	files := make([]core.PlannedFile, 0, len(notes))
	for _, note := range notes {
		files = append(files, core.PlannedFile{
			Path:         filepath.Join(directory, names.assign(note.Title)),
			NoteID:       note.ID,
			NotebookName: notebook.Name,
		})
	}
	return files, nil
}

// checkExistingFiles repère les fichiers à remplacer, et refuse ce qui ne
// peut pas l'être.
func checkExistingFiles(ctx context.Context, plan *core.ExportPlan) error {
	// La destination peut être un lien vers un dossier : c'est un choix de
	// l'utilisateur. Un sous-dossier, lui, doit être un vrai dossier.
	if information, err := os.Stat(plan.Directory); err == nil && !information.IsDir() {
		return notADirectoryError(plan.Directory)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return describeFileError(plan.Directory, err)
	}
	for _, directory := range plan.Subdirectories {
		information, exists, err := inspect(directory)
		if err != nil {
			return err
		}
		if exists && !information.IsDir() {
			return notADirectoryError(directory)
		}
	}
	for index := range plan.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		file := &plan.Files[index]
		information, exists, err := inspect(file.Path)
		if err != nil {
			return err
		}
		if exists && information.IsDir() {
			return fmt.Errorf("%s est un dossier : il ne peut pas être remplacé", file.Path)
		}
		file.ReplacesFile = exists
	}
	return nil
}

// inspect décrit ce qui porte un nom, sans suivre un lien symbolique.
func inspect(path string) (information os.FileInfo, exists bool, err error) {
	information, err = os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, describeFileError(path, err)
	}
	return information, true, nil
}

func notADirectoryError(path string) error {
	return fmt.Errorf("%s existe mais n'est pas un dossier", path)
}

// resolveDirectory comprend « ~ » et renvoie un chemin complet.
func resolveDirectory(typed string) (string, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return "", errors.New("indiquez un dossier")
	}
	if typed == "~" || strings.HasPrefix(typed, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, typed[1:]), nil
	}
	if strings.HasPrefix(typed, "~") {
		return "", errors.New("seul « ~/ » est compris, pas « ~nom »")
	}
	return filepath.Abs(typed)
}
