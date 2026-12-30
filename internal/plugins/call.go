package plugins

import (
	"context"
	"errors"
	"fmt"
	"runtime/metrics"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const (
	// defaultCallTimeout borne chaque appel à un plugin.
	defaultCallTimeout = 2 * time.Second
	// gracePeriod est le temps laissé à un appel interrompu pour s'arrêter.
	gracePeriod = 500 * time.Millisecond
	// maximumMemoryGrowth borne la mémoire que l'application peut prendre
	// pendant un appel. gopher-lua ne sait pas compter celle d'un seul état.
	maximumMemoryGrowth = 256 << 20
	memoryCheckInterval = 5 * time.Millisecond
)

var (
	errTooSlow       = errors.New("arrêté, car trop lent")
	errTooMuchMemory = errors.New("arrêté, car il utilise trop de mémoire")
	errUnresponsive  = errors.New("ne répond plus")
	errNotRunning    = errors.New("ce plugin n'est pas actif")
)

// isFatal reconnaît les erreurs après lesquelles un plugin ne doit plus être
// appelé.
func isFatal(err error) bool {
	return errors.Is(err, errTooMuchMemory) || errors.Is(err, errUnresponsive)
}

// job est un travail confié à un plugin. Il s'exécute dans son état Lua.
type job func(state *lua.LState) (lua.LValue, error)

// callFunction prépare l'appel d'une fonction du plugin. L'argument est
// construit dans l'état Lua lui-même.
func callFunction(function *lua.LFunction, argument func(*lua.LState) lua.LValue) job {
	return func(state *lua.LState) (lua.LValue, error) {
		state.Push(function)
		argumentCount := 0
		if argument != nil {
			state.Push(argument(state))
			argumentCount = 1
		}
		if err := state.PCall(argumentCount, 1, nil); err != nil {
			return nil, err
		}
		result := state.Get(-1)
		state.Pop(1)
		return result, nil
	}
}

// acquire attend son tour : un seul plugin s'exécute à la fois. Un état Lua
// n'est donc jamais partagé, et la mémoire mesurée est la sienne.
// En cas d'erreur, le tour n'est pas pris.
func (host *Host) acquire(ctx context.Context) error {
	select {
	case host.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	if ctx.Err() != nil { // Les deux cas étaient possibles.
		host.release()
		return ctx.Err()
	}
	return nil
}

func (host *Host) release() { <-host.turn }

type callResult struct {
	value lua.LValue
	err   error
}

// call exécute un travail en limitant sa durée et sa mémoire. L'appelant a
// obtenu son tour avec acquire. Aucune erreur ni panique n'en sort autrement
// que par le résultat.
func (host *Host) call(parent context.Context, target *plugin, current *execution, work job) (lua.LValue, error) {
	if target.state == nil {
		return nil, errNotRunning
	}
	timed, cancelTimer := context.WithTimeout(parent, host.callTimeout)
	defer cancelTimer()
	ctx, cancel := context.WithCancelCause(timed)
	defer cancel(nil)
	stopFollowingHost := context.AfterFunc(host.ctx, func() { cancel(context.Canceled) })
	defer stopFollowingHost()
	go watchMemory(ctx, cancel)

	target.current = current
	state := target.state
	state.SetContext(ctx)
	finished := make(chan callResult, 1)
	go func() {
		finished <- runProtected(state, work)
	}()

	result, isFinished := waitForResult(ctx, finished)
	if !isFinished {
		return nil, errUnresponsive
	}
	if ctx.Err() != nil && result.err != nil {
		return nil, interruptionError(ctx)
	}
	return result.value, describeLuaError(result.err)
}

// waitForResult laisse un court délai à un appel interrompu. Au-delà, sa
// goroutine est abandonnée avec son état Lua, qui ne servira plus.
func waitForResult(ctx context.Context, finished <-chan callResult) (callResult, bool) {
	select {
	case result := <-finished:
		return result, true
	case <-ctx.Done():
	}
	select {
	case result := <-finished:
		return result, true
	case <-time.After(gracePeriod):
		return callResult{}, false
	}
}

func runProtected(state *lua.LState, work job) (result callResult) {
	defer func() {
		if problem := recover(); problem != nil {
			result = callResult{err: fmt.Errorf("erreur interne : %v", problem)}
		}
	}()
	value, err := work(state)
	return callResult{value: value, err: err}
}

// watchMemory interrompt un appel qui prend trop de mémoire. C'est une
// surveillance, pas une barrière : une allocation énorme et unique peut
// passer entre deux mesures.
func watchMemory(ctx context.Context, cancel context.CancelCauseFunc) {
	sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(sample)
	limit := sample[0].Value.Uint64() + maximumMemoryGrowth

	ticker := time.NewTicker(memoryCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			metrics.Read(sample)
			if sample[0].Value.Uint64() > limit {
				cancel(errTooMuchMemory)
				return
			}
		}
	}
}

func interruptionError(ctx context.Context) error {
	cause := context.Cause(ctx)
	if errors.Is(cause, context.DeadlineExceeded) {
		return errTooSlow
	}
	return cause
}

// describeLuaError garde le message et sa ligne, sans la pile d'appels.
func describeLuaError(err error) error {
	var luaError *lua.ApiError
	if !errors.As(err, &luaError) {
		return err
	}
	message := "erreur sans message"
	if luaError.Object != nil {
		message = luaError.Object.String()
	}
	firstLine, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	return errors.New(firstLine)
}
