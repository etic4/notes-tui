package plugins

import (
	"errors"

	lua "github.com/yuin/gopher-lua"

	"notes-tui/internal/core"
)

// eventCapacity borne les événements en attente d'un plugin lent.
const eventCapacity = 100

// knownEvents sont les événements qu'un plugin peut suivre.
var knownEvents = map[core.EventKind]bool{
	core.EventNotebookCreated: true,
	core.EventNotebookRenamed: true,
	core.EventNotebookDeleted: true,
	core.EventNoteCreated:     true,
	core.EventNoteUpdated:     true,
	core.EventNoteDeleted:     true,
	core.EventNotesExported:   true,
}

// hearEvents suit les événements, à partir du premier plugin qui en a besoin.
func (host *Host) hearEvents() {
	host.mutex.Lock()
	defer host.mutex.Unlock()
	if host.isHearingEvents || host.isStopped {
		return
	}
	host.isHearingEvents = true
	host.library.Events.Subscribe(host.enqueue)
	host.running.Add(1)
	go func() {
		defer host.running.Done()
		host.deliverEvents()
	}()
}

// enqueue est appelée pendant un enregistrement : elle n'attend jamais. Ce
// qu'un plugin a changé n'est pas annoncé aux plugins.
func (host *Host) enqueue(event core.Event) {
	if event.FromPlugin {
		return
	}
	select {
	case host.events <- event:
	default:
		host.notify("Plugins trop lents : un événement est perdu")
	}
}

func (host *Host) deliverEvents() {
	for {
		select {
		case <-host.ctx.Done():
			return
		case event := <-host.events:
			host.mutex.Lock()
			targets := host.plugins
			host.mutex.Unlock()
			for _, target := range targets {
				host.deliver(target, event)
			}
		}
	}
}

// deliver appelle les réactions d'un plugin à un événement.
func (host *Host) deliver(target *plugin, event core.Event) {
	if err := host.acquire(host.ctx); err != nil {
		return
	}
	defer host.release()
	for _, handler := range target.handlers[event.Kind] {
		_, err := host.call(host.ctx, target, &execution{phase: phaseEvent}, callFunction(handler, eventTable(event)))
		if err == nil {
			continue
		}
		if host.ctx.Err() != nil {
			return
		}
		host.notify(target.info.Name + " : " + err.Error())
		// Une réaction trop lente recommencerait à chaque enregistrement.
		if errors.Is(err, errTooSlow) || isFatal(err) {
			host.deactivate(target, core.PluginFailed, err.Error())
			return
		}
	}
}

func eventTable(event core.Event) func(*lua.LState) lua.LValue {
	return func(state *lua.LState) lua.LValue {
		table := state.NewTable()
		table.RawSetString("kind", lua.LString(event.Kind))
		setIdentifier(table, "notebook_id", int64(event.NotebookID))
		setIdentifier(table, "note_id", int64(event.NoteID))
		if event.Kind == core.EventNotesExported {
			table.RawSetString("directory", lua.LString(event.Directory))
			table.RawSetString("file_count", lua.LNumber(event.FileCount))
		}
		return table
	}
}
