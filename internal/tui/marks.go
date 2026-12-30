package tui

import "fmt"

// markSymbol signale un élément sélectionné, à la place de la marge.
const markSymbol = "•"

// markSet retient les éléments sélectionnés avec Espace. Ils sont désignés
// par leur identifiant : changer de tri ne change pas la sélection.
type markSet[ID comparable] map[ID]bool

func (marks markSet[ID]) toggle(id ID) {
	if marks[id] {
		delete(marks, id)
		return
	}
	marks[id] = true
}

// keepOnly oublie les éléments qui n'existent plus.
func (marks markSet[ID]) keepOnly(existing map[ID]bool) {
	for id := range marks {
		if !existing[id] {
			delete(marks, id)
		}
	}
}

// symbol renvoie ce qui précède un élément dans sa liste.
func (marks markSet[ID]) symbol(id ID) string {
	if marks[id] {
		return markSymbol
	}
	return margin
}

// title ajoute le nombre d'éléments sélectionnés à un titre.
func (marks markSet[ID]) title(title, singular, plural string) string {
	switch len(marks) {
	case 0:
		return title
	case 1:
		return title + " · 1 " + singular
	default:
		return fmt.Sprintf("%s · %d %s", title, len(marks), plural)
	}
}
