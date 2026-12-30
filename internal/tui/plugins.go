package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// pluginScreen montre, avec le même filtre, les commandes des plugins ou les
// plugins eux-mêmes.
type pluginScreen struct {
	*services
	actions *actionRegistry
	back    *browser

	input          textinput.Model
	isManaging     bool // Vrai pour la liste des plugins.
	commands       []core.PluginCommand
	infos          []core.PluginInfo
	shownCommands  []core.PluginCommand
	shownInfos     []core.PluginInfo
	selected       selection
	question       dialog
	status         string
	isBusy         bool
	task           backgroundTask
	width, height  int
	hasChosenAList bool // L'utilisateur a pressé Tab : ne plus choisir pour lui.
}

// pluginCommandFinishedMsg porte ce qu'une commande demande à l'écran.
type pluginCommandFinishedMsg struct {
	target  *pluginScreen
	outcome core.PluginOutcome
	err     error
}

// pluginDecisionAppliedMsg annonce qu'un plugin est autorisé ou désactivé.
type pluginDecisionAppliedMsg struct {
	target  *pluginScreen
	message string
	err     error
}

func (b *browser) showPlugins() (screen, tea.Cmd) {
	return newPluginScreen(b), nil
}

func newPluginScreen(back *browser) *pluginScreen {
	input := textinput.New()
	input.Prompt = ""
	return &pluginScreen{services: back.services, actions: back.actions, back: back, input: input}
}

func (p *pluginScreen) Resize(width, height int) {
	p.width, p.height = width, height
	p.input.SetWidth(max(1, width-ansiWidth(searchPrompt)-2))
	p.selected.setHeight(p.rows())
}

func (p *pluginScreen) Resume() tea.Cmd {
	p.reload()
	return p.input.Focus()
}

// Pause interrompt la commande et attend qu'elle ait cessé d'utiliser la base.
func (p *pluginScreen) Pause() { p.task.stop() }

// ShowNotice montre un message venu d'un plugin.
func (p *pluginScreen) ShowNotice(text string) { p.status = text }

func (p *pluginScreen) Update(message tea.Msg) (screen, tea.Cmd) {
	switch message := message.(type) {
	case pluginsStartedMsg:
		p.reload()
		return p, nil
	case pluginCommandFinishedMsg:
		if message.target == p {
			return p.receiveOutcome(message)
		}
		return p, nil
	case pluginDecisionAppliedMsg:
		if message.target == p {
			p.receiveDecision(message)
		}
		return p, nil
	}
	key, isKey := message.(tea.KeyPressMsg)
	if p.isBusy {
		if isKey && key.String() == "esc" {
			p.task.cancel()
		}
		return p, nil
	}
	if p.question != nil {
		isDone, _, command := p.question.Update(message)
		if isDone {
			p.question = nil
		}
		return p, command
	}
	if isKey {
		p.status = ""
		if found, exists := p.actions.find(key.String(), levelPlugins); exists {
			return found.runInPlugins(p)
		}
	}
	previousText := p.input.Value()
	var command tea.Cmd
	p.input, command = p.input.Update(message)
	if p.input.Value() != previousText {
		p.selected.moveTo(0)
		p.applyFilter()
	}
	return p, command
}

// --- Listes ---

// reload relit les plugins. Sans commande à proposer, ce sont eux qui sont
// montrés d'abord.
func (p *pluginScreen) reload() {
	chosen, hadPlugin := p.currentPlugin()
	p.commands = p.plugins.Commands()
	p.infos = p.plugins.Plugins()
	slices.SortStableFunc(p.infos, func(first, second core.PluginInfo) int {
		return pluginRank(first) - pluginRank(second)
	})
	if !p.hasChosenAList {
		p.isManaging = len(p.commands) == 0
	}
	p.applyFilter()
	if hadPlugin {
		p.selectPlugin(chosen.Name)
	}
}

// selectPlugin garde le même plugin choisi, même si son rang a changé.
func (p *pluginScreen) selectPlugin(name string) {
	index := slices.IndexFunc(p.shownInfos, func(info core.PluginInfo) bool { return info.Name == name })
	if p.isManaging && index >= 0 {
		p.selected.moveTo(index)
	}
}

// pluginRank place en premier les plugins qui attendent une décision.
func pluginRank(info core.PluginInfo) int {
	if info.Status.AwaitsConsent() {
		return 0
	}
	return 1
}

// applyFilter garde les lignes qui contiennent tous les mots saisis.
func (p *pluginScreen) applyFilter() {
	words := strings.Fields(core.SortKey(p.input.Value()))
	p.shownCommands = nil
	for _, command := range p.commands {
		if containsEveryWord(command.Name+" "+command.Plugin+" "+command.Description, words) {
			p.shownCommands = append(p.shownCommands, command)
		}
	}
	p.shownInfos = nil
	for _, info := range p.infos {
		if containsEveryWord(info.Name+" "+info.Status.Label(), words) {
			p.shownInfos = append(p.shownInfos, info)
		}
	}
	count := len(p.shownCommands)
	if p.isManaging {
		count = len(p.shownInfos)
	}
	p.selected.setCount(count)
}

func containsEveryWord(text string, words []string) bool {
	key := core.SortKey(text)
	for _, word := range words {
		if !strings.Contains(key, word) {
			return false
		}
	}
	return true
}

