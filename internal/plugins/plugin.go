package plugins

import (
	lua "github.com/yuin/gopher-lua"

	"notes-tui/internal/core"
)

// plugin est un plugin trouvé sur le disque, exécuté ou non.
type plugin struct {
	// info est protégée par le verrou de l'hôte.
	info   core.PluginInfo
	source []byte // Les octets dont l'empreinte a été calculée.

	// Ce qui suit n'existe que si le plugin est actif, et n'est utilisé que
	// par l'appel en cours : l'hôte n'en permet qu'un à la fois.
	state   *lua.LState
	current *execution

	// Ce que le plugin a déclaré en démarrant. Rien ne change ensuite.
	commands []command
	handlers map[core.EventKind][]*lua.LFunction
	formats  []*pluginFormat
}

type command struct {
	name        string
	description string
	run         *lua.LFunction
}

func (target *plugin) findCommand(name string) (command, bool) {
	for _, candidate := range target.commands {
		if candidate.name == name {
			return candidate, true
		}
	}
	return command{}, false
}

// forget retire tout ce que le plugin a déclaré.
func (target *plugin) forget() {
	target.state = nil
	target.current = nil
	target.commands = nil
	target.handlers = nil
	target.formats = nil
}

// phase dit pourquoi un plugin s'exécute. Chaque fonction de « notes » n'est
// permise que dans certaines phases.
type phase int

const (
	phaseLoad phase = 1 << iota
	phaseCommand
	phaseEvent
	phaseRender
)

const everyPhase = phaseLoad | phaseCommand | phaseEvent | phaseRender

// execution est le contexte d'un appel.
type execution struct {
	phase   phase
	place   core.PluginPlace
	outcome core.PluginOutcome
}
