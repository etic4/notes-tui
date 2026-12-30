package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// level indique où l'on se trouve : dans la liste des carnets, dans les notes
// d'un carnet, dans la lecture d'une note, dans une recherche ou parmi les
// plugins.
type level int

const (
	levelNotebooks level = iota
	levelNotes
	levelReader
	levelSearch
	levelPlugins
)

// everyLevel réunit les écrans du navigateur. Pendant une recherche, les
// lettres servent à écrire : elle a ses propres touches.
var everyLevel = []level{levelNotebooks, levelNotes, levelReader}

// action relie des touches à un effet. L'aide et la dernière ligne de
// l'écran sont tirées de cette description : elles sont toujours à jour.
type action struct {
	keys        []string // Noms donnés par Bubble Tea.
	displayKeys string   // Nom montré à l'utilisateur.
	description string   // Texte de l'aide.
	hint        string   // Texte de la dernière ligne. Vide : non montrée.
	// selectionHint remplace hint quand des éléments sont sélectionnés.
	selectionHint string
	levels        []level
	// Une seule de ces fonctions est définie, selon l'écran.
	run          func(*browser) (screen, tea.Cmd)
	runInSearch  func(*searchScreen) (screen, tea.Cmd)
	runInPlugins func(*pluginScreen) (screen, tea.Cmd)
}

// actionRegistry contient toutes les actions disponibles. Les commandes des
// plugins n'y sont pas : elles n'ont aucune touche, et se lancent depuis leur
// propre liste.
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

