package tui

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// dialog est une courte question posée sur la dernière ligne de l'écran.
// La liste reste visible au-dessus.
type dialog interface {
	// Update renvoie true quand la question est terminée.
	Update(message tea.Msg) (isDone bool, next screen, command tea.Cmd)
	View(width int) string
}

// textDialog demande un nom ou un titre.
type textDialog struct {
	label  string
	input  textinput.Model
	accept func(value string) (screen, tea.Cmd, error)
	// errorMessage explique pourquoi la réponse a été refusée.
	errorMessage string
}

func newTextDialog(label, value string, accept func(string) (screen, tea.Cmd, error)) (*textDialog, tea.Cmd) {
	input := textinput.New()
	input.Prompt = ""
	input.SetValue(value)
	input.CursorEnd()
	command := input.Focus()
	return &textDialog{label: label, input: input, accept: accept}, command
}

func (question *textDialog) Update(message tea.Msg) (bool, screen, tea.Cmd) {
	if key, isKey := message.(tea.KeyPressMsg); isKey {
		switch key.String() {
		case "esc":
			return true, nil, nil
		case "enter":
			next, command, err := question.accept(question.input.Value())
			if err != nil {
				question.errorMessage = capitalize(err.Error())
				return false, nil, nil
			}
			return true, next, command
		}
		question.errorMessage = ""
	}
	var command tea.Cmd
	question.input, command = question.input.Update(message)
	return false, nil, command
}

func (question *textDialog) View(width int) string {
	prefix := question.label + " : "
	suffix := ""
	if question.errorMessage != "" {
		suffix = "  " + styleError.Render(question.errorMessage)
	}
	available := width - len([]rune(prefix)) - len([]rune(question.errorMessage)) - 4
	question.input.SetWidth(max(10, available))
	return prefix + question.input.View() + suffix
}

// confirmDialog demande un accord avant une suppression.
type confirmDialog struct {
	question string
	accept   func() (screen, tea.Cmd)
}

func (question *confirmDialog) Update(message tea.Msg) (bool, screen, tea.Cmd) {
	key, isKey := message.(tea.KeyPressMsg)
	if !isKey {
		return false, nil, nil
	}
	switch key.String() {
	case "o", "O", "y", "Y":
		next, command := question.accept()
		return true, next, command
	case "n", "N", "esc":
		return true, nil, nil
	}
	return false, nil, nil
}

func (question *confirmDialog) View(width int) string {
	hints := renderHints([]hint{{"o", "oui"}, {"n", "non"}})
	return fitBetween(styleError.Render(question.question), "  "+hints, width-2)
}
