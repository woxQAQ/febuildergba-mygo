package ea

import (
	"strconv"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// maxMacroDepth bounds value-macro expansion so a cyclic definition fails
// instead of recursing.
const maxMacroDepth = 32

// scope resolves names while one statement is evaluated: labels first, then the
// macros in force. Labels are case sensitive, as the assembler treats them;
// macro names are not, matching how the tree spells one macro both ways.
type scope struct {
	labels map[string]int
	values map[string]string
	// offset answers the assembler's CURRENTOFFSET at the statement in hand.
	offset int
	// lenient resolves unknown names to zero, which is how the assembler
	// counts how many values a statement carries before any label is placed.
	lenient bool
}

func (s scope) lookupDepth(name string, depth int) (int64, bool, error) {
	if strings.EqualFold(name, "CURRENTOFFSET") {
		return int64(s.offset), true, nil
	}
	if value, ok := s.labels[name]; ok {
		return int64(value), true, nil
	}
	text, ok := s.values[strings.ToLower(name)]
	if !ok {
		return 0, false, nil
	}
	if depth >= maxMacroDepth {
		return 0, false, fault.New(
			ErrSyntax,
			"ea.macro_depth",
			fault.Context{
				Field: name,
			},
			nil,
		)
	}
	value, err := s.expand(text, depth+1)
	if err != nil {
		return 0, false, err
	}
	return value, true, nil
}

// expand evaluates a macro replacement text in the same scope.
func (s scope) expand(text string, depth int) (int64, error) {
	evaluator := &evaluator{
		input: text,
		scope: s,
		depth: depth,
	}
	return evaluator.whole()
}

// eval evaluates one expression, ignoring surrounding space.
func eval(text string, s scope) (int64, error) {
	evaluator := &evaluator{
		input: text,
		scope: s,
	}
	return evaluator.whole()
}

// term is one value a statement carries, kept with its source text so the
// assembler can evaluate it once every label is placed.
type term struct {
	text  string
	value int64
}

// terms parses everything the input carries: one expression, then the next.
// Directives such as BYTE take a list of them, while ORG takes the whole text.
func (e *evaluator) terms() ([]term, error) {
	var terms []term
	for {
		if err := e.skipSpace(); err != nil {
			return nil, err
		}
		if e.pos >= len(e.input) {
			return terms, nil
		}
		start := e.pos
		value, err := e.parse(0)
		if err != nil {
			return nil, err
		}
		if e.pos == start {
			return nil, e.syntaxError("missing operand")
		}
		terms = append(
			terms,
			term{
				text:  strings.TrimSpace(e.input[start:e.pos]),
				value: value,
			},
		)
	}
}

// whole parses the input to its end.
func (e *evaluator) whole() (int64, error) {
	value, err := e.parse(0)
	if err != nil {
		return 0, err
	}
	if err = e.skipSpace(); err != nil {
		return 0, err
	}
	if e.pos != len(e.input) {
		return 0, e.syntaxError("unexpected " + e.input[e.pos:])
	}
	return value, nil
}

// evaluator is one recursive-descent pass over an expression.
type evaluator struct {
	input string
	pos   int
	scope scope
	depth int
}

// operator ranks, lowest binding first.
var binaryRanks = [][]string{
	{"|"},
	{"^"},
	{"&"},
	{"<<", ">>"},
	{"+", "-"},
	{"*", "/", "%"},
}

func (e *evaluator) parse(rank int) (int64, error) {
	if rank == len(binaryRanks) {
		return e.unary()
	}
	left, err := e.parse(rank + 1)
	if err != nil {
		return 0, err
	}
	for {
		if err = e.skipSpace(); err != nil {
			return 0, err
		}
		operator, ok := e.matchOperator(binaryRanks[rank])
		if !ok {
			return left, nil
		}
		right, err := e.parse(rank + 1)
		if err != nil {
			return 0, err
		}
		if left, err = apply(operator, left, right); err != nil {
			return 0, e.syntaxError(err.Error())
		}
	}
}

func apply(operator string, left, right int64) (int64, error) {
	switch operator {
	case "|":
		return left | right, nil
	case "^":
		return left ^ right, nil
	case "&":
		return left & right, nil
	case "<<":
		if right < 0 || right > 63 {
			return 0, errShift
		}
		return left << uint(right), nil
	case ">>":
		if right < 0 || right > 63 {
			return 0, errShift
		}
		return left >> uint(right), nil
	case "+":
		return left + right, nil
	case "-":
		return left - right, nil
	case "*":
		return left * right, nil
	case "/":
		if right == 0 {
			return 0, errDivideByZero
		}
		return left / right, nil
	case "%":
		if right == 0 {
			return 0, errDivideByZero
		}
		return left % right, nil
	}
	return 0, errOperator
}

type exprError string

func (e exprError) Error() string {
	return string(e)
}

const (
	errShift        = exprError("shift out of range")
	errDivideByZero = exprError("division by zero")
	errOperator     = exprError("unknown operator")
)

func (e *evaluator) unary() (int64, error) {
	if err := e.skipSpace(); err != nil {
		return 0, err
	}
	if e.pos < len(e.input) {
		switch e.input[e.pos] {
		case '-':
			e.pos++
			value, err := e.unary()
			return -value, err
		case '+':
			e.pos++
			return e.unary()
		case '~':
			e.pos++
			value, err := e.unary()
			return ^value, err
		case '!':
			e.pos++
			value, err := e.unary()
			if err != nil {
				return 0, err
			}
			if value == 0 {
				return 1, nil
			}
			return 0, nil
		}
	}
	return e.atom()
}

func (e *evaluator) atom() (int64, error) {
	if err := e.skipSpace(); err != nil {
		return 0, err
	}
	if e.pos >= len(e.input) {
		return 0, e.syntaxError("missing operand")
	}
	switch e.input[e.pos] {
	case '(':
		e.pos++
		value, err := e.parse(0)
		if err != nil {
			return 0, err
		}
		if err = e.skipSpace(); err != nil {
			return 0, err
		}
		if e.pos >= len(e.input) || e.input[e.pos] != ')' {
			return 0, e.syntaxError("missing )")
		}
		e.pos++
		return value, nil
	case '\'':
		return e.character()
	}
	if value, ok := e.number(); ok {
		return value, nil
	}
	name := e.identifier()
	if name == "" {
		return 0, e.syntaxError("unexpected " + e.input[e.pos:])
	}
	value, found, err := e.scope.lookupDepth(name, e.depth)
	if err != nil {
		return 0, err
	}
	if !found {
		if e.scope.lenient {
			return 0, nil
		}
		return 0, e.syntaxError("unknown symbol " + name)
	}
	return value, nil
}

// character reads a quoted character literal such as 'A'.
func (e *evaluator) character() (int64, error) {
	closing := strings.IndexByte(e.input[e.pos+1:], '\'')
	if closing < 0 {
		return 0, e.syntaxError("missing '")
	}
	text := e.input[e.pos+1 : e.pos+1+closing]
	runes := []rune(text)
	if len(runes) != 1 {
		return 0, e.syntaxError("character literal " + e.input[e.pos:])
	}
	e.pos += closing + 2
	return int64(runes[0]), nil
}

func (e *evaluator) number() (int64, bool) {
	rest := e.input[e.pos:]
	base, digits := 10, ""
	switch {
	case strings.HasPrefix(rest, "0x"), strings.HasPrefix(rest, "0X"):
		base, digits = 16, rest[2:]
	case strings.HasPrefix(rest, "0b"), strings.HasPrefix(rest, "0B"):
		base, digits = 2, rest[2:]
	case strings.HasPrefix(rest, "$"):
		base, digits = 16, rest[1:]
	}
	if base != 10 {
		length := digitRun(digits, base)
		if length == 0 {
			return 0, false
		}
		if value, err := strconv.ParseInt(
			digits[:length],
			base,
			64,
		); err == nil {
			e.pos += len(rest) - len(digits) + length
			return value, true
		}
	}
	length := digitRun(rest, 10)
	if length == 0 {
		return 0, false
	}
	value, err := strconv.ParseInt(rest[:length], 10, 64)
	if err != nil {
		return 0, false
	}
	e.pos += length
	return value, true
}

func digitRun(text string, base int) int {
	for index, r := range text {
		if !isDigit(r, base) {
			return index
		}
	}
	return len(text)
}

func isDigit(r rune, base int) bool {
	switch base {
	case 2:
		return r == '0' || r == '1'
	case 16:
		return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') ||
			(r >= 'A' && r <= 'F')
	}
	return r >= '0' && r <= '9'
}

func (e *evaluator) identifier() string {
	start := e.pos
	for e.pos < len(e.input) {
		char := e.input[e.pos]
		if char == '_' || char >= 'a' && char <= 'z' ||
			char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' ||
			char == '.' || char == '{' || char == '}' {
			e.pos++
			continue
		}
		break
	}
	return e.input[start:e.pos]
}

func (e *evaluator) matchOperator(operators []string) (string, bool) {
	for _, operator := range operators {
		if strings.HasPrefix(e.input[e.pos:], operator) {
			e.pos += len(operator)
			return operator, true
		}
	}
	return "", false
}

func (e *evaluator) skipSpace() error {
	for e.pos < len(e.input) {
		switch e.input[e.pos] {
		case ' ', '\t', '\r', '\n':
			e.pos++
		default:
			return nil
		}
	}
	return nil
}

func (e *evaluator) syntaxError(detail string) error {
	return fault.New(
		ErrSyntax,
		"ea.expression",
		fault.Context{
			Field: e.input,
		},
		exprError(detail),
	)
}
