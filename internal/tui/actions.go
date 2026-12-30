package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// level indique où l'on se trouve : dans la liste des carnets, dans les notes
// d'un carnet, ou dans la lecture d'une note.
type level int

const (
	levelNotebooks level = iota
	levelNotes
	levelReader
)

var everyLevel = []level{levelNotebooks, levelNotes, levelReader}

// action relie des touches à un effet. L'aide et la dernière ligne de
// l'écran sont tirées de cette description : elles sont toujours à jour.
type action struct {
	keys        []string // Noms donnés par Bubble Tea.
	displayKeys string   // Nom montré à l'utilisateur.
	description string   // Texte de l'aide.
	hint        string   // Texte de la dernière ligne. Vide : non montrée.
	levels      []level
	run         func(*browser) (screen, tea.Cmd)
}

// actionRegistry contient toutes les actions disponibles. C'est ici qu'un
// plugin pourra ajouter les siennes.
type actionRegistry struct {
	actions []action
}

func (registry *actionRegistry) register(actions ...action) {
	registry.actions = append(registry.actions, actions...)
}

// find cherche l'action liée à une touche, là où l'on se trouve.
func (registry *actionRegistry) find(key string, current level) (action, bool) {
	for _, candidate := range registry.actions {
		if slices.Contains(candidate.levels, current) && slices.Contains(candidate.keys, key) {
			return candidate, true
		}
	}
	return action{}, false
}

// hints renvoie les quelques touches à rappeler en bas de l'écran.
func (registry *actionRegistry) hints(current level) []hint {
	var hints []hint
	for _, candidate := range registry.actions {
		if candidate.hint != "" && slices.Contains(candidate.levels, current) {
			hints = append(hints, hint{key: candidate.displayKeys, label: candidate.hint})
		}
	}
	return hints
}

// defaultActions décrit toutes les touches de l'application.
func defaultActions() *actionRegistry {
	notebooksOnly := []level{levelNotebooks}
	notesOnly := []level{levelNotes}
	bothLists := []level{levelNotebooks, levelNotes}
	insideNotebook := []level{levelNotes, levelReader}

	registry := &actionRegistry{}
	registry.register(
		action{keys: []string{"up", "k"}, displayKeys: "↑ k", description: "Monter", levels: everyLevel,
			run: func(b *browser) (screen, tea.Cmd) { return b.move(-1) }},
		action{keys: []string{"down", "j"}, displayKeys: "↓ j", description: "Descendre", levels: everyLevel,
			run: func(b *browser) (screen, tea.Cmd) { return b.move(+1) }},
		action{keys: []string{"pgup"}, displayKeys: "Page ↑", description: "Monter d'une page", levels: everyLevel,
			run: func(b *browser) (screen, tea.Cmd) { return b.move(-b.pageSize()) }},
		action{keys: []string{"pgdown"}, displayKeys: "Page ↓", description: "Descendre d'une page", levels: everyLevel,
			run: func(b *browser) (screen, tea.Cmd) { return b.move(+b.pageSize()) }},
		action{keys: []string{"home", "g"}, displayKeys: "Début g", description: "Aller au début", levels: everyLevel,
			run: func(b *browser) (screen, tea.Cmd) { return b.moveToStart() }},
		action{keys: []string{"end", "G"}, displayKeys: "Fin G", description: "Aller à la fin", levels: everyLevel,
			run: func(b *browser) (screen, tea.Cmd) { return b.moveToEnd() }},

		action{keys: []string{"enter", "right", "l"}, displayKeys: "Entrée", description: "Ouvrir le carnet ou lire la note", hint: "ouvrir", levels: bothLists,
			run: (*browser).open},
		action{keys: []string{"esc", "left", "h"}, displayKeys: "Échap", description: "Revenir en arrière", hint: "retour", levels: insideNotebook,
			run: (*browser).goBack},

		action{keys: []string{"n"}, displayKeys: "n", description: "Créer un carnet", hint: "nouveau", levels: notebooksOnly,
			run: (*browser).askNewNotebook},
		action{keys: []string{"n"}, displayKeys: "n", description: "Créer une note", hint: "nouvelle", levels: notesOnly,
			run: (*browser).askNewNote},
		action{keys: []string{"e"}, displayKeys: "e", description: "Modifier la note", hint: "modifier", levels: insideNotebook,
			run: (*browser).edit},
		action{keys: []string{"E"}, displayKeys: "E", description: "Modifier dans l'éditeur externe", levels: insideNotebook,
			run: (*browser).editExternally},
		action{keys: []string{"r"}, displayKeys: "r", description: "Renommer", levels: everyLevel,
			run: (*browser).askRename},
		action{keys: []string{"p"}, displayKeys: "p", description: "Changer la priorité", levels: insideNotebook,
			run: (*browser).changePriority},
		action{keys: []string{"s"}, displayKeys: "s", description: "Changer de tri", levels: bothLists,
			run: (*browser).changeOrder},
		action{keys: []string{"d", "delete"}, displayKeys: "d", description: "Supprimer, après confirmation", levels: everyLevel,
			run: (*browser).askDelete},

		action{keys: []string{"P"}, displayKeys: "P", description: "Changer de phrase de passe", levels: notebooksOnly,
			run: (*browser).changePassphrase},
		action{keys: []string{"?"}, displayKeys: "?", description: "Afficher cette aide", hint: "aide", levels: everyLevel,
			run: (*browser).showHelp},
		action{keys: []string{"q"}, displayKeys: "q", description: "Quitter", hint: "quitter", levels: notebooksOnly,
			run: (*browser).quit},
		action{keys: []string{"q"}, displayKeys: "q", description: "Quitter", levels: insideNotebook,
			run: (*browser).quit},
	)
	return registry
}