func (p *pluginScreen) currentCommand() (core.PluginCommand, bool) {
	if p.isManaging || p.selected.index >= len(p.shownCommands) {
		return core.PluginCommand{}, false
	}
	return p.shownCommands[p.selected.index], true
}

func (p *pluginScreen) currentPlugin() (core.PluginInfo, bool) {
	if !p.isManaging || p.selected.index >= len(p.shownInfos) {
		return core.PluginInfo{}, false
	}
	return p.shownInfos[p.selected.index], true
}

func (p *pluginScreen) move(distance int) (screen, tea.Cmd) {
	p.selected.moveTo(p.selected.index + distance)
	return p, nil
}

func (p *pluginScreen) pageSize() int { return max(1, p.rows()-1) }

// changeList vide aussi le filtre : il désignait une ligne de l'autre liste.
func (p *pluginScreen) changeList() (screen, tea.Cmd) {
	p.input.Reset()
	p.isManaging = !p.isManaging
	p.hasChosenAList = true
	p.selected.moveTo(0)
	p.applyFilter()
	return p, nil
}

func (p *pluginScreen) goBack() (screen, tea.Cmd) {
	return p.back.refreshed(), nil
}

func (p *pluginScreen) showHelp() (screen, tea.Cmd) {
	return newHelpScreen(p, p.actions, levelPlugins, p.vault.Location()), nil
}

func (p *pluginScreen) choose() (screen, tea.Cmd) {
	if command, exists := p.currentCommand(); exists {
		return p, p.runCommand(command)
	}
	if info, exists := p.currentPlugin(); exists {
		return p, p.decide(info)
	}
	return p, nil
}

// --- Exécution d'une commande ---

// place indique à la commande ce que montre l'écran d'où l'on vient.
func (p *pluginScreen) place() core.PluginPlace {
	notebook, _ := p.back.currentNotebook()
	place := core.PluginPlace{NotebookID: notebook.ID}
	if p.back.level != levelNotebooks {
		note, _ := p.back.currentNote()
		place.NoteID = note.ID
	}
	return place
}

func (p *pluginScreen) runCommand(command core.PluginCommand) tea.Cmd {
	host, place := p.plugins, p.place()
	p.isBusy = true
	return p.task.begin(0, func(ctx context.Context) tea.Msg {
		outcome, err := host.Run(ctx, command, place)
		return pluginCommandFinishedMsg{target: p, outcome: outcome, err: err}
	})
}

// receiveOutcome revient aux notes, que la commande a pu changer.
func (p *pluginScreen) receiveOutcome(finished pluginCommandFinishedMsg) (screen, tea.Cmd) {
	p.isBusy = false
	if finished.err != nil {
		p.reload()
		p.showError(finished.err)
		return p, nil
	}
	next, err := p.destination(finished.outcome.OpenNote)
	if err != nil {
		p.showError(err)
		return p, nil
	}
	if target, canShow := next.(notifiable); canShow && finished.outcome.Message != "" {
		target.ShowNotice(printable(finished.outcome.Message))
	}
	return next, nil
}

func (p *pluginScreen) destination(noteID core.NoteID) (screen, error) {
	if noteID == 0 {
		return p.back.refreshed(), nil
	}
	note, err := p.library.Note(context.Background(), noteID)
	if err != nil {
		return nil, err
	}
	p.back.openedFrom = nil
	return p.back, p.back.placeOn(note.NoteSummary)
}

func (p *pluginScreen) showError(err error) {
	if errors.Is(err, context.Canceled) {
		p.status = "Interrompu"
		return
	}
	p.status = styleError.Render(printable(capitalize(err.Error())))
}

// --- Accord ---

// decide autorise ou désactive un plugin. Seule l'autorisation demande une
// confirmation : c'est elle qui donne accès aux notes.
func (p *pluginScreen) decide(info core.PluginInfo) tea.Cmd {
	host := p.plugins
	name := printable(info.Name)
	switch info.Status {
	case core.PluginInvalid:
		p.showError(errors.New(info.Error))
		return nil
	case core.PluginActive, core.PluginFailed:
		return p.apply(name+" est désactivé", func(ctx context.Context) error {
			return host.Disable(ctx, info.Name)
		})
	}
	p.question = &confirmDialog{
		question: fmt.Sprintf("Autoriser « %s » à lire et modifier toutes vos notes ?", name),
		accept: func() (screen, tea.Cmd) {
			return nil, p.apply(name+" est autorisé", func(ctx context.Context) error {
				return host.Authorize(ctx, info.Name)
			})
		},
	}
	return nil
}

func (p *pluginScreen) apply(message string, change func(context.Context) error) tea.Cmd {
	p.isBusy = true
	return p.task.begin(0, func(ctx context.Context) tea.Msg {
		return pluginDecisionAppliedMsg{target: p, message: message, err: change(ctx)}
	})
}

func (p *pluginScreen) receiveDecision(applied pluginDecisionAppliedMsg) {
	p.isBusy = false
	p.hasChosenAList = true // Rester sur la liste où la décision a été prise.
	p.reload()
	if applied.err != nil {
		p.showError(applied.err)
		return
	}
	p.status = styleSuccess.Render(applied.message)
}
