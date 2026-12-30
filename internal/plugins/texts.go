package plugins

import (
	"regexp"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// maximumTextLength borne les textes que fabriquent les fonctions qui
// peuvent en produire d'immenses en un seul appel.
const maximumTextLength = 16 << 20

// unreasonableWidth reconnaît « %500d ». Lua 5.1 refuse aussi plus de deux
// chiffres.
var unreasonableWidth = regexp.MustCompile(`%[-+ #0]*(\d{3,}|\d*\.\d{3,}|\d*\*)`)

// replaceTextFunctions remplace les fonctions de gopher-lua qui ignorent la
// limite de temps, ou qui allouent sans limite.
func replaceTextFunctions(state *lua.LState) {
	texts := state.GetGlobal("string").(*lua.LTable)
	originalFormat := texts.RawGetString("format").(*lua.LFunction).GFunction
	for name, function := range map[string]lua.LGFunction{
		"find":   func(state *lua.LState) int { return findText(state, true) },
		"match":  func(state *lua.LState) int { return findText(state, false) },
		"gmatch": iterateMatches,
		"gfind":  iterateMatches,
		"gsub":   replaceMatches,
		"rep":    repeatText,
		"format": func(state *lua.LState) int {
			if unreasonableWidth.MatchString(state.CheckString(1)) {
				state.RaiseError("largeur trop grande dans string.format")
			}
			return originalFormat(state)
		},
	} {
		texts.RawSetString(name, state.NewFunction(function))
	}
	tables := state.GetGlobal("table").(*lua.LTable)
	tables.RawSetString("concat", state.NewFunction(concatenateTable))
}

func checkTextLength(state *lua.LState, length int) {
	if length > maximumTextLength {
		state.RaiseError("texte trop long : %d Mio au plus", maximumTextLength>>20)
	}
}

func repeatText(state *lua.LState) int {
	text := state.CheckString(1)
	count := max(0, state.CheckInt(2))
	if len(text) > 0 && count > maximumTextLength/len(text) {
		checkTextLength(state, maximumTextLength+1)
	}
	state.Push(lua.LString(strings.Repeat(text, count)))
	return 1
}

func concatenateTable(state *lua.LState) int {
	table := state.CheckTable(1)
	separator := state.OptString(2, "")
	first := state.OptInt(3, 1)
	last := state.OptInt(4, table.Len())
	var joined strings.Builder
	for index := first; index <= last; index++ {
		value := table.RawGetInt(index)
		if !lua.LVCanConvToString(value) {
			state.RaiseError("valeur de type %s à la place %d dans table.concat", value.Type().String(), index)
		}
		joined.WriteString(lua.LVAsString(value))
		if index < last {
			joined.WriteString(separator)
		}
		checkTextLength(state, joined.Len())
	}
	state.Push(lua.LString(joined.String()))
	return 1
}

// startPosition convertit une position de Lua, qui compte à partir de 1 et
// accepte les valeurs négatives.
func startPosition(position, length int) int {
	if position < 0 {
		position = length + position + 1
	}
	return min(max(position-1, 0), length)
}

// findText réunit string.find, qui renvoie aussi les positions, et string.match.
func findText(state *lua.LState, returnsPositions bool) int {
	source := state.CheckString(1)
	pattern := state.CheckString(2)
	from := startPosition(state.OptInt(3, 1), len(source))
	isPlain := returnsPositions && state.ToBool(4)
	if isPlain {
		offset := strings.Index(source[from:], pattern)
		if offset < 0 {
			state.Push(lua.LNil)
			return 1
		}
		state.Push(lua.LNumber(from + offset + 1))
		state.Push(lua.LNumber(from + offset + len(pattern)))
		return 2
	}
	matcher := newPatternMatcher(state.Context(), source, pattern)
	start, end, found, err := matcher.find(from)
	raise(state, err)
	if !found {
		state.Push(lua.LNil)
		return 1
	}
	if returnsPositions {
		state.Push(lua.LNumber(start + 1))
		state.Push(lua.LNumber(end))
		return 2 + pushCaptures(state, matcher, nil)
	}
	whole := source[start:end]
	return pushCaptures(state, matcher, &whole)
}

// pushCaptures empile les captures. Sans capture, elle empile whole s'il est
// fourni.
func pushCaptures(state *lua.LState, matcher *patternMatcher, whole *string) int {
	if len(matcher.captures) == 0 {
		if whole == nil {
			return 0
		}
		state.Push(lua.LString(*whole))
		return 1
	}
	for index := range matcher.captures {
		state.Push(captureValue(state, matcher, index))
	}
	return len(matcher.captures)
}

func captureValue(state *lua.LState, matcher *patternMatcher, index int) lua.LValue {
	found := matcher.captures[index]
	switch found.length {
	case capturePosition:
		return lua.LNumber(found.start + 1)
	case captureUnfinished:
		state.RaiseError("capture non terminée dans le motif")
	}
	return lua.LString(matcher.source[found.start : found.start+found.length])
}

func iterateMatches(state *lua.LState) int {
	source := state.CheckString(1)
	pattern := state.CheckString(2)
	position := 0
	state.Push(state.NewFunction(func(state *lua.LState) int {
		if position > len(source) {
			state.Push(lua.LNil)
			return 1
		}
		matcher := newPatternMatcher(state.Context(), source, pattern)
		start, end, found, err := matcher.find(position)
		raise(state, err)
		if !found {
			position = len(source) + 1
			state.Push(lua.LNil)
			return 1
		}
		position = end
		if end == start { // Une correspondance vide doit quand même avancer.
			position++
		}
		whole := source[start:end]
		return pushCaptures(state, matcher, &whole)
	}))
	return 1
}

func replaceMatches(state *lua.LState) int {
	source := state.CheckString(1)
	pattern := state.CheckString(2)
	state.CheckTypes(3, lua.LTString, lua.LTNumber, lua.LTTable, lua.LTFunction)
	replacement := state.Get(3)
	limit := state.OptInt(4, len(source)+1)

	matcher := newPatternMatcher(state.Context(), source, pattern)
	var result strings.Builder
	position, count := 0, 0
	for count < limit {
		start, end, found, err := matcher.find(position)
		raise(state, err)
		if !found {
			break
		}
		count++
		result.WriteString(source[position:start])
		result.WriteString(replacementFor(state, matcher, replacement, source[start:end]))
		position = end
		if end == start {
			if start < len(source) {
				result.WriteByte(source[start])
			}
			position++
		}
		checkTextLength(state, result.Len())
		isAnchored := strings.HasPrefix(pattern, "^")
		if isAnchored || position > len(source) {
			break
		}
	}
	if position < len(source) {
		result.WriteString(source[position:])
	}
	state.Push(lua.LString(result.String()))
	state.Push(lua.LNumber(count))
	return 2
}

// replacementFor renvoie le texte de remplacement. Une table ou une fonction
// qui répond nil ou false laisse le texte tel quel.
func replacementFor(state *lua.LState, matcher *patternMatcher, replacement lua.LValue, whole string) string {
	var value lua.LValue
	switch replacement := replacement.(type) {
	case *lua.LTable:
		pushCaptures(state, matcher, &whole)
		key := state.Get(-max(1, len(matcher.captures)))
		value = state.GetTable(replacement, key)
		state.Pop(max(1, len(matcher.captures)))
	case *lua.LFunction:
		state.Push(replacement)
		argumentCount := pushCaptures(state, matcher, &whole)
		state.Call(argumentCount, 1)
		value = state.Get(-1)
		state.Pop(1)
	default:
		return expandReplacement(state, matcher, lua.LVAsString(replacement), whole)
	}
	if lua.LVIsFalse(value) {
		return whole
	}
	if !lua.LVCanConvToString(value) {
		state.RaiseError("remplacement de type %s", value.Type().String())
	}
	return lua.LVAsString(value)
}

// expandReplacement remplace %0 à %9 par la correspondance et ses captures.
func expandReplacement(state *lua.LState, matcher *patternMatcher, template, whole string) string {
	if strings.IndexByte(template, patternEscape) < 0 {
		return template
	}
	var expanded strings.Builder
	for index := 0; index < len(template); index++ {
		if template[index] != patternEscape || index+1 == len(template) {
			expanded.WriteByte(template[index])
			continue
		}
		index++
		digit := template[index]
		switch {
		case digit < '0' || digit > '9':
			expanded.WriteByte(digit)
		case digit == '0' || (digit == '1' && len(matcher.captures) == 0):
			expanded.WriteString(whole)
		case int(digit-'1') < len(matcher.captures):
			expanded.WriteString(lua.LVAsString(captureValue(state, matcher, int(digit-'1'))))
		default:
			raise(state, errCaptureInvalid)
		}
	}
	return expanded.String()
}

// raise transforme une erreur Go en erreur Lua.
func raise(state *lua.LState, err error) {
	if err != nil {
		state.RaiseError("%s", err.Error())
	}
}
