package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// progressInterval est le rythme auquel l'avancement est rafraîchi.
const progressInterval = 100 * time.Millisecond

// exportSettings retient les derniers choix, pour la durée de la session.
type exportSettings struct {
	directory   string
	hasMetadata bool
	format      string // Vide : le format par défaut.
}

func defaultExportSettings() *exportSettings {
	return &exportSettings{directory: "~/notes-export", hasMetadata: true}
}

// exportStep est l'étape où en est la question d'export.
type exportStep int

const (
	exportAsking exportStep = iota
	exportPlanning
	exportConfirming
	exportWriting
)

// exportDialog mène un export du début à la fin sur la dernière ligne : le
// choix du dossier, l'accord pour remplacer des fichiers, puis l'avancement.
type exportDialog struct {
	owner   *browser
	request core.ExportRequest
	label   string // Ce qui est exporté, par exemple « 3 notes ».

	step         exportStep
	input        textinput.Model
	hasMetadata  bool
	formats      []string // Le choix n'apparaît que s'il y en a plusieurs.
	formatAt     int
	errorMessage string

	task         backgroundTask
	plan         core.ExportPlan
	writtenCount atomic.Int64 // Écrit par l'export, lu par l'écran.
	isCancelled  bool
}

// exportPlannedMsg annonce que la liste des fichiers est prête.
type exportPlannedMsg struct {
	target *exportDialog
	plan   core.ExportPlan
	err    error
}

// exportFinishedMsg annonce la fin de l'écriture, réussie ou non.
type exportFinishedMsg struct {
	target       *exportDialog
	writtenCount int
	err          error
}

// exportProgressMsg rafraîchit l'avancement.
type exportProgressMsg struct {
	target *exportDialog
}

func newExportDialog(owner *browser, request core.ExportRequest, label string) (*exportDialog, tea.Cmd) {
	input := textinput.New()
	input.Prompt = ""
	input.SetValue(owner.exportSettings.directory)
	input.CursorEnd()
	command := input.Focus()
	formats := owner.exporter.Formats()
	return &exportDialog{
		formats:     formats,
		formatAt:    max(0, slices.Index(formats, owner.exportSettings.format)),
		owner:       owner,
		request:     request,
		label:       label,
		input:       input,
		hasMetadata: owner.exportSettings.hasMetadata,
	}, command
}

func (question *exportDialog) Update(message tea.Msg) (bool, screen, tea.Cmd) {
	switch message := message.(type) {
	case exportPlannedMsg:
		if message.target == question {
			return question.receivePlan(message)
		}
		return false, nil, nil
	case exportFinishedMsg:
		if message.target == question {
			return question.receiveEnd(message)
		}
		return false, nil, nil
	case exportProgressMsg:
		isWriting := message.target == question && question.step == exportWriting
		if isWriting {
			return false, nil, question.scheduleProgress()
		}
		return false, nil, nil
	}

	key, isKey := message.(tea.KeyPressMsg)
	switch question.step {
	case exportAsking:
		return question.updateInput(message)
	case exportConfirming:
		if isKey {
			return question.updateConfirmation(key)
		}
	case exportPlanning, exportWriting:
		if isKey && key.String() == "esc" {
			// La fin de l'export dira combien de fichiers ont été écrits.
			question.isCancelled = true
			question.task.cancel()
		}
	}
	return false, nil, nil
}

// --- Choix du dossier ---

func (question *exportDialog) updateInput(message tea.Msg) (bool, screen, tea.Cmd) {
	if key, isKey := message.(tea.KeyPressMsg); isKey {
		question.errorMessage = ""
		switch key.String() {
		case "esc":
			return true, nil, nil
		case "tab":
			question.hasMetadata = !question.hasMetadata
			return false, nil, nil
		case "ctrl+t":
			question.formatAt = (question.formatAt + 1) % len(question.formats)
			return false, nil, nil
		case "enter":
			return false, nil, question.startPlanning()
		}
	}
	var command tea.Cmd
	question.input, command = question.input.Update(message)
	return false, nil, command
}

func (question *exportDialog) startPlanning() tea.Cmd {
	question.step = exportPlanning
	question.request.Directory = question.input.Value()
	question.request.HasMetadata = question.hasMetadata
	question.request.Format = question.formats[question.formatAt]

	library, exporter, request := question.owner.library, question.owner.exporter, question.request
	return question.task.begin(0, func(ctx context.Context) tea.Msg {
		plan, err := exporter.Plan(ctx, library, request)
		return exportPlannedMsg{target: question, plan: plan, err: err}
	})
}

func (question *exportDialog) receivePlan(planned exportPlannedMsg) (bool, screen, tea.Cmd) {
	if question.isCancelled {
		return question.finishWithoutWriting()
	}
	if planned.err != nil {
		question.askAgain(planned.err)
		return false, nil, nil
	}
	question.plan = planned.plan
	question.owner.exportSettings.directory = question.input.Value()
	question.owner.exportSettings.hasMetadata = question.hasMetadata
	question.owner.exportSettings.format = question.request.Format
	if planned.plan.ReplacedCount() > 0 {
		question.step = exportConfirming
		return false, nil, nil
	}
	return false, nil, question.startWriting()
}

