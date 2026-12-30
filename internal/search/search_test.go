package search

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"notes-tui/internal/core"
	"notes-tui/internal/storage"
)

func openLibrary(t testing.TB) *core.Library {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notes.db")
	database, err := storage.Open(context.Background(), path, bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	library := core.NewLibrary(database)
	t.Cleanup(func() { library.Close() })
	return library
}

func addNotebook(t testing.TB, library *core.Library, name string) core.NotebookID {
	t.Helper()
	id, err := library.CreateNotebook(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func addNote(t testing.TB, library *core.Library, notebookID core.NotebookID, title, body string) core.NoteID {
	t.Helper()
	id, err := library.CreateNote(context.Background(), notebookID, title)
	if err != nil {
		t.Fatal(err)
	}
	if err := library.SaveNote(context.Background(), id, title, body); err != nil {
		t.Fatal(err)
	}
	return id
}

func searchTitles(t testing.TB, library *core.Library, query core.SearchQuery) []string {
	t.Helper()
	results, err := Engine{}.Search(context.Background(), library, query)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, result := range results.Results {
		titles = append(titles, result.Note.Title)
	}
	return titles
}

// matches indique si une note, faite d'un titre et d'un contenu, est trouvée.
func matches(title, body, text string, mode core.SearchMode) bool {
	note := core.Note{NoteSummary: core.NoteSummary{Title: title}, Body: body}
	_, found := newMatcher(core.SearchQuery{Text: text, Mode: mode}).match(note)
	return found
}

func TestModes(t *testing.T) {
	const decomposed = "un cafe\u0301 noir"
	cases := []struct {
		body, text           string
		fuzzy, exact, strict bool
	}{
		{"Un Café noir", "café", true, true, false},
		{"Un Café noir", "Café", true, true, true},
		{"Un Café noir", "cafe", true, true, false},
		{decomposed, "café", true, true, true},
		{decomposed, "cafe", true, true, false},
		{decomposed, "caf", true, true, true},
		{"un cœur", "coeur", true, true, false},
		{"un cœur", "cœur", true, true, true},
		{"l’eau", "l'eau", true, true, false},
		{"réunion de budget", "budget réunion", true, false, false},
		{"réunion de budget", "union de bud", true, true, true},
		{"réunion de budget", "renion", true, false, false},
		{"réunion\nbudget", "réunion budget", false, false, false},
		{"anticonstitutionnellement", "aie", false, false, false},
		{"arbre", "ab", false, false, false},
		{"日本語のとても長いメモです", "日本", true, true, true},
		{"du C++ moderne", "++", true, true, true},
		{"un arbre", "r", true, true, true},
		{"un arbre", "\u0301", false, false, false},
	}
	for _, item := range cases {
		for mode, expected := range map[core.SearchMode]bool{
			core.SearchFuzzy: item.fuzzy, core.SearchExact: item.exact, core.SearchStrict: item.strict,
		} {
			if found := matches("", item.body, item.text, mode); found != expected {
				t.Errorf("%q dans %q, recherche %s : %v, attendu %v", item.text, item.body, mode.Label(), found, expected)
			}
		}
	}
}

func TestInitialsFindATitleButNotScatteredLetters(t *testing.T) {
	if !matches("Réunion budget trimestre", "", "rbt", core.SearchFuzzy) {
		t.Error("les initiales ne trouvent pas le titre")
	}
	if matches("Compte rendu du déménagement chez Lucie", "", "mule", core.SearchFuzzy) {
		t.Error("des lettres prises au hasard trouvent un titre")
	}
}

// highlighted entoure de crochets ce qui est surligné dans l'original.
func highlighted(text string, spans []core.TextSpan) string {
	var marked strings.Builder
	position := 0
	for _, span := range spans {
		marked.WriteString(text[position:span.Start] + "[" + text[span.Start:span.End] + "]")
		position = span.End
	}
	return marked.String() + text[position:]
}

func TestHighlightsFallOnTheOriginalCharacters(t *testing.T) {
	cases := []struct {
		body, text string
		mode       core.SearchMode
		expected   string
	}{
		{"été, étés", "ete", core.SearchExact, "[été], [été]s"},
		{"un e\u0301te\u0301 long", "ete", core.SearchExact, "un [e\u0301te\u0301] long"},
		{"un e\u0301te\u0301 long", "été", core.SearchStrict, "un [e\u0301te\u0301] long"},
		{"été e", "e", core.SearchStrict, "été [e]"},
		{"œuf et bœuf", "oeuf", core.SearchExact, "[œuf] et b[œuf]"},
		{"œuf", "e", core.SearchExact, "[œ]uf"},
		{"メモ日本語 日本", "日本", core.SearchExact, "メモ[日本]語 [日本]"},
		{"É日本œ fin", "fin", core.SearchExact, "É日本œ [fin]"},
		{"\u0301 accent seul", "seul", core.SearchExact, "\u0301 accent [seul]"},
		{"rien\nla réunion du soir", "renion soir", core.SearchFuzzy, "rien\nla [ré]u[nion] du [soir]"},
		{"budgets\nle budget", "budget", core.SearchFuzzy, "budgets\nle [budget]"},
		{"メモ日本語", "日本", core.SearchFuzzy, "メモ[日本]語"},
	}
	for _, item := range cases {
		note := core.Note{Body: item.body}
		highlights := Engine{}.Highlight(note, core.SearchQuery{Text: item.text, Mode: item.mode})
		if marked := highlighted(item.body, highlights.Body); marked != item.expected {
			t.Errorf("%q, recherche %s : %q, attendu %q", item.text, item.mode.Label(), marked, item.expected)
		}
	}
}

func TestScatteredLettersAreHighlightedInTheTitle(t *testing.T) {
	note := core.Note{NoteSummary: core.NoteSummary{Title: "Réunion é budget trimestre"}}
	highlights := Engine{}.Highlight(note, core.SearchQuery{Text: "rbt"})
	if marked := highlighted(note.Title, highlights.Title); marked != "[R]éunion é [b]udget [t]rimestre" {
		t.Errorf("titre surligné : %q", marked)
	}
}

func TestTitlesComeFirstThenTheBestLines(t *testing.T) {
	library := openLibrary(t)
	notebookID := addNotebook(t, library, "Carnet")
	addNote(t, library, notebookID, "Lettres éloignées", "le budgetaire")
	addNote(t, library, notebookID, "Contenu", "un budget précis")
	addNote(t, library, notebookID, "Budget 2027", "")
	addNote(t, library, notebookID, "Sans rapport", "rien")

	titles := searchTitles(t, library, core.SearchQuery{Text: "budget"})
	if !slices.Equal(titles, []string{"Budget 2027", "Contenu", "Lettres éloignées"}) {
		t.Errorf("ordre : %v", titles)
	}
}

func TestScope(t *testing.T) {
	library := openLibrary(t)
	home := addNotebook(t, library, "Maison")
	work := addNotebook(t, library, "Travail")
	addNote(t, library, home, "Courses", "du café")
	addNote(t, library, work, "Pause", "du café")

	if titles := searchTitles(t, library, core.SearchQuery{Text: "café", NotebookID: work}); !slices.Equal(titles, []string{"Pause"}) {
		t.Errorf("dans un carnet : %v", titles)
	}
	results, err := Engine{}.Search(context.Background(), library, core.SearchQuery{Text: "café"})
	if err != nil || results.TotalCount != 2 {
		t.Fatalf("dans tous les carnets : %v (%v)", results, err)
	}
	if results.Results[0].NotebookName != "Travail" {
		t.Errorf("nom du carnet : %q", results.Results[0].NotebookName)
	}
}

// Deux carnets entremêlés et plus de notes qu'un lot n'en contient.
func TestEveryBatchIsRead(t *testing.T) {
	library := openLibrary(t)
	first := addNotebook(t, library, "Un")
	second := addNotebook(t, library, "Deux")
	const count = 1_001
	for index := range count {
		for _, notebookID := range []core.NotebookID{first, second} {
			if _, err := library.CreateNote(context.Background(), notebookID, fmt.Sprintf("Note %d", index)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for notebookID, expected := range map[core.NotebookID]int{0: 2 * count, first: count} {
		results, err := Engine{}.Search(context.Background(), library, core.SearchQuery{Text: "note", NotebookID: notebookID})
		if err != nil || results.TotalCount != expected || len(results.Results) != MaximumResults {
			t.Errorf("carnet %d : %d notes dont %d montrées (%v)", notebookID, results.TotalCount, len(results.Results), err)
		}
	}
}

func TestCancelledSearchStops(t *testing.T) {
	library := openLibrary(t)
	notebookID := addNotebook(t, library, "Carnet")
	for index := range 5 {
		addNote(t, library, notebookID, fmt.Sprintf("Note %d", index), "")
	}
	ctx, cancel := context.WithCancel(context.Background())
	visited := 0
	err := library.EachNote(ctx, 0, func(core.Note) error {
		visited++
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || visited != 1 {
		t.Errorf("%d notes lues après l'annulation (%v)", visited, err)
	}
	if _, err := (Engine{}).Search(ctx, library, core.SearchQuery{Text: "note"}); !errors.Is(err, context.Canceled) {
		t.Errorf("erreur inattendue : %v", err)
	}
}

// La connexion est unique : une recherche doit la rendre entre deux lots.
func TestAWriteDoesNotWaitForTheEndOfASearch(t *testing.T) {
	library := openLibrary(t)
	notebookID := addNotebook(t, library, "Carnet")
	noteID := addNote(t, library, notebookID, "Note", "")
	err := library.EachNote(context.Background(), 0, func(core.Note) error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return library.SaveNote(ctx, noteID, "Note", "enregistré pendant la recherche")
	})
	if err != nil {
		t.Error(err)
	}
}

const benchmarkNoteCount = 10_000

// fillLibrary crée des notes d'environ 1 300 caractères, toutes différentes.
func fillLibrary(b *testing.B, library *core.Library) {
	vocabulary := strings.Fields("réunion budget projet équipe client facture livraison été jardin recette " +
		"voyage maison travail idée lecture musique santé école téléphone rendez-vous important " +
		"demain semaine rapport analyse décision question réponse problème solution le la les de du des un une et à")
	notebookID := addNotebook(b, library, "Grand carnet")
	state := uint32(1)
	randomWord := func() string {
		state = state*1664525 + 1013904223
		return vocabulary[int(state>>16)%len(vocabulary)]
	}
	for index := range benchmarkNoteCount {
		var body strings.Builder
		for word := range 200 {
			body.WriteString(randomWord())
			if word%12 == 11 {
				body.WriteString("\n")
			} else {
				body.WriteString(" ")
			}
		}
		addNote(b, library, notebookID, fmt.Sprintf("%s %s %d", randomWord(), randomWord(), index), body.String())
	}
}

func BenchmarkSearchTenThousandNotes(b *testing.B) {
	library := openLibrary(b)
	fillLibrary(b, library)
	for _, mode := range []core.SearchMode{core.SearchFuzzy, core.SearchExact, core.SearchStrict} {
		for _, text := range []string{"rapport budget", "introuvable"} {
			b.Run(mode.Label()+"/"+text, func(b *testing.B) {
				total := 0
				for b.Loop() {
					results, err := Engine{}.Search(context.Background(), library, core.SearchQuery{Text: text, Mode: mode})
					if err != nil {
						b.Fatal(err)
					}
					total = results.TotalCount
				}
				b.ReportMetric(float64(total), "notes")
			})
		}
	}
	b.Run("floue/un seul carnet", func(b *testing.B) {
		for b.Loop() {
			if _, err := (Engine{}).Search(context.Background(), library, core.SearchQuery{Text: "rapport budget", NotebookID: 1}); err != nil {
				b.Fatal(err)
			}
		}
	})
}
