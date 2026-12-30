package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// typingDelay laisse le temps de taper la lettre suivante avant de chercher.
const typingDelay = 80 * time.Millisecond

// searchScreen cherche des notes pendant la saisie.
type searchScreen struct {
	library *core.Library
	engine  core.SearchEngine
	actions *actionRegistry
	back    *browser

	input    textinput.Model
	mode     core.SearchMode
	notebook core.Notebook // Le carnet d'où l'on vient. Vide s'il n'y en a pas.
	isGlobal bool          // Vrai pour chercher dans tous les carnets.

	// La recherche en cours. Chaque recherche a un numéro : un résultat qui
	// porte un ancien numéro est ignoré.
	sequence int
	cancel   context.CancelFunc
	running  sync.Mutex // Tenu tant qu'une recherche lit la base.

	// Les résultats à l'écran, et la saisie qui les a donnés.
	shownQuery core.SearchQuery
	hasResults bool
	results    []core.SearchResult
	totalCount int
	resultAt   selection
	preview    []string

	status        string
	width, height int
}

// searchFinishedMsg porte le résultat d'une recherche.
type searchFinishedMsg struct {
	target         *searchScreen
	sequence       int
	query          core.SearchQuery
	keepsSelection bool
	results        core.SearchResults
	err            error
}

func newSearchScreen(back *browser) *searchScreen {
	input := textinput.New()
	input.Prompt = ""
	notebook, _ := back.currentNotebook()
	return &searchScreen{
		library:  back.library,
		engine:   back.engine,
		actions:  back.actions,
		back:     back,
		input:    input,
		notebook: notebook,
		isGlobal: back.level == levelNotebooks,
		cancel:   func() {},
	}
}

func (search *searchScreen) Resize(width, height int) {
	search.width, search.height = width, height
	search.input.SetWidth(max(1, width-ansiWidth(searchPrompt)-2))
	search.resultAt.setHeight(search.rows())
	search.refreshPreview()
}

// Resume relance la recherche en arrivant sur l'écran : une note a pu être
// modifiée ou supprimée depuis.
func (search *searchScreen) Resume() tea.Cmd {
	search.dropMissingResult()
	return tea.Batch(search.input.Focus(), search.start(0, true))
}

// Pause annule la recherche et attend qu'elle ait cessé de lire la base.
func (search *searchScreen) Pause() {
	search.cancel()
	search.running.Lock()
	defer search.running.Unlock()
}

func (search *searchScreen) Update(message tea.Msg) (screen, tea.Cmd) {
	if finished, isFinished := message.(searchFinishedMsg); isFinished {
		search.receive(finished)
		return search, nil
	}
	if key, isKey := message.(tea.KeyPressMsg); isKey {
		search.status = ""
		if found, exists := search.actions.find(key.String(), levelSearch); exists {
			return found.runInSearch(search)
		}
	}
	previousText := search.input.Value()
	var command tea.Cmd
	search.input, command = search.input.Update(message)
	if search.input.Value() != previousText {
		command = tea.Batch(command, search.start(typingDelay, false))
	}
	return search, command
}

// --- Recherche ---

func (search *searchScreen) query() core.SearchQuery {
	query := core.SearchQuery{Text: search.input.Value(), Mode: search.mode}
	if !search.isGlobal {
		query.NotebookID = search.notebook.ID
	}
	return query
}

// start annule la recherche précédente et en prépare une autre, qui
// s'exécutera en arrière-plan.
func (search *searchScreen) start(delay time.Duration, keepsSelection bool) tea.Cmd {
	search.cancel()
	search.sequence++
	query := search.query()
	if strings.TrimSpace(query.Text) == "" {
		search.clearResults()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	search.cancel = cancel
	finished := searchFinishedMsg{target: search, sequence: search.sequence, query: query, keepsSelection: keepsSelection}
	return func() tea.Msg {
		defer cancel()
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil
		}
		search.running.Lock()
		defer search.running.Unlock()
		if ctx.Err() != nil {
			return nil
		}
		finished.results, finished.err = search.engine.Search(ctx, search.library, query)
		return finished
	}
}

