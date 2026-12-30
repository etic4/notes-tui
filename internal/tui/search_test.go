package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"notes-tui/internal/core"
)

// finishSearch joue la recherche en attente, sans le délai de saisie.
func (term *terminal) finishSearch() {
	term.t.Helper()
	search, isSearch := term.app.current.(*searchScreen)
	if !isSearch {
		term.t.Fatalf("l'écran de recherche n'est pas affiché :\n%s", term.screen())
	}
	if command := search.start(0, true); command != nil {
		term.app.Update(command())
	}
}

// search remplace la saisie et attend les résultats.
func (term *terminal) search(text string) {
	term.t.Helper()
	if search, isSearch := term.app.current.(*searchScreen); isSearch {
		search.input.Reset()
	}
	term.typeText(text)
	term.finishSearch()
}

// newSearchTerminal prépare deux carnets et revient à la liste des carnets.
func newSearchTerminal(t *testing.T) *terminal {
	term := newTerminal(t, 100, 24)
	for _, name := range []string{"Travail", "Maison"} {
		term.createNotebook(name)
		term.press("enter")
		term.createNote("Réunion "+name, "début\nle café est prêt\nfin de "+name)
		term.press("esc")
	}
	return term
}

func TestSearchFromTheNotebookList(t *testing.T) {
	term := newSearchTerminal(t)
	term.press("/")
	term.expect("Recherche · floue · tous les carnets")
	term.search("cafe")
	term.expect("2 résultats", "Réunion Travail", "Réunion Maison", "le café est prêt")

	term.press("tab") // La liste s'ouvre sur Maison, créé en dernier.
	term.finishSearch()
	term.expect("Recherche · floue · Maison", "1 résultat")
	term.refuse("Réunion Travail")

	term.press("ctrl+t")
	term.finishSearch()
	term.expect("Recherche · exacte · Maison", "1 résultat")
	term.press("ctrl+t")
	term.finishSearch()
	term.expect("exacte stricte", "Aucun résultat")
	term.press("esc")
	term.expect("Carnets")
}

func TestSearchFromANotebookStartsInside(t *testing.T) {
	term := newSearchTerminal(t)
	term.press("enter", "/")
	term.search("café")
	term.expect("Recherche · floue · Maison", "1 résultat")
	term.press("tab")
	term.finishSearch()
	term.expect("tous les carnets", "2 résultats")
}

func TestLettersAreTypedDuringASearch(t *testing.T) {
	term := newSearchTerminal(t)
	term.press("/")
	term.search("jkq?/")
	term.expect("› jkq?/")
}

func TestReadingAResultAndComingBack(t *testing.T) {
	term := newSearchTerminal(t)
	term.press("/")
	term.search("fin")
	term.press("down")
	result, _ := term.app.current.(*searchScreen).currentResult()
	term.press("enter")
	reader := term.app.current.(*browser)
	if reader.level != levelReader || reader.note.ID != result.Note.ID {
		t.Fatalf("note ouverte : %+v", reader.note)
	}

	term.press("p")
	term.expect("Priorité basse")
	term.press("r")
	term.typeText(" bis")
	term.press("enter")
	term.expect(result.Note.Title + " bis")
	term.press("e")
	term.typeText(" et fin")
	term.press("esc")
	term.expect("et fin")

	term.press("esc")
	term.expect("› fin", "2 résultats")
	term.finishSearch()
	term.expect(result.Note.Title + " bis")
	current, _ := term.app.current.(*searchScreen).currentResult()
	if current.Note.ID != result.Note.ID {
		t.Error("la sélection n'est pas restée sur la note")
	}
	term.press("esc")
	term.expect("Carnets")
}

func TestDeletingFromAResult(t *testing.T) {
	term := newSearchTerminal(t)
	term.press("/")
	term.search("café")
	deleted, _ := term.app.current.(*searchScreen).currentResult()
	term.press("enter", "d")
	term.expect("Supprimer « " + deleted.Note.Title + " » ?")
	term.press("o")
	// La note disparaît avant même la fin de la nouvelle recherche.
	term.expect("› café", "1 résultat")
	term.refuse(deleted.Note.Title)
	term.finishSearch()
	term.expect("1 résultat")
	if _, err := term.app.library.Note(context.Background(), deleted.Note.ID); err != core.ErrNotFound {
		t.Errorf("la note n'est pas supprimée : %v", err)
	}
}

func TestDeletingTheNoteFromWhichTheSearchStarted(t *testing.T) {
	term := newSearchTerminal(t)
	term.press("enter", "enter", "/")
	term.search("café")
	term.press("enter", "d", "o", "esc")
	term.expect("Maison", "Aucune note")
}

