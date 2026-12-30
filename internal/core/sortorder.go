package core

// SortOrder est l'ordre dans lequel une liste est présentée.
type SortOrder int

const (
	// SortByDate place les éléments modifiés le plus récemment en premier.
	SortByDate SortOrder = iota
	// SortByTitle range les éléments de A à Z, sans tenir compte des accents.
	SortByTitle
	// SortByPriority place les notes les plus importantes en premier.
	SortByPriority
)

// NextForNotes passe au tri suivant dans une liste de notes.
func (order SortOrder) NextForNotes() SortOrder {
	switch order {
	case SortByDate:
		return SortByTitle
	case SortByTitle:
		return SortByPriority
	default:
		return SortByDate
	}
}

// NextForNotebooks passe au tri suivant dans la liste des carnets.
// Un carnet n'a pas de priorité : seuls le nom et la date sont proposés.
func (order SortOrder) NextForNotebooks() SortOrder {
	if order == SortByTitle {
		return SortByDate
	}
	return SortByTitle
}

// Label renvoie le nom du tri, tel qu'il est montré à l'écran.
func (order SortOrder) Label() string {
	switch order {
	case SortByTitle:
		return "A-Z"
	case SortByPriority:
		return "priorité"
	default:
		return "date"
	}
}
