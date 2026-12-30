package plugins

import (
	"context"
	"fmt"

	lua "github.com/yuin/gopher-lua"

	"notes-tui/internal/core"
)

// pluginFormat est un format d'export déclaré par un plugin.
type pluginFormat struct {
	host         *Host
	target       *plugin
	name         string
	extension    string
	render       *lua.LFunction
	isRegistered bool
}

var _ core.ExportFormat = (*pluginFormat)(nil)

func (format *pluginFormat) Name() string      { return format.name }
func (format *pluginFormat) Extension() string { return format.extension }

// Render demande au plugin le contenu d'un fichier.
func (format *pluginFormat) Render(ctx context.Context, document core.ExportDocument) ([]byte, error) {
	host := format.host
	if !host.begin() {
		return nil, context.Canceled
	}
	defer host.running.Done()
	if err := host.acquire(ctx); err != nil {
		return nil, err
	}
	defer host.release()

	argument := func(state *lua.LState) lua.LValue {
		table := noteTable(state, document.Note)
		table.RawSetString("notebook", lua.LString(document.NotebookName))
		table.RawSetString("has_metadata", lua.LBool(document.HasMetadata))
		return table
	}
	value, err := host.call(ctx, format.target, &execution{phase: phaseRender}, callFunction(format.render, argument))
	if err != nil {
		host.stopAfterFatal(format.target, err)
		return nil, fmt.Errorf("%s : %w", format.target.info.Name, err)
	}
	content, isText := value.(lua.LString)
	if !isText {
		return nil, fmt.Errorf("%s : le format %s doit renvoyer un texte", format.target.info.Name, format.name)
	}
	return []byte(content), nil
}

// registerFormats propose les formats du plugin à l'export, qui vérifie leur
// nom et leur extension.
func (host *Host) registerFormats(target *plugin) error {
	for _, format := range target.formats {
		if err := host.formats.Register(format); err != nil {
			return err
		}
		format.isRegistered = true
	}
	return nil
}
