package plugins

import (
	"context"
	"strings"
	"testing"
	"time"

	lua "github.com/yuin/gopher-lua"
)

func runInSandbox(t *testing.T, timeout time.Duration, source string) error {
	t.Helper()
	state := newSandbox()
	defer state.Close()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	state.SetContext(ctx)
	return state.DoString(source)
}

// Chaque ligne doit être vraie dans l'état isolé.
func TestSandboxOffersNoWayOut(t *testing.T) {
	for _, expression := range []string{
		"io == nil", "os == nil", "debug == nil", "package == nil", "coroutine == nil", "channel == nil",
		"load == nil", "loadstring == nil", "loadfile == nil", "dofile == nil", "require == nil", "module == nil",
		"collectgarbage == nil", "print == nil", "newproxy == nil", "getfenv == nil", "setfenv == nil", "_printregs == nil",
		"_G.io == nil and _G.os == nil",
		"getmetatable('') == 'protégée'",
		"not pcall(setmetatable, '', {})",
		"not pcall(setmetatable, 1, {})",
		"not pcall(setmetatable, function() end, {})",
		"not pcall(string.dump, function() end)",
		"('abc'):upper() == 'ABC'",
		"setmetatable({}, {__index = {a = 1}}).a == 1",
	} {
		if err := runInSandbox(t, time.Second, "assert("+expression+")"); err != nil {
			t.Errorf("%s : %v", expression, strings.SplitN(err.Error(), "\n", 2)[0])
		}
	}
}

// Rien de tout cela ne doit durer, ni remplir la mémoire.
func TestSandboxStopsRunawayCode(t *testing.T) {
	for name, source := range map[string]string{
		"boucle":             "while true do end",
		"boucle protégée":    "while true do pcall(function() while true do end end) end",
		"motif explosif":     "('a'):rep(150):find('.-.-.-.-.-.-x')",
		"tri sans fin":       "local t = {} for i = 1, 5000 do t[i] = i end while true do table.sort(t, function(a, b) return a > b end) end",
		"récursion":          "local function f() return 1 + f() end f()",
		"rep":                "('x'):rep(1e9)",
		"rep répété":         "('x'):rep(1e6):rep(1e6)",
		"format":             "string.format('%999999999d', 1)",
		"concat":             "local t = {} for i = 1, 100 do t[i] = ('x'):rep(1e6) end table.concat(t)",
		"gsub":               "('x'):rep(1e5):gsub('x', ('y'):rep(1e5))",
		"concat en registre": "local t = {} for i = 1, 1e6 do t[i] = i end return unpack(t)",
	} {
		start := time.Now()
		if err := runInSandbox(t, 200*time.Millisecond, source); err == nil {
			t.Errorf("%s : aucune erreur", name)
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("%s : arrêté après %v", name, elapsed)
		}
	}
}

// Les résultats attendus sont ceux de Lua 5.1.
func TestPatternsFollowLua(t *testing.T) {
	for _, expression := range []string{
		`("bonjour monde"):find("monde") == 9`,
		`select(2, ("bonjour monde"):find("monde")) == 13`,
		`("a.b"):find(".", 1, true) == 2`,
		`("abc"):find("b", -2) == 2`,
		`("abc"):find("z") == nil`,
		`("abc"):find("") == 1`,
		`("clé = valeur"):match("^(.-)%s*=%s*(.*)$") == "clé"`,
		`select(2, ("k = v"):match("^(%w+)%s*=%s*(%w+)$")) == "v"`,
		`("abc"):match("()b") == 2`,
		`("f(a(b)c)d"):match("%b()") == "(a(b)c)"`,
		`("THE (quick) fox"):find("%f[%a]%a+%f[%A]", 5) == 6`,
		`("aa bb"):match("(%a)%1") == "a"`,
		`("x]y"):match("[]]") == "]"`,
		`("a-b"):match("[a%-]+") == "a-"`,
		`("2026-12-30"):match("^%d%d%d%d%-%d%d%-%d%d$") ~= nil`,
		`("été"):gsub("[^%w%s]", "") == "t"`,
		`("a&b&c"):gsub("&", "&amp;") == "a&amp;b&amp;c"`,
		`select(2, ("a&b&c"):gsub("&", "+", 1)) == 1`,
		`("abc"):gsub("", "-") == "-a-b-c-"`,
		`("abc"):gsub("%w", "%0%0") == "aabbcc"`,
		`("hello world"):gsub("(%w+) (%w+)", "%2 %1") == "world hello"`,
		`("$a $b"):gsub("%$(%w+)", {a = "1"}) == "1 $b"`,
		`("abc"):gsub("%w", function(c) if c == "b" then return "B" end end) == "aBc"`,
		`("aaa"):gsub("^a", "b") == "baa"`,
		`not pcall(string.find, "a", "[a")`,
		`not pcall(string.find, "a", "%")`,
		`not pcall(string.find, "a", "(a")`,
		`not pcall(string.find, "a", "%1")`,
		`not pcall(string.gsub, "a", "a", "%2")`,
		`table.concat({1, "b", 3}, ", ") == "1, b, 3"`,
		`table.concat({}) == ""`,
		`(function() local n = 0 for w in ("un  deux trois"):gmatch("%S+") do n = n + 1 end return n end)() == 3`,
		// La variable locale contourne un défaut de gopher-lua, qui compile mal
		// « for … in (a .. b):gmatch(…) ».
		`(function() local s, n = ("x"):rep(5000) .. " a", 0 for w in s:gmatch("%S+") do n = n + 1 end return n end)() == 2`,
		`(function() local n = 0 for _ in ("abc"):gmatch("") do n = n + 1 end return n end)() == 4`,
	} {
		if err := runInSandbox(t, time.Second, "assert("+expression+")"); err != nil {
			t.Errorf("%s : %v", expression, strings.SplitN(err.Error(), "\n", 2)[0])
		}
	}
}

func BenchmarkCountWords(b *testing.B) {
	state := newSandbox()
	defer state.Close()
	state.SetContext(context.Background())
	state.SetGlobal("corps", lua.LString(strings.Repeat("quelques mots de texte pour remplir la note\n", 30)))
	function, err := state.LoadString(`local n = 0 for i = 1, 1000 do for _ in corps:gmatch("%S+") do n = n + 1 end end`)
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		state.Push(function)
		state.Call(0, 0)
	}
}
