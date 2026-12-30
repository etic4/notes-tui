package tui

import (
	"errors"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

const minimumPassphraseLength = 8

var errPassphrasesDiffer = errors.New("les deux phrases de passe sont différentes")

// passphraseForm demande une ou plusieurs phrases de passe. Il sert à créer
// la base, à l'ouvrir et à changer de phrase.
type passphraseForm struct {
	title       string
	explanation string
	labels      []string
	inputs      []textinput.Model
	focused     int

	// submit reçoit les phrases saisies et s'exécute en arrière-plan : le
	// calcul de la clé est volontairement lent.
	submit func(values []string) (tea.Msg, error)
	// finish réagit au message d'un envoi réussi.
	finish func(message tea.Msg) (screen, tea.Cmd)
	// cancel réagit à la touche Échap.
	cancel      func() (screen, tea.Cmd)
	cancelLabel string

	isBusy       bool
	errorMessage string
	width        int
	height       int
}

// passphraseSubmittedMsg porte le résultat d'un envoi.
type passphraseSubmittedMsg struct {
	result tea.Msg
	err    error
}

// passphraseChangedMsg annonce que la nouvelle phrase est en place.
type passphraseChangedMsg struct{}

func newUnlockForm(vault Vault) *passphraseForm {
	form := newPassphraseForm("Notes", "", "Phrase de passe")
	form.submit = func(values []string) (tea.Msg, error) {
		library, err := vault.Unlock(values[0])
		return libraryOpenedMsg{library: library}, err
	}
	return form
}

func newCreationForm(vault Vault) *passphraseForm {
	form := newPassphraseForm(
		"Bienvenue",
		"Choisissez une phrase de passe : elle chiffre toutes vos notes. Si vous l'oubliez, personne ne pourra les relire.\n\n"+
			"Vos données seront dans "+vault.Location()+". Sauvegardez ensemble notes.db et notes.key.",
		"Phrase de passe", "Confirmation")
	form.submit = func(values []string) (tea.Msg, error) {
		if err := checkNewPassphrase(values[0], values[1]); err != nil {
			return nil, err
		}
		library, err := vault.Create(values[0])
		return libraryOpenedMsg{library: library}, err
	}
	return form
}

func newChangeForm(vault Vault, back *browser) *passphraseForm {
	form := newPassphraseForm("Changer de phrase de passe", "", "Phrase actuelle", "Nouvelle phrase", "Confirmation")
	form.submit = func(values []string) (tea.Msg, error) {
		if err := checkNewPassphrase(values[1], values[2]); err != nil {
			return nil, err
		}
		return passphraseChangedMsg{}, vault.ChangePassphrase(values[0], values[1])
	}
	form.finish = func(tea.Msg) (screen, tea.Cmd) {
		back.showSuccess("Phrase de passe changée")
		return back, nil
	}
	form.cancel = func() (screen, tea.Cmd) { return back, nil }
	form.cancelLabel = "retour"
	return form
}

func checkNewPassphrase(passphrase, confirmation string) error {
	if utf8.RuneCountInString(passphrase) < minimumPassphraseLength {
		return core.ErrPassphraseTooShort
	}
	if passphrase != confirmation {
		return errPassphrasesDiffer
	}
	return nil
}

func newPassphraseForm(title, explanation string, labels ...string) *passphraseForm {
	form := &passphraseForm{title: title, explanation: explanation, labels: labels}
	for range labels {
		input := textinput.New()
		input.Prompt = ""
		input.EchoMode = textinput.EchoPassword
		form.inputs = append(form.inputs, input)
	}
	form.inputs[0].Focus()
	// Par défaut, l'application reçoit elle-même le résultat, et Échap quitte.
	form.finish = func(message tea.Msg) (screen, tea.Cmd) {
		return form, func() tea.Msg { return message }
	}
	form.cancel = func() (screen, tea.Cmd) { return form, tea.Quit }
	form.cancelLabel = "quitter"
	return form
}

func (form *passphraseForm) Resize(width, height int) {
	form.width, form.height = width, height
	for index := range form.inputs {
		form.inputs[index].SetWidth(max(1, form.textWidth()-1))
	}
}

// textWidth garde des lignes assez courtes pour être lues facilement.
func (form *passphraseForm) textWidth() int {
	return max(1, min(60, form.width-4))
}

func (form *passphraseForm) Update(message tea.Msg) (screen, tea.Cmd) {
	if submitted, isResult := message.(passphraseSubmittedMsg); isResult {
		return form.receiveResult(submitted)
	}
	if form.isBusy {
		return form, nil
	}
	if key, isKey := message.(tea.KeyPressMsg); isKey {
		switch key.String() {
		case "esc":
			return form.cancel()
		case "enter":
			isLastField := form.focused == len(form.inputs)-1
			if isLastField {
				return form, form.send()
			}
			return form, form.focus(form.focused + 1)
		case "tab", "down":
			return form, form.focus(form.focused + 1)
		case "shift+tab", "up":
			return form, form.focus(form.focused - 1)
		}
		form.errorMessage = ""
	}
	var command tea.Cmd
	form.inputs[form.focused], command = form.inputs[form.focused].Update(message)
	return form, command
}

func (form *passphraseForm) receiveResult(submitted passphraseSubmittedMsg) (screen, tea.Cmd) {
	form.isBusy = false
	if submitted.err == nil {
		return form.finish(submitted.result)
	}
	form.errorMessage = submitted.err.Error()
	for index := range form.inputs {
		form.inputs[index].Reset()
	}
	return form, form.focus(0)
}

func (form *passphraseForm) focus(index int) tea.Cmd {
	form.inputs[form.focused].Blur()
	form.focused = (index + len(form.inputs)) % len(form.inputs)
	return form.inputs[form.focused].Focus()
}

func (form *passphraseForm) send() tea.Cmd {
	values := make([]string, len(form.inputs))
	for index, input := range form.inputs {
		values[index] = input.Value()
	}
	form.isBusy = true
	form.errorMessage = ""
	return func() tea.Msg {
		result, err := form.submit(values)
		return passphraseSubmittedMsg{result: result, err: err}
	}
}

func (form *passphraseForm) View() string {
	var lines []string
	if form.explanation != "" {
		lines = append(lines, wrapLines(form.explanation, form.textWidth(), 0)...)
		lines = append(lines, "")
	}
	for index, label := range form.labels {
		lines = append(lines, styleFaint.Render(label), form.inputs[index].View(), "")
	}
	switch {
	case form.isBusy:
		lines = append(lines, styleFaint.Render("Un instant…"))
	case form.errorMessage != "":
		for _, line := range wrapLines(capitalize(form.errorMessage), form.textWidth(), 0) {
			lines = append(lines, styleError.Render(line))
		}
	}
	// Sur un écran très court, les champs comptent plus que l'explication.
	if hidden := len(lines) - bodyHeight(form.height); hidden > 0 {
		lines = lines[hidden:]
	}
	return frame{
		width:      form.width,
		height:     form.height,
		headerLeft: styleTitle.Render(form.title),
		right:      indent(lines),
		footer:     renderHints([]hint{{"Entrée", "valider"}, {"Échap", form.cancelLabel}}),
	}.render()
}
