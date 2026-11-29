package ea

import (
	"maps"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// condFrame is one open #ifdef block: enabled says whether the current branch
// emits, taken whether an earlier branch already did.
type condFrame struct {
	enabled bool
	taken   bool
}

// directive handles one preprocessor line.
func (p *preprocessor) directive(line string, pos Pos) error {
	body := strings.TrimSpace(line[1:])
	head, rest := splitHead(body)
	switch strings.ToLower(head) {
	case "ifdef", "ifndef":
		defined := p.defined(strings.TrimSpace(rest))
		if strings.EqualFold(head, "ifndef") {
			defined = !defined
		}
		p.cond = append(p.cond, condFrame{
			enabled: defined && !p.skipping(),
			taken:   defined,
		})
		return nil
	case "else":
		// The tree carries guards that close early and then continue with an
		// #else, which the pinned preprocessor accepts; keep the branch open.
		if len(p.cond) == 0 {
			return nil
		}
		frame := &p.cond[len(p.cond)-1]
		frame.enabled = !frame.taken && !p.skippingAbove()
		frame.taken = true
		return nil
	case "endif":
		if len(p.cond) == 0 {
			return nil
		}
		p.cond = p.cond[:len(p.cond)-1]
		return nil
	}
	if p.skipping() {
		return nil
	}
	switch strings.ToLower(head) {
	case "define":
		return p.define(rest, pos)
	case "undef":
		name := strings.ToLower(strings.TrimSpace(rest))
		delete(p.macros, name)
		if _, ok := p.values[name]; ok {
			next := cloneValues(p.values)
			delete(next, name)
			p.publish(next)
		}
		return nil
	case "include":
		name, err := p.quotedArgument(rest, pos)
		if err != nil {
			return err
		}
		if libraryInclude(name) {
			// The pinned install path read these files from the assembler's own
			// directory. This package carries their macros, so the include is
			// already satisfied.
			return nil
		}
		resolved, err := p.resolve(pos, name)
		if err != nil {
			return err
		}
		return p.readFile(resolved, len(p.stack))
	case "incbin":
		name, err := p.quotedArgument(rest, pos)
		if err != nil {
			return err
		}
		resolved, err := p.resolve(pos, name)
		if err != nil {
			return err
		}
		p.out = append(p.out, p.instr(instr{
			op: "INCBIN",
			args: []string{
				resolved,
			},
			pos: pos,
		}))
		return nil
	}
	// An unimplemented preprocessor directive stops the source rather than
	// silently changing what it assembles.
	return fault.New(
		ErrUnsupported,
		"ea.directive",
		fault.Context{
			Path:  pos.File,
			Field: "#" + head,
		},
		nil,
	)
}

// quotedArgument reads a "name" or bare name argument.
func (p *preprocessor) quotedArgument(rest string, pos Pos) (string, error) {
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "\"") {
		closing := strings.IndexByte(rest[1:], '"')
		if closing < 0 {
			return "", p.directiveError(pos, "unterminated file name")
		}
		return rest[1 : 1+closing], nil
	}
	if rest == "" {
		return "", p.directiveError(pos, "missing file name")
	}
	return strings.Fields(rest)[0], nil
}

// define records one #define. A quoted body holds statements; any other body is
// replacement text an expression resolves.
func (p *preprocessor) define(rest string, pos Pos) error {
	head, body := splitDefine(rest)
	if head == "" {
		return p.directiveError(pos, "#define without a name")
	}
	name := head
	var params []string
	if open := strings.IndexByte(head, '('); open >= 0 {
		if !strings.HasSuffix(head, ")") {
			return p.directiveError(pos, "unterminated parameter list")
		}
		name = head[:open]
		params = append(params, splitArgs(head[open+1:len(head)-1])...)
	}
	if !isIdentifier(name) {
		return p.directiveError(pos, "bad macro name "+name)
	}
	body = strings.TrimSpace(body)
	definition := macro{
		params: params,
		body:   body,
	}
	if strings.HasPrefix(body, "\"") {
		closing := strings.LastIndexByte(body, '"')
		if closing <= 0 {
			return p.directiveError(pos, "unterminated macro body")
		}
		if trailing := strings.TrimSpace(body[closing+1:]); trailing != "" {
			return p.directiveError(pos, "trailing text after macro body")
		}
		definition.body = body[1:closing]
		definition.quoted = true
	}
	key := strings.ToLower(name)
	p.macros[key] = definition
	next := cloneValues(p.values)
	if definition.quoted {
		delete(next, key)
	} else {
		next[key] = definition.body
	}
	p.publish(next)
	return nil
}

// splitDefine splits a #define into its name with parameters and its body. The
// parameters stay with the name, unlike a statement head, so a definition such
// as "row(a, b) ..." keeps them.
func splitDefine(text string) (string, string) {
	text = strings.TrimSpace(text)
	depth := 0
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '(':
			depth++
		case ')':
			depth--
		case ' ', '\t':
			if depth == 0 {
				return text[:index], strings.TrimSpace(text[index:])
			}
		}
	}
	return text, ""
}

// publish makes next the macro table in force and keeps it for later lookups.
func (p *preprocessor) publish(next map[string]string) {
	p.values = next
	p.history = append(p.history, next)
}

func cloneValues(values map[string]string) map[string]string {
	cloned := make(map[string]string, len(values)+1)
	maps.Copy(cloned, values)
	return cloned
}

// defined reports whether a macro is in force.
func (p *preprocessor) defined(name string) bool {
	key := strings.ToLower(name)
	if _, ok := p.macros[key]; ok {
		return true
	}
	_, ok := p.values[key]
	return ok
}

// skipping reports whether any open block suppresses output.
func (p *preprocessor) skipping() bool {
	for _, frame := range p.cond {
		if !frame.enabled {
			return true
		}
	}
	return false
}

// skippingAbove reports whether an enclosing block suppresses output.
func (p *preprocessor) skippingAbove() bool {
	parents := p.cond[:len(p.cond)-1]
	for _, frame := range parents {
		if !frame.enabled {
			return true
		}
	}
	return false
}

// libraryIncludes names the Event Assembler extension files this package stands
// in for. Nothing in the tree carries them, and a definition that includes one
// expects the macros the prelude provides.
var libraryIncludes = []string{
	"eastdlib.event",
	"extensions/hack installation.txt",
}

// libraryInclude reports whether name is one of those files.
func libraryInclude(name string) bool {
	normalized := strings.ToLower(
		strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"),
	)
	normalized = strings.TrimPrefix(normalized, "./")
	for _, known := range libraryIncludes {
		if normalized == known || strings.HasSuffix(normalized, "/"+known) {
			return true
		}
	}
	return false
}

func (p *preprocessor) directiveError(pos Pos, detail string) error {
	return fault.New(
		ErrSyntax,
		"ea.directive",
		fault.Context{
			Path:  pos.File,
			Field: detail,
		},
		nil,
	)
}
