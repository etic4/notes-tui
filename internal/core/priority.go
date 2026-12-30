package core

// Priority indique l'importance d'une note, de aucune à haute.
type Priority int

const (
	PriorityNone Priority = iota
	PriorityLow
	PriorityMedium
	PriorityHigh
)

// Next renvoie la priorité suivante. Après la plus haute, on revient à aucune.
func (p Priority) Next() Priority {
	if p >= PriorityHigh {
		return PriorityNone
	}
	return p + 1
}

// IsValid indique si la valeur fait partie des priorités connues.
func (p Priority) IsValid() bool {
	return p >= PriorityNone && p <= PriorityHigh
}

// Label renvoie le nom de la priorité, tel qu'il est montré à l'écran.
func (p Priority) Label() string {
	switch p {
	case PriorityLow:
		return "basse"
	case PriorityMedium:
		return "moyenne"
	case PriorityHigh:
		return "haute"
	default:
		return "aucune"
	}
}
