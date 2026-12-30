package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// memoryDirectory est, sous Linux, un dossier gardé en mémoire vive : le
// texte en clair n'y touche pas le disque.
const memoryDirectory = "/dev/shm"

// externalEditorFinishedMsg annonce la fermeture de l'éditeur externe.
type externalEditorFinishedMsg struct {
	note      core.Note
	directory string
	err       error
}

// editExternally ouvre la note dans l'éditeur choisi par l'utilisateur.
func (b *browser) editExternally() (screen, tea.Cmd) {
	if !b.hasNote {
		return b, nil
	}
	note := b.note
	directory, err := writeTemporaryNote(note.Body)
	if err != nil {
		b.showError(err)
		return b, nil
	}
	arguments := append(externalEditorCommand(), temporaryNotePath(directory))
	command := exec.Command(arguments[0], arguments[1:]...)
	return b, tea.ExecProcess(command, func(err error) tea.Msg {
		return externalEditorFinishedMsg{note: note, directory: directory, err: err}
	})
}

// receiveExternalText enregistre le texte, puis efface le fichier temporaire.
// Si l'enregistrement échoue, le fichier est gardé pour ne rien perdre.
func (b *browser) receiveExternalText(finished externalEditorFinishedMsg) {
	if finished.err != nil {
		os.RemoveAll(finished.directory)
		b.showError(fmt.Errorf("éditeur externe, note inchangée : %w", finished.err))
		return
	}
	path := temporaryNotePath(finished.directory)
	content, err := os.ReadFile(path)
	if err == nil {
		err = b.library.SaveNote(context.Background(), finished.note.ID, finished.note.Title, string(content))
	}
	if err != nil {
		b.showError(fmt.Errorf("non enregistré, texte gardé dans %s : %w", path, err))
		return
	}
	os.RemoveAll(finished.directory)
	b.reloadNotes(finished.note.ID)
}

// externalEditorCommand suit l'usage : VISUAL, puis EDITOR, puis vi.
func externalEditorCommand() []string {
	for _, variable := range []string{"VISUAL", "EDITOR"} {
		if words := strings.Fields(os.Getenv(variable)); len(words) > 0 {
			return words
		}
	}
	return []string{"vi"}
}

// writeTemporaryNote écrit le texte dans un dossier réservé à l'utilisateur.
func writeTemporaryNote(body string) (string, error) {
	directory, err := os.MkdirTemp(memoryDirectory, "notes-")
	if err != nil {
		directory, err = os.MkdirTemp("", "notes-")
	}
	if err != nil {
		return "", fmt.Errorf("fichier temporaire : %w", err)
	}
	if err := os.WriteFile(temporaryNotePath(directory), []byte(body), 0o600); err != nil {
		os.RemoveAll(directory)
		return "", fmt.Errorf("fichier temporaire : %w", err)
	}
	return directory, nil
}

func temporaryNotePath(directory string) string {
	return filepath.Join(directory, "note.md")
}
