// Package plugins exécute les plugins écrits en Lua. Il ne dépend que du
// cœur : l'écran le connaît sous le nom de core.PluginHost.
//
// Un plugin ne s'exécute qu'avec l'accord de l'utilisateur, dans un état Lua
// qui n'a accès ni aux fichiers, ni au réseau, ni aux autres programmes.
package plugins

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"

	"notes-tui/internal/core"
)

// messageCapacity borne les messages que l'écran n'a pas encore montrés.
const messageCapacity = 20

// Host trouve, autorise et exécute les plugins.
type Host struct {
	location    string
	formats     core.FormatRegistry
	now         func() time.Time
	callTimeout time.Duration

	// ctx est annulé par Stop : il interrompt tout.
	ctx     context.Context
	cancel  context.CancelFunc
	running sync.WaitGroup

	// turn contient un élément tant qu'un plugin s'exécute.
	turn     chan struct{}
	messages chan string
	events   chan core.Event

	mutex           sync.Mutex // Protège ce qui suit.
	isStopped       bool
	library         *core.Library
	plugins         []*plugin
	isHearingEvents bool
}

var _ core.PluginHost = (*Host)(nil)

// NewHost prépare l'hôte sans rien lire ni exécuter.
func NewHost(location string, formats core.FormatRegistry) *Host {
	ctx, cancel := context.WithCancel(context.Background())
	return &Host{
		location:    location,
		formats:     formats,
		now:         time.Now,
		callTimeout: defaultCallTimeout,
		ctx:         ctx,
		cancel:      cancel,
		turn:        make(chan struct{}, 1),
		messages:    make(chan string, messageCapacity),
		events:      make(chan core.Event, eventCapacity),
	}
}

func (host *Host) Location() string        { return host.location }
func (host *Host) Messages() <-chan string { return host.messages }

// Start cherche les plugins et démarre ceux qui sont autorisés. Sans plugin,
// aucun état Lua n'est créé.
func (host *Host) Start(library *core.Library) {
	if !host.begin() {
		return
	}
	defer host.running.Done()

	found, err := discover(host.location)
	if err != nil {
		host.notify(err.Error())
	}
	library = library.ForPlugins()
	var authorized []*plugin
	for _, candidate := range found {
		if candidate.info.Status == core.PluginInvalid {
			continue
		}
		status, err := readConsent(host.ctx, library, candidate.info)
		if err != nil {
			host.notify(candidate.info.Name + " : " + err.Error())
		}
		candidate.info.Status = status
		if status == core.PluginActive {
			authorized = append(authorized, candidate)
		}
	}
	host.mutex.Lock()
	host.library = library
	host.plugins = found
	host.mutex.Unlock()

	for _, candidate := range authorized {
		if err := host.activate(host.ctx, candidate); err != nil && host.ctx.Err() == nil {
			host.notify(candidate.info.Name + " : " + err.Error())
		}
	}
}

// begin inscrit un travail que Stop attendra. Elle refuse après Stop.
func (host *Host) begin() bool {
	host.mutex.Lock()
	defer host.mutex.Unlock()
	if host.isStopped {
		return false
	}
	host.running.Add(1)
	return true
}

// Stop interrompt tout et attend : la base peut ensuite être fermée.
func (host *Host) Stop() {
	host.mutex.Lock()
	host.isStopped = true
	host.mutex.Unlock()
	host.cancel()
	host.running.Wait()
}

// notify transmet un message à l'écran. S'il en a déjà trop, celui-ci est
// perdu : un plugin bavard ne doit bloquer personne.
func (host *Host) notify(text string) {
	select {
	case host.messages <- text:
	default:
	}
}

// Plugins décrit tous les plugins trouvés, par ordre alphabétique.
func (host *Host) Plugins() []core.PluginInfo {
	host.mutex.Lock()
	defer host.mutex.Unlock()
	var infos []core.PluginInfo
	for _, found := range host.plugins {
		infos = append(infos, found.info)
	}
	return infos
}

// Commands renvoie les commandes des plugins actifs.
func (host *Host) Commands() []core.PluginCommand {
	host.mutex.Lock()
	defer host.mutex.Unlock()
	var commands []core.PluginCommand
	for _, active := range host.plugins {
		if active.info.Status != core.PluginActive {
			continue
		}
		for _, item := range active.commands {
			commands = append(commands, core.PluginCommand{
				Plugin: active.info.Name, Name: item.name, Description: item.description,
			})
		}
	}
	return commands
}

func (host *Host) find(name string) (*plugin, error) {
	host.mutex.Lock()
	defer host.mutex.Unlock()
	index := slices.IndexFunc(host.plugins, func(candidate *plugin) bool { return candidate.info.Name == name })
	if index < 0 {
		return nil, core.ErrNotFound
	}
	return host.plugins[index], nil
}

func (host *Host) setStatus(target *plugin, status core.PluginStatus, problem string) {
	host.mutex.Lock()
	defer host.mutex.Unlock()
	target.info.Status = status
	target.info.Error = problem
}

func (host *Host) status(target *plugin) core.PluginStatus {
	host.mutex.Lock()
	defer host.mutex.Unlock()
	return target.info.Status
}

// --- Accord ---