// askAgain revient à la saisie : un autre dossier peut convenir.
func (question *exportDialog) askAgain(err error) {
	question.step = exportAsking
	question.errorMessage = printable(capitalize(err.Error()))
}

// --- Accord et écriture ---

func (question *exportDialog) updateConfirmation(key tea.KeyPressMsg) (bool, screen, tea.Cmd) {
	switch key.String() {
	case "o", "O", "y", "Y":
		return false, nil, question.startWriting()
	case "n", "N", "esc":
		return question.finishWithoutWriting()
	}
	return false, nil, nil
}

func (question *exportDialog) finishWithoutWriting() (bool, screen, tea.Cmd) {
	question.owner.status = "Export annulé, rien n'a été écrit"
	return true, nil, nil
}

func (question *exportDialog) startWriting() tea.Cmd {
	question.step = exportWriting
	library, exporter, plan := question.owner.library, question.owner.exporter, question.plan
	write := question.task.begin(0, func(ctx context.Context) tea.Msg {
		writtenCount, err := exporter.Write(ctx, library, plan, func(count int) {
			question.writtenCount.Store(int64(count))
		})
		return exportFinishedMsg{target: question, writtenCount: writtenCount, err: err}
	})
	return tea.Batch(write, question.scheduleProgress())
}

func (question *exportDialog) scheduleProgress() tea.Cmd {
	return tea.Tick(progressInterval, func(time.Time) tea.Msg {
		return exportProgressMsg{target: question}
	})
}

func (question *exportDialog) receiveEnd(finished exportFinishedMsg) (bool, screen, tea.Cmd) {
	total := len(question.plan.Files)
	directory := printable(question.plan.Directory)
	switch {
	case finished.err == nil:
		question.owner.library.ReportExport(question.plan)
		question.owner.clearMarks()
		question.owner.showSuccess(successMessage(total, directory))
	case errors.Is(finished.err, context.Canceled) && finished.writtenCount == 0:
		return question.finishWithoutWriting()
	case errors.Is(finished.err, context.Canceled):
		question.owner.status = fmt.Sprintf("Export annulé : %s sur %d dans %s", writtenLabel(finished.writtenCount), total, directory)
	case finished.writtenCount == 0:
		question.askAgain(finished.err)
		return false, nil, nil
	default:
		question.owner.showError(fmt.Errorf("export interrompu, %s sur %d : %w", writtenLabel(finished.writtenCount), total, finished.err))
	}
	return true, nil, nil
}

func successMessage(count int, directory string) string {
	if count == 0 {
		return "Aucune note à écrire, dossier créé dans " + directory
	}
	return countLabel(count, "fichier exporté dans ", "fichiers exportés dans ") + directory
}

func writtenLabel(count int) string {
	return countLabel(count, "fichier écrit", "fichiers écrits")
}

// --- Affichage ---

func (question *exportDialog) View(width int) string {
	switch question.step {
	case exportPlanning:
		return "Préparation de l'export…   " + renderHints([]hint{{"Échap", "annuler"}})
	case exportWriting:
		progress := fmt.Sprintf("Export : %d sur %d   ", question.writtenCount.Load(), len(question.plan.Files))
		return progress + renderHints([]hint{{"Échap", "annuler"}})
	case exportConfirming:
		return question.confirmationView(width)
	}
	if question.errorMessage != "" {
		return styleError.Render(question.errorMessage)
	}
	return question.inputView(width)
}

func (question *exportDialog) confirmationView(width int) string {
	text := "1 fichier existe déjà. Le remplacer ?"
	if count := question.plan.ReplacedCount(); count > 1 {
		text = fmt.Sprintf("%d fichiers existent déjà. Les remplacer ?", count)
	}
	hints := renderHints([]hint{{"o", "oui"}, {"n", "non"}})
	return fitBetween(styleError.Render(text), "  "+hints, width-2)
}

// inputView rappelle toujours que le texte sera lisible par tous les logiciels.
func (question *exportDialog) inputView(width int) string {
	prefix := "Exporter " + question.label + " en clair vers : "
	if width < narrowWidth {
		prefix = "En clair vers : "
	}
	metadata := "non"
	if question.hasMetadata {
		metadata = "oui"
	}
	hints := []hint{{"Tab", "YAML : " + metadata}}
	if len(question.formats) > 1 {
		format := printable(question.formats[question.formatAt])
		hints = []hint{{"Ctrl+T", format}, {"Tab", "en-tête : " + metadata}}
	}
	suffix := "  " + renderHints(hints)
	const cursorWidth = 1
	available := width - ansiWidth(margin+prefix) - ansiWidth(suffix) - cursorWidth
	question.input.SetWidth(max(4, available))
	return prefix + question.input.View() + suffix
}
