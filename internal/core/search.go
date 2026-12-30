package core

import "context"

// SearchMode est la façon de comparer la saisie aux notes.
type SearchMode int

const (
	// SearchFuzzy tolère des lettres manquantes.
	SearchFuzzy SearchMode = iota
	// SearchExact cherche la saisie telle quelle, sans tenir compte des
	// majuscules ni des accents.
	SearchExact
	// SearchStrict cherche la saisie telle quelle, majuscules et accents compris.
	SearchStrict
)

// Next passe au mode suivant. Après le plus strict, on revient au plus souple.
func (mode SearchMode) Next() SearchMode {
	if mode >= SearchStrict {
		return SearchFuzzy
	}
	return mode + 1
}

// Label renvoie le nom du mode, tel qu'il est montré à l'écran.
func (mode SearchMode) Label() string {
	switch mode {
	case SearchExact:
		return "exacte"
	case SearchStrict:
		return "exacte stricte"
	default:
		return "floue"
	}
}

// SearchQuery décrit une recherche.
type SearchQuery struct {
	Text string
	Mode SearchMode
	// NotebookID limite la recherche à un carnet. Zéro signifie : tous.
	NotebookID NotebookID
}

// SearchResult est une note trouvée.
type SearchResult struct {
	Note         NoteSummary
	NotebookName string
}

// SearchResults contient les meilleurs résultats, du plus proche au moins proche.
type SearchResults struct {
	Results []SearchResult
	// TotalCount compte toutes les notes trouvées, même celles que la liste
	// ne contient pas.
	TotalCount int
}

// TextSpan est un morceau de texte, donné en octets : [Start, End[.
type TextSpan struct {
	Start, End int
}

// Highlights indique ce qui, dans une note, correspond à une recherche. Les
// morceaux sont dans l'ordre du texte et ne se chevauchent pas.
type Highlights struct {
	Title []TextSpan
	Body  []TextSpan
}

// SearchEngine cherche dans les notes. L'interface n'en connaît que cela : un
// autre moteur peut donc remplacer celui de l'application.
type SearchEngine interface {
	// Search parcourt les notes. Elle s'arrête dès que le contexte est annulé.
	Search(ctx context.Context, library *Library, query SearchQuery) (SearchResults, error)
	// Highlight retrouve les correspondances dans une note déjà chargée.
	Highlight(note Note, query SearchQuery) Highlights
}
