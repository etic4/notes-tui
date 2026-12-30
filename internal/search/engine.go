// Package search retrouve des notes à partir de quelques lettres.
//
// Il n'y a pas d'index : chaque recherche relit les notes, lot par lot. C'est
// assez rapide pour des milliers de notes, et rien n'est à tenir à jour.
package search

import (
	"cmp"
	"context"
	"slices"

	"notes-tui/internal/core"
)

// MaximumResults borne la liste. Au-delà, mieux vaut préciser la saisie.
const MaximumResults = 100

// Engine applique core.SearchEngine en relisant les notes.
type Engine struct{}

var _ core.SearchEngine = Engine{}

// matcher compare une note à la saisie, selon un mode.
type matcher interface {
	match(note core.Note) (rank, bool)
	highlight(note core.Note) core.Highlights
}

// tier est la première règle de classement : où se trouve la correspondance.
type tier int

const (
	tierTitle tier = iota
	tierBody
	tierScatteredTitle
)

// rank classe une note. Le plus petit coût est le meilleur.
type rank struct {
	tier tier
	cost int
}

// candidate est une note trouvée. Son contenu n'est pas gardé en mémoire.
type candidate struct {
	note core.NoteSummary
	rank rank
}

func newMatcher(query core.SearchQuery) matcher {
	switch query.Mode {
	case core.SearchStrict:
		return newExactMatcher(query.Text, foldStrictly)
	case core.SearchFuzzy:
		if fuzzyMatcher, hasWords := newFuzzyMatcher(query.Text); hasWords {
			return fuzzyMatcher
		}
	}
	return newExactMatcher(query.Text, foldLoosely)
}

// Search parcourt les notes et renvoie les meilleures.
func (Engine) Search(ctx context.Context, library *core.Library, query core.SearchQuery) (core.SearchResults, error) {
	if isBlank(query.Text) {
		return core.SearchResults{}, nil
	}
	notebookNames, err := loadNotebookNames(ctx, library)
	if err != nil {
		return core.SearchResults{}, err
	}
	matcher := newMatcher(query)
	var candidates []candidate
	err = library.EachNote(ctx, query.NotebookID, func(note core.Note) error {
		if rank, matches := matcher.match(note); matches {
			candidates = append(candidates, candidate{note: note.NoteSummary, rank: rank})
		}
		return nil
	})
	if err != nil {
		return core.SearchResults{}, err
	}

	slices.SortFunc(candidates, compareCandidates)
	results := core.SearchResults{TotalCount: len(candidates)}
	for _, found := range candidates[:min(len(candidates), MaximumResults)] {
		results.Results = append(results.Results, core.SearchResult{
			Note:         found.note,
			NotebookName: notebookNames[found.note.NotebookID],
		})
	}
	return results, nil
}

// Highlight retrouve les correspondances dans une note.
func (Engine) Highlight(note core.Note, query core.SearchQuery) core.Highlights {
	if isBlank(query.Text) {
		return core.Highlights{}
	}
	return newMatcher(query).highlight(note)
}

// compareCandidates range les notes : l'emplacement, le coût, puis la plus
// récemment modifiée.
func compareCandidates(a, b candidate) int {
	return cmp.Or(
		cmp.Compare(a.rank.tier, b.rank.tier),
		cmp.Compare(a.rank.cost, b.rank.cost),
		b.note.UpdatedAt.Compare(a.note.UpdatedAt),
		cmp.Compare(b.note.ID, a.note.ID),
	)
}

func loadNotebookNames(ctx context.Context, library *core.Library) (map[core.NotebookID]string, error) {
	notebooks, err := library.Notebooks(ctx, core.SortByTitle)
	if err != nil {
		return nil, err
	}
	names := make(map[core.NotebookID]string, len(notebooks))
	for _, notebook := range notebooks {
		names[notebook.ID] = notebook.Name
	}
	return names, nil
}

// mergeSpans range les morceaux et réunit ceux qui se touchent.
func mergeSpans(spans []core.TextSpan) []core.TextSpan {
	slices.SortFunc(spans, func(a, b core.TextSpan) int { return cmp.Compare(a.Start, b.Start) })
	var merged []core.TextSpan
	for _, span := range spans {
		last := len(merged) - 1
		if last >= 0 && span.Start <= merged[last].End {
			merged[last].End = max(merged[last].End, span.End)
			continue
		}
		merged = append(merged, span)
	}
	return merged
}
