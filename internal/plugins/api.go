package plugins

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"

	"notes-tui/internal/core"
)

const (
	maximumCommandCount      = 50
	maximumFormatCount       = 10
	maximumHandlerCount      = 50
	maximumCommandLength     = 40
	maximumDescriptionLength = 200
	maximumMessageLength     = 500
	maximumKeyLength         = 200
	maximumValueLength       = 1 << 20

	// Les dates données aux plugins se trient comme des textes.
	dayFormat  = "2006-01-02"
	timeFormat = "2006-01-02 15:04"
)

// programmingInterface est la table « notes », la seule chose qu'un plugin
// reçoit de l'application.
type programmingInterface struct {
	host   *Host
	target *plugin
}

// interfaceFunction est une fonction de « notes » et les moments où un plugin
// peut l'appeler.
type interfaceFunction struct {
	name   string
	phases phase
	run    lua.LGFunction
}

func (api *programmingInterface) functions() []interfaceFunction {
	return []interfaceFunction{
		{"register_command", phaseLoad, api.registerCommand},
		{"register_format", phaseLoad, api.registerFormat},
		{"on", phaseLoad, api.registerHandler},

		{"notebooks", everyPhase, api.listNotebooks},
		{"list", everyPhase, api.listNotes},
		{"read", everyPhase, api.readNote},
		{"today", everyPhase, api.today},
		{"get_data", everyPhase, api.getData},

		{"set_data", phaseLoad | phaseCommand | phaseEvent, api.setData},
		{"message", phaseLoad | phaseCommand | phaseEvent, api.showMessage},

		{"current", phaseCommand, api.currentPlace},
		{"create", phaseCommand, api.createNote},
		{"save", phaseCommand, api.saveNote},
		{"set_priority", phaseCommand, api.setPriority},
		{"open", phaseCommand, api.openNote},
	}
}

func (api *programmingInterface) install(state *lua.LState) {
	table := state.NewTable()
	for _, function := range api.functions() {
		table.RawSetString(function.name, state.NewFunction(api.guard(function)))
	}
	state.SetGlobal("notes", table)
}

// guard vérifie, avant chaque fonction, que l'appel n'est pas interrompu et
// que la fonction est permise à ce moment. Le contexte lu est celui de l'état
// Lua : un appel abandonné s'arrête donc ici, sans toucher à la base.
func (api *programmingInterface) guard(function interfaceFunction) lua.LGFunction {
	return func(state *lua.LState) int {
		raise(state, state.Context().Err())
		if api.target.current.phase&function.phases == 0 {
			state.RaiseError("notes.%s n'est pas permise ici", function.name)
		}
		return function.run(state)
	}
}

// --- Déclarations, au démarrage seulement ---

func (api *programmingInterface) registerCommand(state *lua.LState) int {
	options := state.CheckTable(1)
	declared := command{
		name:        checkLabel(state, options, "name", maximumCommandLength),
		description: checkLabel(state, options, "description", maximumDescriptionLength),
		run:         checkFunctionField(state, options, "run"),
	}
	if _, exists := api.target.findCommand(declared.name); exists {
		state.RaiseError("la commande « %s » est déclarée deux fois", declared.name)
	}
	checkCount(state, len(api.target.commands), maximumCommandCount, "commandes")
	api.target.commands = append(api.target.commands, declared)
	return 0
}

func (api *programmingInterface) registerFormat(state *lua.LState) int {
	options := state.CheckTable(1)
	checkCount(state, len(api.target.formats), maximumFormatCount, "formats")
	api.target.formats = append(api.target.formats, &pluginFormat{
		host:      api.host,
		target:    api.target,
		name:      checkTextField(state, options, "name"),
		extension: checkTextField(state, options, "extension"),
		render:    checkFunctionField(state, options, "render"),
	})
	return 0
}

