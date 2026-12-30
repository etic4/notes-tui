package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

const (
	autosaveInterval = 5 * time.Second
	// maximumEditorLines est la limite du composant de saisie : au-delà, il
	// couperait le texte sans prévenir.
	maximumEditorLines = 10_000
)

var errNoteTooLong = errors.New("note trop longue pour cet éditeur : utilisez E pour l'éditeur externe")

// editor modifie le contenu d'une note. Le texte est enregistré à la
// fermeture, et régulièrement pendant la saisie.
type editor struct {
	library *core.Library
	back    *browser
	note    core.Note // Telle qu'elle était à l'ouverture.
	area    textarea.Model

	savedText string // Dernier texte connu de la base.
	hasSaved  bool   // Vrai si la base a changé depuis l'ouverture.

	question      dialog
	status        string
	width, height int
}

// autosaveMsg déclenche un enregistrement régulier de l'éditeur visé.
type autosaveMsg struct {
	target *editor
}

func newEditor(library *core.Library, note core.Note, back *browser) (*editor, tea.Cmd, error) {
	if strings.Count(note.Body, "\n") >= maximumEditorLines {
		return nil, nil, errNoteTooLong
	}
	area := textarea.New()
	area.Prompt = ""
	area.Placeholder = ""
	area.ShowLineNumbers = false
	area.CharLimit = 0
	area.MaxHeight = 0
	area.MaxWidth = 0
	styles := area.Styles()
	styles.Focused.CursorLine = styles.Focused.Text
	area.SetStyles(styles)
	area.SetValue(note.Body)
	area.MoveToEnd()

	edit := &editor{library: library, back: back, note: note, area: area}
	// Le composant peut adapter le texte, par exemple les tabulations. La
	// comparaison part donc de sa propre version : ouvrir une note puis la
	// fermer ne la modifie jamais.
	edit.savedText = edit.area.Value()
	if edit.savedText != note.Body {
		edit.status = styleFaint.Render("Les tabulations deviendront des espaces si vous modifiez cette note.")
	}
	return edit, tea.Batch(edit.area.Focus(), edit.scheduleAutosave()), nil
}

func (edit *editor) scheduleAutosave() tea.Cmd {
	return tea.Tick(autosaveInterval, func(time.Time) tea.Msg {
		return autosaveMsg{target: edit}
	})
}

func (edit *editor) Resize(width, height int) {
	edit.width, edit.height = width, height
	edit.area.SetWidth(max(1, width-2))
	edit.area.SetHeight(bodyHeight(height))
}

func (edit *editor) Update(message tea.Msg) (screen, tea.Cmd) {
	if autosave, isAutosave := message.(autosaveMsg); isAutosave {
		if autosave.target != edit {
			return edit, nil
		}
		edit.save()
		return edit, edit.scheduleAutosave()
	}
	if edit.question != nil {
		return edit.updateQuestion(message)
	}
	if key, isKey := message.(tea.KeyPressMsg); isKey {
		edit.status = ""
		switch key.String() {
		case "esc":
			return edit.saveAndClose()
		case "ctrl+s":
			if err := edit.save(); err == nil {
				edit.status = styleSuccess.Render("Enregistré")
			}
			return edit, nil
		case "ctrl+q":
			return edit.askDiscard()
		}
	}
	var command tea.Cmd
	edit.area, command = edit.area.Update(message)
	return edit, command
}

func (edit *editor) updateQuestion(message tea.Msg) (screen, tea.Cmd) {
	isDone, next, command := edit.question.Update(message)
	if isDone {
		edit.question = nil
	}
	if next == nil {
		next = edit
	}
	return next, command
}

// save enregistre le texte s'il a changé. En cas d'échec, l'erreur s'affiche
// et le texte reste à l'écran.
func (edit *editor) save() error {
	text := edit.area.Value()
	if text == edit.savedText {
		return nil
	}
	if err := edit.library.SaveNote(context.Background(), edit.note.ID, edit.note.Title, text); err != nil {
		edit.status = styleError.Render("Non enregistré : " + err.Error())
		return err
	}
	edit.savedText = text
	edit.hasSaved = true
	return nil
}

// SaveBeforeClosing protège le texte quand l'application se ferme.
func (edit *editor) SaveBeforeClosing() error {
	return edit.save()
}

// ShowNotice ne cache jamais un message de l'éditeur, comme un échec.
func (edit *editor) ShowNotice(text string) {
	if edit.status == "" {
		edit.status = text
	}
}

func (edit *editor) saveAndClose() (screen, tea.Cmd) {
	if err := edit.save(); err != nil {
		return edit, nil
	}
	return edit.close()
}

func (edit *editor) close() (screen, tea.Cmd) {
	edit.back.reloadNotes(edit.note.ID)
	return edit.back, nil
}

// askDiscard propose de retrouver la note telle qu'elle était à l'ouverture.
func (edit *editor) askDiscard() (screen, tea.Cmd) {
	hasChanged := edit.hasSaved || edit.area.Value() != edit.savedText
	if !hasChanged {
		return edit.close()
	}
	edit.question = &confirmDialog{
		question: "Abandonner toutes les modifications ?",
		accept:   edit.discard,
	}
	return edit, nil
}

func (edit *editor) discard() (screen, tea.Cmd) {
	if edit.hasSaved {
		err := edit.library.SaveNote(context.Background(), edit.note.ID, edit.note.Title, edit.note.Body)
		if err != nil {
			edit.status = styleError.Render("Abandon impossible : " + err.Error())
			return edit, nil
		}
	}
	return edit.close()
}

func (edit *editor) View() string {
	footer := edit.status
	if footer == "" {
		footer = renderHints([]hint{{"Échap", "enregistrer et fermer"}, {"Ctrl+S", "enregistrer"}, {"Ctrl+Q", "abandonner"}})
	}
	if edit.question != nil {
		footer = edit.question.View(edit.width)
	}
	return frame{
		width:      edit.width,
		height:     edit.height,
		headerLeft: styleTitle.Render(edit.note.Title),
		right:      indent(strings.Split(edit.area.View(), "\n")),
		footer:     footer,
	}.render()
}
