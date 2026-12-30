package plugins

import (
	lua "github.com/yuin/gopher-lua"
)

const (
	// maximumCallDepth borne les appels imbriqués.
	maximumCallDepth = 200
	// Le registre contient les variables locales et les arguments.
	initialRegistrySize = 1024
	maximumRegistrySize = 128 * 1024
	registryGrowth      = 4096
)

// maximumArrayLength borne la partie d'une table rangée en tableau. Sans elle,
// « t[60000000] = 1 » réserverait un gigaoctet en une seule instruction.
const maximumArrayLength = 1 << 20

func init() {
	lua.MaxArrayIndex = maximumArrayLength
}

// removedFunctions liste ce que la bibliothèque de base ne doit pas offrir :
// charger du code, écrire dans le terminal, lire les fichiers, ou agir sur le
// reste de l'application.
var removedFunctions = []string{
	"load", "loadstring", "loadfile", "dofile", "require", "module",
	"collectgarbage", "print", "_printregs", "newproxy", "getfenv", "setfenv",
}

// newSandbox prépare un état Lua qui ne peut que calculer. io, os, debug,
// package, channel et coroutine ne sont jamais ouverts.
func newSandbox() *lua.LState {
	state := lua.NewState(lua.Options{
		SkipOpenLibs:     true,
		CallStackSize:    maximumCallDepth,
		RegistrySize:     initialRegistrySize,
		RegistryMaxSize:  maximumRegistrySize,
		RegistryGrowStep: registryGrowth,
	})
	for name, open := range map[string]lua.LGFunction{
		lua.BaseLibName:   lua.OpenBase,
		lua.TabLibName:    lua.OpenTable,
		lua.StringLibName: lua.OpenString,
		lua.MathLibName:   lua.OpenMath,
	} {
		state.Push(state.NewFunction(open))
		state.Push(lua.LString(name))
		state.Call(1, 0)
	}
	for _, name := range removedFunctions {
		state.SetGlobal(name, lua.LNil)
	}
	replaceTextFunctions(state)
	protectMetatables(state)
	return state
}

// protectMetatables empêche de modifier la métatable commune à tous les
// textes, et d'en donner une aux nombres ou aux fonctions.
func protectMetatables(state *lua.LState) {
	forTexts := state.NewTable()
	forTexts.RawSetString("__index", state.GetGlobal("string"))
	forTexts.RawSetString("__metatable", lua.LString("protégée"))
	state.SetMetatable(lua.LString(""), forTexts)

	original := state.GetGlobal("setmetatable").(*lua.LFunction).GFunction
	state.SetGlobal("setmetatable", state.NewFunction(func(state *lua.LState) int {
		state.CheckTable(1)
		return original(state)
	}))
}