func (api *programmingInterface) registerHandler(state *lua.LState) int {
	kind := core.EventKind(state.CheckString(1))
	handler := state.CheckFunction(2)
	if !knownEvents[kind] {
		state.ArgError(1, fmt.Sprintf("l'événement %q n'existe pas", string(kind)))
	}
	checkCount(state, len(api.target.handlers[kind]), maximumHandlerCount, "réactions")
	api.target.handlers[kind] = append(api.target.handlers[kind], handler)
	return 0
}

// --- Lecture ---

func (api *programmingInterface) listNotebooks(state *lua.LState) int {
	notebooks, err := api.host.library.Notebooks(state.Context(), core.SortByTitle)
	raise(state, err)
	list := state.NewTable()
	for _, notebook := range notebooks {
		item := state.NewTable()
		item.RawSetString("id", lua.LNumber(notebook.ID))
		item.RawSetString("name", lua.LString(notebook.Name))
		item.RawSetString("note_count", lua.LNumber(notebook.NoteCount))
		list.Append(item)
	}
	state.Push(list)
	return 1
}

func (api *programmingInterface) listNotes(state *lua.LState) int {
	query := core.NoteQuery{NotebookID: core.NotebookID(state.CheckInt64(1)), Order: core.SortByDate}
	summaries, err := api.host.library.Notes(state.Context(), query)
	raise(state, err)
	list := state.NewTable()
	for _, summary := range summaries {
		list.Append(summaryTable(state, summary))
	}
	state.Push(list)
	return 1
}

// readNote renvoie nil si la note n'existe plus.
func (api *programmingInterface) readNote(state *lua.LState) int {
	note, err := api.host.library.Note(state.Context(), core.NoteID(state.CheckInt64(1)))
	if errors.Is(err, core.ErrNotFound) {
		state.Push(lua.LNil)
		return 1
	}
	raise(state, err)
	state.Push(noteTable(state, note))
	return 1
}

func (api *programmingInterface) currentPlace(state *lua.LState) int {
	table := state.NewTable()
	setIdentifier(table, "notebook_id", int64(api.target.current.place.NotebookID))
	setIdentifier(table, "note_id", int64(api.target.current.place.NoteID))
	state.Push(table)
	return 1
}

func (api *programmingInterface) today(state *lua.LState) int {
	state.Push(lua.LString(api.host.now().Format(dayFormat)))
	return 1
}

// --- Changements, dans une commande seulement ---

func (api *programmingInterface) createNote(state *lua.LState) int {
	notebookID := core.NotebookID(state.CheckInt64(1))
	title := state.CheckString(2)
	body := state.OptString(3, "")
	id, err := api.host.library.CreateNote(state.Context(), notebookID, title)
	raise(state, err)
	if body != "" {
		raise(state, api.host.library.SaveNote(state.Context(), id, title, body))
	}
	state.Push(lua.LNumber(id))
	return 1
}

func (api *programmingInterface) saveNote(state *lua.LState) int {
	id := core.NoteID(state.CheckInt64(1))
	raise(state, api.host.library.SaveNote(state.Context(), id, state.CheckString(2), state.CheckString(3)))
	return 0
}

func (api *programmingInterface) setPriority(state *lua.LState) int {
	note, err := api.host.library.Note(state.Context(), core.NoteID(state.CheckInt64(1)))
	raise(state, err)
	raise(state, api.host.library.SetNotePriority(state.Context(), note.NoteSummary, core.Priority(state.CheckInt(2))))
	return 0
}

// --- Écran ---

// openNote demande à l'écran d'ouvrir une note, une fois la commande finie.
func (api *programmingInterface) openNote(state *lua.LState) int {
	id := core.NoteID(state.CheckInt64(1))
	_, err := api.host.library.Note(state.Context(), id)
	raise(state, err)
	api.target.current.outcome.OpenNote = id
	return 0
}

// showMessage montre un message à la fin d'une commande, ou dès que possible
// si le plugin s'exécute de lui-même.
func (api *programmingInterface) showMessage(state *lua.LState) int {
	text := strings.Join(strings.Fields(state.CheckString(1)), " ")
	if utf8.RuneCountInString(text) > maximumMessageLength {
		text = string([]rune(text)[:maximumMessageLength])
	}
	if api.target.current.phase == phaseCommand {
		api.target.current.outcome.Message = text
		return 0
	}
	api.host.notify(api.target.info.Name + " : " + text)
	return 0
}

