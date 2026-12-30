package plugins

import (
	"context"
	"errors"
)

// gopher-lua a sa propre recherche de motifs, mais elle ne consulte jamais le
// contexte : un motif comme « .-.-.-.-x » sur 150 lettres la bloque pendant
// des heures. Celle-ci suit l'algorithme de Lua 5.1 et s'arrête à temps.

const (
	maximumCaptures = 32
	// maximumDepth borne la récursion. Elle dépend de la longueur du motif,
	// pas de celle du texte.
	maximumDepth = 200
	// stepsBetweenChecks espace les contrôles du contexte.
	stepsBetweenChecks = 4096
	patternEscape      = '%'
)

// Longueurs spéciales d'une capture.
const (
	captureUnfinished = -1
	capturePosition   = -2
)

var (
	errPatternTooComplex = errors.New("motif trop complexe")
	errPatternMalformed  = errors.New("motif mal formé")
	errCaptureInvalid    = errors.New("capture non valable dans le motif")
)

// capture est un morceau du texte mis de côté par des parenthèses.
type capture struct {
	start  int
	length int
}

// patternMatcher cherche un motif dans un texte. Une erreur, y compris un
// contexte annulé, est gardée dans err et arrête la recherche.
type patternMatcher struct {
	ctx      context.Context
	source   string
	pattern  string
	captures []capture
	depth    int
	steps    int
	err      error
}

func newPatternMatcher(ctx context.Context, source, pattern string) *patternMatcher {
	return &patternMatcher{ctx: ctx, source: source, pattern: pattern}
}

// noMatch est renvoyé à la place d'une position.
const noMatch = -1

// find cherche la première correspondance à partir d'une position.
func (matcher *patternMatcher) find(from int) (start, end int, found bool, err error) {
	patternStart := 0
	isAnchored := matcher.pattern != "" && matcher.pattern[0] == '^'
	if isAnchored {
		patternStart = 1
	}
	for start = from; start <= len(matcher.source); start++ {
		matcher.captures = matcher.captures[:0]
		end = matcher.match(start, patternStart)
		if matcher.err != nil {
			return 0, 0, false, matcher.err
		}
		if end != noMatch {
			return start, end, true, nil
		}
		if isAnchored {
			break
		}
	}
	return 0, 0, false, nil
}

func (matcher *patternMatcher) fail(err error) int {
	if matcher.err == nil {
		matcher.err = err
	}
	return noMatch
}

// countStep renvoie faux quand il faut s'arrêter.
func (matcher *patternMatcher) countStep() bool {
	matcher.steps++
	if matcher.steps%stepsBetweenChecks == 0 && matcher.ctx.Err() != nil {
		matcher.fail(matcher.ctx.Err())
	}
	return matcher.err == nil
}

// match compare le texte au motif, à partir des positions s et p. Elle
// renvoie la fin de la correspondance, ou noMatch.
func (matcher *patternMatcher) match(s, p int) int {
	matcher.depth++
	defer func() { matcher.depth-- }()
	if matcher.depth > maximumDepth {
		return matcher.fail(errPatternTooComplex)
	}
	for p < len(matcher.pattern) {
		if !matcher.countStep() {
			return noMatch
		}
		switch matcher.pattern[p] {
		case '(':
			if p+1 < len(matcher.pattern) && matcher.pattern[p+1] == ')' {
				return matcher.startCapture(s, p+2, capturePosition)
			}
			return matcher.startCapture(s, p+1, captureUnfinished)
		case ')':
			return matcher.endCapture(s, p+1)
		case '$':
			if p+1 == len(matcher.pattern) {
				if s == len(matcher.source) {
					return s
				}
				return noMatch
			}
		case patternEscape:
			if p+1 < len(matcher.pattern) {
				next := matcher.pattern[p+1]
				switch {
				case next == 'b':
					if s = matcher.matchBalance(s, p+2); s == noMatch {
						return noMatch
					}
					p += 4
					continue
				case next == 'f':
					end, matches := matcher.matchFrontier(s, p+2)
					if !matches {
						return noMatch
					}
					p = end
					continue
				case next >= '0' && next <= '9':
					if s = matcher.matchCapture(s, next); s == noMatch {
						return noMatch
					}
					p += 2
					continue
				}
			}
		}

		itemEnd := matcher.classEnd(p)
		if itemEnd == noMatch {
			return noMatch
		}
		suffix := byte(0)
		if itemEnd < len(matcher.pattern) {
			suffix = matcher.pattern[itemEnd]
		}
		switch suffix {
		case '?':
			if matcher.matchesSingle(s, p, itemEnd) {
				if end := matcher.match(s+1, itemEnd+1); end != noMatch || matcher.err != nil {
					return end
				}
			}
			p = itemEnd + 1
		case '*':
			return matcher.expandMost(s, p, itemEnd)
		case '+':
			if !matcher.matchesSingle(s, p, itemEnd) {
				return noMatch
			}
			return matcher.expandMost(s+1, p, itemEnd)
		case '-':
			return matcher.expandLeast(s, p, itemEnd)
		default:
			if !matcher.matchesSingle(s, p, itemEnd) {
				return noMatch
			}
			s++
			p = itemEnd
		}
	}
	return s
}