// Authorize retient l'accord de l'utilisateur, puis démarre le plugin.
func (host *Host) Authorize(ctx context.Context, name string) error {
	if !host.begin() {
		return context.Canceled
	}
	defer host.running.Done()
	target, err := host.find(name)
	if err != nil {
		return err
	}
	if status := host.status(target); status == core.PluginInvalid || status == core.PluginActive {
		return fmt.Errorf("%s : %s", name, status.Label())
	}
	// L'utilisateur a pu lire le fichier il y a un instant : l'accord doit
	// porter sur ce qu'il a lu, pas sur une version plus ancienne.
	if err := host.checkUnchanged(target); err != nil {
		return err
	}
	if err := saveAuthorization(ctx, host.library, target.info); err != nil {
		return err
	}
	if err := host.activate(ctx, target); err != nil {
		return fmt.Errorf("%s : %w", name, err)
	}
	return nil
}

// checkUnchanged relit le fichier avant un accord. S'il a changé, la nouvelle
// version est retenue et l'utilisateur doit répondre une seconde fois.
func (host *Host) checkUnchanged(target *plugin) error {
	fresh := inspect(target.info.Name, pluginDirectory(target.info))
	if fresh.info.Status != core.PluginInvalid && bytes.Equal(fresh.source, target.source) {
		return nil
	}
	host.mutex.Lock()
	defer host.mutex.Unlock()
	target.info, target.source = fresh.info, fresh.source
	if fresh.info.Status == core.PluginInvalid {
		return errors.New(fresh.info.Error)
	}
	target.info.Status = core.PluginChanged
	return fmt.Errorf("%s vient d'être modifié : vérifiez-le, puis recommencez", target.info.Name)
}

// Disable arrête un plugin et retient ce choix. Ses données sont gardées.
func (host *Host) Disable(ctx context.Context, name string) error {
	if !host.begin() {
		return context.Canceled
	}
	defer host.running.Done()
	target, err := host.find(name)
	if err != nil {
		return err
	}
	if host.status(target) == core.PluginInvalid {
		return errNotRunning
	}
	if err := host.acquire(ctx); err != nil {
		return err
	}
	defer host.release()
	if err := saveRefusal(ctx, host.library, name); err != nil {
		return err
	}
	host.deactivate(target, core.PluginDisabled, "")
	return nil
}

// --- Démarrage et arrêt d'un plugin ---

// activate exécute main.lua : le plugin y déclare ses commandes, ses
// réactions et ses formats.
func (host *Host) activate(ctx context.Context, target *plugin) error {
	if err := host.acquire(ctx); err != nil {
		host.setStatus(target, core.PluginFailed, "démarrage interrompu")
		return err
	}
	defer host.release()

	target.forget()
	target.state = newSandbox()
	target.handlers = map[core.EventKind][]*lua.LFunction{}
	(&programmingInterface{host: host, target: target}).install(target.state)

	_, err := host.call(ctx, target, &execution{phase: phaseLoad}, func(state *lua.LState) (lua.LValue, error) {
		// Ce sont les octets dont l'empreinte a été vérifiée : le fichier
		// n'est pas relu.
		function, err := state.Load(bytes.NewReader(target.source), mainFileName)
		if err != nil {
			return nil, err
		}
		return callFunction(function, nil)(state)
	})
	if err == nil {
		err = host.registerFormats(target)
	}
	if errors.Is(err, context.Canceled) {
		host.deactivate(target, core.PluginFailed, "démarrage interrompu")
		return err
	}
	if err != nil {
		host.deactivate(target, core.PluginFailed, err.Error())
		return err
	}
	if len(target.handlers) > 0 {
		host.hearEvents()
	}
	host.setStatus(target, core.PluginActive, "")
	return nil
}

// deactivate suppose que l'on a obtenu son tour : le plugin ne s'exécute pas.
func (host *Host) deactivate(target *plugin, status core.PluginStatus, problem string) {
	for _, format := range target.formats {
		if format.isRegistered {
			host.formats.Unregister(format.name)
		}
	}
	host.mutex.Lock()
	defer host.mutex.Unlock()
	target.info.Status = status
	target.info.Error = problem
	target.forget()
}

// stopAfterFatal met hors service un plugin qui ne doit plus être appelé.
func (host *Host) stopAfterFatal(target *plugin, err error) {
	if isFatal(err) {
		host.deactivate(target, core.PluginFailed, err.Error())
	}
}

// --- Commandes ---

// Run exécute une commande et renvoie ce qu'elle demande à l'écran.
func (host *Host) Run(ctx context.Context, requested core.PluginCommand, place core.PluginPlace) (core.PluginOutcome, error) {
	if !host.begin() {
		return core.PluginOutcome{}, context.Canceled
	}
	defer host.running.Done()
	target, err := host.find(requested.Plugin)
	if err != nil {
		return core.PluginOutcome{}, err
	}
	if err := host.acquire(ctx); err != nil {
		return core.PluginOutcome{}, err
	}
	defer host.release()

	found, exists := target.findCommand(requested.Name)
	if !exists {
		return core.PluginOutcome{}, errNotRunning
	}
	current := &execution{phase: phaseCommand, place: place}
	if _, err := host.call(ctx, target, current, callFunction(found.run, nil)); err != nil {
		host.stopAfterFatal(target, err)
		return core.PluginOutcome{}, fmt.Errorf("%s : %w", requested.Plugin, err)
	}
	return current.outcome, nil
}