// receive montre un résultat, sauf s'il ne répond plus à la dernière saisie.
func (search *searchScreen) receive(finished searchFinishedMsg) {
	isStale := finished.target != search || finished.sequence != search.sequence
	if isStale || errors.Is(finished.err, context.Canceled) {
		return
	}
	if finished.err != nil {
		search.showError(finished.err)
		return
	}
	selected, _ := search.currentResult()
	search.shownQuery = finished.query
	search.hasResults = true
	search.results = finished.results.Results
	search.totalCount = finished.results.TotalCount

	search.resultAt.setCount(len(search.results))
	search.resultAt.moveTo(0)
	if finished.keepsSelection {
		search.selectNote(selected.Note.ID)
	}
	search.refreshPreview()
}

func (search *searchScreen) selectNote(id core.NoteID) {
	for index, result := range search.results {
		if result.Note.ID == id {
			search.resultAt.moveTo(index)
		}
	}
}

func (search *searchScreen) clearResults() {
	search.hasResults = false
	search.results = nil
	search.totalCount = 0
	search.resultAt.setCount(0)
	search.preview = nil
}

// dropMissingResult retire tout de suite la note qui vient d'être supprimée,
// sans attendre la nouvelle recherche.
func (search *searchScreen) dropMissingResult() {
	selected, exists := search.currentResult()
	if !exists {
		return
	}
	if _, err := search.library.Note(context.Background(), selected.Note.ID); !errors.Is(err, core.ErrNotFound) {
		return
	}
	search.results = slices.Delete(search.results, search.resultAt.index, search.resultAt.index+1)
	search.totalCount--
	search.resultAt.setCount(len(search.results))
	search.refreshPreview()
}

func (search *searchScreen) currentResult() (core.SearchResult, bool) {
	if search.resultAt.index >= len(search.results) {
		return core.SearchResult{}, false
	}
	return search.results[search.resultAt.index], true
}

// refreshPreview met en page la note choisie, à la première correspondance.
func (search *searchScreen) refreshPreview() {
	search.preview = nil
	result, exists := search.currentResult()
	isVisible := search.width >= narrowWidth
	if !exists || !isVisible {
		return
	}
	note, err := search.library.Note(context.Background(), result.Note.ID)
	if errors.Is(err, core.ErrNotFound) {
		return // La recherche suivante retirera cette note.
	}
	if err != nil {
		search.showError(err)
		return
	}
	highlights := search.engine.Highlight(note, search.shownQuery)
	search.preview = indent(layoutAroundMatch(note, highlights, previewTextWidth(search.width), search.rows()))
}

func (search *searchScreen) showError(err error) {
	search.status = styleError.Render(printable(capitalize(err.Error())))
}

// --- Actions ---

func (search *searchScreen) move(distance int) (screen, tea.Cmd) {
	previous := search.resultAt.index
	search.resultAt.moveTo(previous + distance)
	if search.resultAt.index != previous {
		search.refreshPreview()
	}
	return search, nil
}

func (search *searchScreen) pageSize() int {
	return max(1, search.rows()-1)
}

func (search *searchScreen) changeMode() (screen, tea.Cmd) {
	search.mode = search.mode.Next()
	return search, search.start(0, false)
}

// changeScope bascule entre le carnet d'où l'on vient et tous les carnets.
func (search *searchScreen) changeScope() (screen, tea.Cmd) {
	hasNotebook := search.notebook.ID != 0
	if !hasNotebook {
		return search, nil
	}
	search.isGlobal = !search.isGlobal
	return search, search.start(0, false)
}

// read ouvre la note choisie. On y retrouve toutes les actions habituelles.
func (search *searchScreen) read() (screen, tea.Cmd) {
	result, exists := search.currentResult()
	if !exists {
		return search, nil
	}
	reader, err := newReaderFromSearch(search, result.Note)
	if err != nil {
		search.showError(err)
		return search, nil
	}
	return reader, nil
}

func (search *searchScreen) goBack() (screen, tea.Cmd) {
	return search.back.refreshed(), nil
}

func (search *searchScreen) showHelp() (screen, tea.Cmd) {
	return newHelpScreen(search, search.actions, levelSearch, search.back.vault.Location()), nil
}