// expandMost prend le plus de caractères possible, puis en rend un à un.
func (matcher *patternMatcher) expandMost(s, p, itemEnd int) int {
	count := 0
	for matcher.matchesSingle(s+count, p, itemEnd) {
		if !matcher.countStep() {
			return noMatch
		}
		count++
	}
	for ; count >= 0; count-- {
		if end := matcher.match(s+count, itemEnd+1); end != noMatch || matcher.err != nil {
			return end
		}
	}
	return noMatch
}

// expandLeast prend le moins de caractères possible, puis en ajoute un à un.
func (matcher *patternMatcher) expandLeast(s, p, itemEnd int) int {
	for {
		if end := matcher.match(s, itemEnd+1); end != noMatch || matcher.err != nil {
			return end
		}
		if !matcher.matchesSingle(s, p, itemEnd) {
			return noMatch
		}
		s++
	}
}

func (matcher *patternMatcher) startCapture(s, p, length int) int {
	if len(matcher.captures) >= maximumCaptures {
		return matcher.fail(errPatternTooComplex)
	}
	level := len(matcher.captures)
	matcher.captures = append(matcher.captures, capture{start: s, length: length})
	end := matcher.match(s, p)
	if end == noMatch {
		matcher.captures = matcher.captures[:level]
	}
	return end
}

func (matcher *patternMatcher) endCapture(s, p int) int {
	level := len(matcher.captures) - 1
	for level >= 0 && matcher.captures[level].length != captureUnfinished {
		level--
	}
	if level < 0 {
		return matcher.fail(errCaptureInvalid)
	}
	matcher.captures[level].length = s - matcher.captures[level].start
	end := matcher.match(s, p)
	if end == noMatch {
		matcher.captures[level].length = captureUnfinished
	}
	return end
}

// matchCapture compare le texte à une capture précédente, comme « %1 ».
func (matcher *patternMatcher) matchCapture(s int, digit byte) int {
	index := int(digit - '1')
	if index < 0 || index >= len(matcher.captures) || matcher.captures[index].length < 0 {
		return matcher.fail(errCaptureInvalid)
	}
	previous := matcher.captures[index]
	text := matcher.source[previous.start : previous.start+previous.length]
	if len(matcher.source)-s < len(text) || matcher.source[s:s+len(text)] != text {
		return noMatch
	}
	return s + len(text)
}

// matchBalance traite « %bxy » : un x, jusqu'au y qui le referme.
func (matcher *patternMatcher) matchBalance(s, p int) int {
	if p+1 >= len(matcher.pattern) {
		return matcher.fail(errPatternMalformed)
	}
	if s >= len(matcher.source) || matcher.source[s] != matcher.pattern[p] {
		return noMatch
	}
	opening, closing := matcher.pattern[p], matcher.pattern[p+1]
	level := 1
	for index := s + 1; index < len(matcher.source); index++ {
		if !matcher.countStep() {
			return noMatch
		}
		switch matcher.source[index] {
		case closing:
			level--
			if level == 0 {
				return index + 1
			}
		case opening:
			level++
		}
	}
	return noMatch
}

