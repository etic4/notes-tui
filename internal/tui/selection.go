package tui

// selection retient la ligne choisie d'une liste et la partie visible.
type selection struct {
	index  int // Ligne choisie.
	offset int // Première ligne visible.
	count  int // Nombre total de lignes.
	height int // Nombre de lignes visibles.
}

// setCount adapte la sélection à une liste qui a changé de taille.
func (selected *selection) setCount(count int) {
	selected.count = count
	selected.moveTo(selected.index)
}

// setHeight adapte la sélection à la taille de l'écran.
func (selected *selection) setHeight(height int) {
	selected.height = max(1, height)
	selected.moveTo(selected.index)
}

// moveTo choisit une ligne et fait défiler la liste juste assez pour la voir.
func (selected *selection) moveTo(index int) {
	selected.index = max(0, min(index, selected.count-1))
	if selected.index < selected.offset {
		selected.offset = selected.index
	}
	if selected.index >= selected.offset+selected.height {
		selected.offset = selected.index - selected.height + 1
	}
	lastOffset := max(0, selected.count-selected.height)
	selected.offset = max(0, min(selected.offset, lastOffset))
}

// visibleRange renvoie la première ligne visible et celle qui suit la dernière.
func (selected *selection) visibleRange() (int, int) {
	return selected.offset, min(selected.count, selected.offset+selected.height)
}