// selectionHints renvoie les touches à rappeler pendant une sélection.
func (registry *actionRegistry) selectionHints(current level) []hint {
	var hints []hint
	for _, candidate := range registry.actions {
		if candidate.selectionHint != "" && slices.Contains(candidate.levels, current) {
			hints = append(hints, hint{key: candidate.displayKeys, label: candidate.selectionHint})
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
		action{keys: []string{"esc", "left", "h"}, displayKeys: "Échap", description: "Vider la sélection, ou revenir en arrière", hint: "retour", selectionHint: "vider la sélection", levels: insideNotebook,
			run: (*browser).goBack},

		action{keys: []string{"esc"}, displayKeys: "Échap", description: "Vider la sélection", selectionHint: "vider la sélection", levels: notebooksOnly,
			run: (*browser).unmarkAll},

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
		action{keys: []string{"space"}, displayKeys: "Espace", description: "Sélectionner pour l'export", selectionHint: "sélectionner", levels: bothLists,
			run: (*browser).toggleMark},
		action{keys: []string{"x"}, displayKeys: "x", description: "Exporter la sélection, sinon le carnet courant", hint: "exporter", selectionHint: "exporter", levels: notebooksOnly,
			run: (*browser).askExport},
		action{keys: []string{"x"}, displayKeys: "x", description: "Exporter la sélection, sinon la note courante", selectionHint: "exporter", levels: notesOnly,
			run: (*browser).askExport},
		action{keys: []string{"x"}, displayKeys: "x", description: "Exporter la note", hint: "exporter", levels: []level{levelReader},
			run: (*browser).askExport},
		action{keys: []string{"/"}, displayKeys: "/", description: "Chercher", hint: "chercher", levels: everyLevel,
			run: (*browser).search},
		action{keys: []string{":"}, displayKeys: ":", description: "Commandes et réglages des plugins", levels: everyLevel,
			run: (*browser).showPlugins},
		action{keys: []string{"?", "f1"}, displayKeys: "? F1", description: "Afficher cette aide", hint: "aide", levels: everyLevel,
			run: (*browser).showHelp},
		action{keys: []string{"q"}, displayKeys: "q", description: "Quitter", hint: "quitter", levels: notebooksOnly,
			run: (*browser).quit},
		action{keys: []string{"q"}, displayKeys: "q", description: "Quitter", levels: insideNotebook,
			run: (*browser).quit},
	)
	registry.register(searchActions()...)
	registry.register(pluginActions()...)
	return registry
}

// searchActions décrit les touches d'une recherche.
func searchActions() []action {
	searchOnly := []level{levelSearch}
	return []action{
		{keys: []string{"up"}, displayKeys: "↑", description: "Résultat précédent", levels: searchOnly,
			runInSearch: func(s *searchScreen) (screen, tea.Cmd) { return s.move(-1) }},
		{keys: []string{"down"}, displayKeys: "↓", description: "Résultat suivant", levels: searchOnly,
			runInSearch: func(s *searchScreen) (screen, tea.Cmd) { return s.move(+1) }},
		{keys: []string{"pgup"}, displayKeys: "Page ↑", description: "Monter d'une page", levels: searchOnly,
			runInSearch: func(s *searchScreen) (screen, tea.Cmd) { return s.move(-s.pageSize()) }},
		{keys: []string{"pgdown"}, displayKeys: "Page ↓", description: "Descendre d'une page", levels: searchOnly,
			runInSearch: func(s *searchScreen) (screen, tea.Cmd) { return s.move(+s.pageSize()) }},
		{keys: []string{"enter"}, displayKeys: "Entrée", description: "Lire la note", hint: "lire", levels: searchOnly,
			runInSearch: (*searchScreen).read},
		{keys: []string{"tab"}, displayKeys: "Tab", description: "Ce carnet ou tous les carnets", hint: "carnets", levels: searchOnly,
			runInSearch: (*searchScreen).changeScope},
		{keys: []string{"ctrl+t"}, displayKeys: "Ctrl+T", description: "Recherche floue, exacte ou exacte stricte", hint: "mode", levels: searchOnly,
			runInSearch: (*searchScreen).changeMode},
		{keys: []string{"f1"}, displayKeys: "F1", description: "Afficher cette aide", hint: "aide", levels: searchOnly,
			runInSearch: (*searchScreen).showHelp},
		{keys: []string{"esc"}, displayKeys: "Échap", description: "Quitter la recherche", hint: "retour", levels: searchOnly,
			runInSearch: (*searchScreen).goBack},
	}
}

// pluginActions décrit les touches de la liste des plugins.
func pluginActions() []action {
	pluginsOnly := []level{levelPlugins}
	return []action{
		{keys: []string{"up"}, displayKeys: "↑", description: "Ligne précédente", levels: pluginsOnly,
			runInPlugins: func(p *pluginScreen) (screen, tea.Cmd) { return p.move(-1) }},
		{keys: []string{"down"}, displayKeys: "↓", description: "Ligne suivante", levels: pluginsOnly,
			runInPlugins: func(p *pluginScreen) (screen, tea.Cmd) { return p.move(+1) }},
		{keys: []string{"pgup"}, displayKeys: "Page ↑", description: "Monter d'une page", levels: pluginsOnly,
			runInPlugins: func(p *pluginScreen) (screen, tea.Cmd) { return p.move(-p.pageSize()) }},
		{keys: []string{"pgdown"}, displayKeys: "Page ↓", description: "Descendre d'une page", levels: pluginsOnly,
			runInPlugins: func(p *pluginScreen) (screen, tea.Cmd) { return p.move(+p.pageSize()) }},
		{keys: []string{"enter"}, displayKeys: "Entrée", description: "Lancer la commande, autoriser ou désactiver le plugin", hint: "choisir", levels: pluginsOnly,
			runInPlugins: (*pluginScreen).choose},
		{keys: []string{"tab"}, displayKeys: "Tab", description: "Passer des commandes aux plugins", hint: "commandes / plugins", levels: pluginsOnly,
			runInPlugins: (*pluginScreen).changeList},
		{keys: []string{"f1"}, displayKeys: "F1", description: "Afficher cette aide", hint: "aide", levels: pluginsOnly,
			runInPlugins: (*pluginScreen).showHelp},
		{keys: []string{"esc"}, displayKeys: "Échap", description: "Interrompre la commande, ou revenir en arrière", hint: "retour", levels: pluginsOnly,
			runInPlugins: (*pluginScreen).goBack},
	}
}