// matchFrontier traite « %f[classe] » : la limite entre deux sortes de
// caractères. Elle renvoie la suite du motif.
func (matcher *patternMatcher) matchFrontier(s, p int) (int, bool) {
	if p >= len(matcher.pattern) || matcher.pattern[p] != '[' {
		matcher.fail(errPatternMalformed)
		return 0, false
	}
	end := matcher.classEnd(p)
	if end == noMatch {
		return 0, false
	}
	previous, current := byte(0), byte(0)
	if s > 0 {
		previous = matcher.source[s-1]
	}
	if s < len(matcher.source) {
		current = matcher.source[s]
	}
	isFrontier := !matcher.matchesSet(previous, p, end-1) && matcher.matchesSet(current, p, end-1)
	return end, isFrontier
}

// classEnd renvoie la position qui suit un élément du motif : une lettre,
// une classe comme « %a », ou un ensemble entre crochets.
func (matcher *patternMatcher) classEnd(p int) int {
	first := matcher.pattern[p]
	p++
	switch first {
	case patternEscape:
		if p >= len(matcher.pattern) {
			return matcher.fail(errPatternMalformed)
		}
		return p + 1
	case '[':
		if p < len(matcher.pattern) && matcher.pattern[p] == '^' {
			p++
		}
		// Un « ] » en première place fait partie de l'ensemble.
		for isFirst := true; isFirst || p >= len(matcher.pattern) || matcher.pattern[p] != ']'; isFirst = false {
			if p >= len(matcher.pattern) {
				return matcher.fail(errPatternMalformed)
			}
			if matcher.pattern[p] == patternEscape {
				p++
			}
			p++
		}
		return p + 1
	}
	return p
}

func (matcher *patternMatcher) matchesSingle(s, p, itemEnd int) bool {
	if s >= len(matcher.source) {
		return false
	}
	character := matcher.source[s]
	switch matcher.pattern[p] {
	case '.':
		return true
	case patternEscape:
		return matchesClass(character, matcher.pattern[p+1])
	case '[':
		return matcher.matchesSet(character, p, itemEnd-1)
	default:
		return matcher.pattern[p] == character
	}
}

// matchesSet compare un caractère à un ensemble. p désigne « [ » et
// closing le « ] » final.
func (matcher *patternMatcher) matchesSet(character byte, p, closing int) bool {
	isMember := true
	p++
	if matcher.pattern[p] == '^' {
		isMember = false
		p++
	}
	for p < closing {
		switch {
		case matcher.pattern[p] == patternEscape:
			if matchesClass(character, matcher.pattern[p+1]) {
				return isMember
			}
			p += 2
		case p+2 < closing && matcher.pattern[p+1] == '-':
			if matcher.pattern[p] <= character && character <= matcher.pattern[p+2] {
				return isMember
			}
			p += 3
		default:
			if matcher.pattern[p] == character {
				return isMember
			}
			p++
		}
	}
	return !isMember
}

// matchesClass compare un caractère à une classe. Une majuscule l'inverse.
func matchesClass(character, class byte) bool {
	isLower := 'a' <= character && character <= 'z'
	isUpper := 'A' <= character && character <= 'Z'
	isDigit := '0' <= character && character <= '9'
	isPrintable := '!' <= character && character <= '~'
	isLetter := isLower || isUpper

	var matches bool
	switch class | 0x20 {
	case 'a':
		matches = isLetter
	case 'c':
		matches = character < ' ' || character == 127
	case 'd':
		matches = isDigit
	case 'l':
		matches = isLower
	case 'p':
		matches = isPrintable && !isLetter && !isDigit
	case 's':
		matches = character == ' ' || ('\t' <= character && character <= '\r')
	case 'u':
		matches = isUpper
	case 'w':
		matches = isLetter || isDigit
	case 'x':
		matches = isDigit || ('a' <= character|0x20 && character|0x20 <= 'f')
	case 'z':
		matches = character == 0
	default:
		return class == character // Un signe précédé de % vaut lui-même.
	}
	isInverted := 'A' <= class && class <= 'Z'
	return matches != isInverted
}