func TestStaleResultsAreIgnored(t *testing.T) {
	term := newSearchTerminal(t)
	term.press("/")
	search := term.app.current.(*searchScreen)
	search.input.SetValue("Travail")
	first := search.start(0, false)()
	search.input.SetValue("Maison")
	second := search.start(0, false)()
	term.app.Update(second)
	term.app.Update(first)
	term.expect("Réunion Maison")
	term.refuse("Réunion Travail")
}

func TestANewKeyCancelsThePreviousSearch(t *testing.T) {
	term := newSearchTerminal(t)
	term.press("/")
	search := term.app.current.(*searchScreen)
	search.input.SetValue("caf")
	first := search.start(typingDelay, false)
	search.input.SetValue("café")
	search.start(typingDelay, false)
	if message := first(); message != nil {
		t.Errorf("la recherche annulée a répondu : %v", message)
	}
}

func TestLeavingTheScreenCancelsTheSearch(t *testing.T) {
	for _, key := range []string{"esc", "f1"} {
		term := newSearchTerminal(t)
		term.press("/")
		search := term.app.current.(*searchScreen)
		search.input.SetValue("café")
		pending := search.start(0, false)
		term.press(key)
		if message := pending(); message != nil {
			t.Errorf("après %s, la recherche a répondu : %v", key, message)
		}
	}
}

// blockingEngine imite une longue recherche, qui ne finit que si on l'annule.
type blockingEngine struct {
	started  chan struct{}
	finished bool
}

func (engine *blockingEngine) Search(ctx context.Context, _ *core.Library, _ core.SearchQuery) (core.SearchResults, error) {
	close(engine.started)
	<-ctx.Done()
	engine.finished = true
	return core.SearchResults{}, ctx.Err()
}

func (engine *blockingEngine) Highlight(core.Note, core.SearchQuery) core.Highlights {
	return core.Highlights{}
}

func TestClosingWaitsForTheEndOfTheSearch(t *testing.T) {
	term := newSearchTerminal(t)
	term.press("/")
	search := term.app.current.(*searchScreen)
	engine := &blockingEngine{started: make(chan struct{})}
	search.engine = engine
	search.input.SetValue("café")
	pending := search.start(0, false)
	go pending()
	<-engine.started
	if err := term.app.close(); err != nil {
		t.Fatal(err)
	}
	if !engine.finished {
		t.Error("la base a été fermée pendant la recherche")
	}
}

func TestPreviewStartsAtTheFirstMatch(t *testing.T) {
	term := newTerminal(t, 100, 24)
	term.createNotebook("Carnet")
	term.press("enter")
	term.createNote("Longue", "x")
	noteID := term.app.current.(*browser).note.ID
	body := strings.Repeat("ligne ordinaire\n", 200) + strings.Repeat("mot ", 300) + "aiguille \x1b[31m fin\n" + strings.Repeat("suite\n", 50)
	if err := term.app.library.SaveNote(context.Background(), noteID, "Longue", body); err != nil {
		t.Fatal(err)
	}
	term.press("/")
	term.search("aiguille")
	term.expect("aiguille", "…", "suite")
	if content := term.app.View().Content; !strings.Contains(content, styleMatch.Render("aiguille")) {
		t.Error("la correspondance n'est pas surlignée")
	} else if strings.Contains(content, "\x1b[31m") {
		t.Error("une séquence de la note atteint le terminal")
	}
	term.press("enter")
	term.expect("aiguille", "suite")
	term.press("g")
	term.expect("Modifiée le", "ligne ordinaire")
}

func TestATruncatedListSaysSo(t *testing.T) {
	term := newTerminal(t, 100, 24)
	term.createNotebook("Carnet")
	notebook, _ := term.app.current.(*browser).currentNotebook()
	for index := range 120 {
		if _, err := term.app.library.CreateNote(context.Background(), notebook.ID, fmt.Sprintf("Note %d", index)); err != nil {
			t.Fatal(err)
		}
	}
	term.press("/")
	term.search("note")
	term.expect("100 sur 120")
}

func TestTypingStartsASearch(t *testing.T) {
	term := newSearchTerminal(t)
	term.press("/")
	_, command := term.app.Update(tea.PasteMsg{Content: "café"})
	term.app.Update(findSearchResult(t, command))
	term.expect("2 résultats")
}

// findSearchResult exécute les commandes groupées jusqu'au résultat attendu.
func findSearchResult(t *testing.T, command tea.Cmd) tea.Msg {
	t.Helper()
	messages := make(chan tea.Msg)
	var run func(tea.Cmd)
	run = func(command tea.Cmd) {
		if command == nil {
			return
		}
		message := command()
		if group, isGroup := message.(tea.BatchMsg); isGroup {
			for _, item := range group {
				go run(item)
			}
			return
		}
		messages <- message
	}
	go run(command)
	for {
		if finished, isFinished := (<-messages).(searchFinishedMsg); isFinished {
			return finished
		}
	}
}