// --- Données du plugin ---

func (api *programmingInterface) getData(state *lua.LState) int {
	value, exists, err := api.host.library.PluginData(state.Context(), api.target.info.Name, checkKey(state))
	raise(state, err)
	if !exists {
		state.Push(lua.LNil)
		return 1
	}
	state.Push(lua.LString(value))
	return 1
}

// setData conserve un texte ou un nombre. nil efface la valeur.
func (api *programmingInterface) setData(state *lua.LState) int {
	key := checkKey(state)
	if state.Get(2) == lua.LNil {
		raise(state, api.host.library.DeletePluginData(state.Context(), api.target.info.Name, key))
		return 0
	}
	value := state.CheckString(2)
	if len(value) > maximumValueLength {
		state.ArgError(2, "valeur trop longue : 1 Mio au plus")
	}
	raise(state, api.host.library.SetPluginData(state.Context(), api.target.info.Name, key, value))
	return 0
}

func checkKey(state *lua.LState) string {
	key := state.CheckString(1)
	if key == "" || len(key) > maximumKeyLength {
		state.ArgError(1, fmt.Sprintf("la clé doit avoir de 1 à %d octets", maximumKeyLength))
	}
	return key
}

// --- Conversions et contrôles ---

func summaryTable(state *lua.LState, summary core.NoteSummary) *lua.LTable {
	table := state.NewTable()
	table.RawSetString("id", lua.LNumber(summary.ID))
	table.RawSetString("notebook_id", lua.LNumber(summary.NotebookID))
	table.RawSetString("title", lua.LString(summary.Title))
	table.RawSetString("priority", lua.LNumber(summary.Priority))
	table.RawSetString("created_at", lua.LString(formatTime(summary.CreatedAt)))
	table.RawSetString("updated_at", lua.LString(formatTime(summary.UpdatedAt)))
	return table
}

func noteTable(state *lua.LState, note core.Note) *lua.LTable {
	table := summaryTable(state, note.NoteSummary)
	table.RawSetString("body", lua.LString(note.Body))
	return table
}

func formatTime(moment time.Time) string {
	return moment.Local().Format(timeFormat)
}

// setIdentifier laisse le champ absent si l'identifiant est nul.
func setIdentifier(table *lua.LTable, field string, id int64) {
	if id != 0 {
		table.RawSetString(field, lua.LNumber(id))
	}
}

func checkCount(state *lua.LState, count, maximum int, label string) {
	if count >= maximum {
		state.RaiseError("trop de %s : %d au plus", label, maximum)
	}
}

func checkTextField(state *lua.LState, options *lua.LTable, field string) string {
	value, isText := options.RawGetString(field).(lua.LString)
	if !isText {
		state.RaiseError("le champ « %s » doit être un texte", field)
	}
	return string(value)
}

func checkFunctionField(state *lua.LState, options *lua.LTable, field string) *lua.LFunction {
	function, isFunction := options.RawGetString(field).(*lua.LFunction)
	if !isFunction {
		state.RaiseError("le champ « %s » doit être une fonction", field)
	}
	return function
}

// checkLabel lit un texte court, sur une seule ligne, destiné à une liste.
func checkLabel(state *lua.LState, options *lua.LTable, field string, maximumLength int) string {
	label := strings.TrimSpace(checkTextField(state, options, field))
	isValid := label != "" && utf8.ValidString(label) &&
		utf8.RuneCountInString(label) <= maximumLength && !strings.ContainsFunc(label, unicode.IsControl)
	if !isValid {
		state.RaiseError("le champ « %s » doit tenir sur une ligne de %d caractères au plus", field, maximumLength)
	}
	return label
}

func pluginDirectory(info core.PluginInfo) string {
	return filepath.Dir(info.Path)
}
