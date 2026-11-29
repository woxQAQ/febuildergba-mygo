package ea

import (
	_ "embed"
	"io/fs"
	"path"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// preludeSource carries the extension macros the pinned install path supplied
// around a payload. It is read before the payload so a definition that tests for
// one of them takes the branch the pinned editor takes.
//
//go:embed prelude.event
var preludeSource string

// Assemble compiles one payload. name resolves below dir, and every include or
// #incbin below it resolves against the source that references it.
func Assemble(
	fsys fs.FS,
	dir, name string,
	options Options,
) (*Program, error) {
	prelude := lowerNames(options.prelude())
	p := &preprocessor{
		fsys:   fsys,
		macros: make(map[string]macro),
		values: prelude,
		history: []map[string]string{
			prelude,
		},
	}
	if err := p.readText("ea prelude", preludeSource, 0); err != nil {
		return nil, err
	}
	if err := p.readFile(path.Join(dir, name), 0); err != nil {
		return nil, err
	}
	return assemble(p.out, fsys, p.history, options)
}

// readFile preprocesses one file and everything it includes.
func (p *preprocessor) readFile(name string, depth int) error {
	if depth > maxIncludeDepth {
		return fault.New(
			ErrSyntax,
			"ea.include_depth",
			fault.Context{
				Path: name,
			},
			nil,
		)
	}
	text, err := p.readSource(Pos{
		File: name,
	})
	if err != nil {
		return err
	}
	return p.readText(name, text, depth)
}

// readText preprocesses source text that stands for the named file.
func (p *preprocessor) readText(name, text string, depth int) error {
	if depth > maxIncludeDepth {
		return fault.New(
			ErrSyntax,
			"ea.include_depth",
			fault.Context{
				Path: name,
			},
			nil,
		)
	}
	p.stack = append(p.stack, name)
	defer func() {
		p.stack = p.stack[:len(p.stack)-1]
	}()
	if err := p.lines(text, Pos{
		File: name,
	}); err != nil {
		return fault.Wrap(
			err,
			"ea.read_file",
			fault.Context{
				Path: name,
			},
		)
	}
	return nil
}

// lines processes one file body, keeping block-comment state across lines.
func (p *preprocessor) lines(text string, pos Pos) error {
	inBlock := false
	for raw := range strings.SplitSeq(text, "\n") {
		pos.Line++
		line, block := stripComments(raw, inBlock)
		inBlock = block
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if line[0] == '#' {
			if err := p.directive(line, pos); err != nil {
				return err
			}
			continue
		}
		if p.skipping() {
			continue
		}
		if err := p.statements(line, pos, 0); err != nil {
			return err
		}
	}
	return nil
}

// stripComments removes line and block comments, honoring quoted text.
func stripComments(line string, inBlock bool) (string, bool) {
	var out strings.Builder
	inString := false
	for index := 0; index < len(line); index++ {
		if inBlock {
			if strings.HasPrefix(line[index:], "*/") {
				inBlock = false
				index++
			}
			continue
		}
		if inString {
			out.WriteByte(line[index])
			if line[index] == '"' {
				inString = false
			}
			continue
		}
		switch {
		case strings.HasPrefix(line[index:], "//"):
			return out.String(), false
		case line[index] == '@':
			// Definitions in the tree also start trailing comments with @, the
			// assembler dialect their authors wrote in.
			return out.String(), false
		case strings.HasPrefix(line[index:], "/*"):
			inBlock = true
			index++
		case line[index] == '"':
			inString = true
			out.WriteByte(line[index])
		default:
			out.WriteByte(line[index])
		}
	}
	return out.String(), inBlock
}

// statements expands one source line into instructions. Macro bodies hold
// several statements separated by semicolons.
func (p *preprocessor) statements(text string, pos Pos, depth int) error {
	if depth > maxMacroDepth {
		return fault.New(
			ErrSyntax,
			"ea.macro_depth",
			fault.Context{
				Path:  pos.File,
				Field: text,
			},
			nil,
		)
	}
	for _, piece := range splitStatements(text) {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			continue
		}
		// A statement may carry several labels before it, all at one offset.
		for {
			name, rest := splitLabel(piece)
			if name == "" {
				break
			}
			p.out = append(p.out, p.instr(instr{
				name: name,
				pos:  pos,
			}))
			piece = strings.TrimSpace(rest)
			if piece == "" {
				break
			}
		}
		if piece == "" {
			continue
		}
		if err := p.statement(piece, pos, depth); err != nil {
			return err
		}
	}
	return nil
}

// splitStatements splits a statement list on semicolons outside quotes.
func splitStatements(text string) []string {
	var parts []string
	start, inString := 0, false
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '"':
			inString = !inString
		case ';':
			if !inString {
				parts = append(parts, text[start:index])
				start = index + 1
			}
		}
	}
	return append(parts, text[start:])
}

// splitLabel separates a leading "name:" label from the rest of the statement.
func splitLabel(statement string) (string, string) {
	colon := strings.IndexByte(statement, ':')
	if colon <= 0 {
		return "", statement
	}
	name := statement[:colon]
	if !isIdentifier(name) {
		return "", statement
	}
	return name, statement[colon+1:]
}

func isIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for index := 0; index < len(name); index++ {
		char := name[index]
		if char == '_' || char >= 'a' && char <= 'z' ||
			char >= 'A' && char <= 'Z' ||
			index > 0 && char >= '0' && char <= '9' {
			continue
		}
		return false
	}
	return true
}

// statement turns one macro-expanded statement into an instruction.
func (p *preprocessor) statement(text string, pos Pos, depth int) error {
	head, rest := splitHead(text)
	if head == "" {
		return nil
	}
	op := strings.ToUpper(head)
	switch op {
	case "ORG", "ALIGN", "PUSH", "POP", "POIN", "BYTE", "SHORT", "WORD":
		p.out = append(p.out, p.instr(instr{
			op:   op,
			args: splitArgs(rest),
			pos:  pos,
		}))
		return nil
	}
	if name, args, ok := splitCall(text); ok {
		// String() writes its argument as text, so it carries a literal rather
		// than an expression.
		if strings.EqualFold(name, "String") {
			p.out = append(p.out, p.instr(instr{
				op:   "STRING",
				args: args,
				pos:  pos,
			}))
			return nil
		}
		if definition, found := p.macros[strings.ToLower(name)]; found &&
			definition.quoted {
			return p.expandQuoted(definition, args, pos, depth)
		}
	}
	if definition, found := p.macros[strings.ToLower(head)]; found &&
		definition.quoted {
		return p.expandQuoted(definition, nil, pos, depth)
	}
	// Anything else names an instruction or macro this build does not implement;
	// keeping it lets the assembler report it with its position.
	p.out = append(p.out, p.instr(instr{
		op:   strings.ToUpper(head),
		name: head,
		args: splitArgs(rest),
		pos:  pos,
	}))
	return nil
}

// instr stamps a statement with the macros in force.
func (p *preprocessor) instr(item instr) instr {
	item.version = len(p.history) - 1
	return item
}

// splitHead splits the leading token from the rest of a statement.
func splitHead(text string) (string, string) {
	text = strings.TrimSpace(text)
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case ' ', '\t', '(', ',':
			return text[:index], strings.TrimSpace(text[index:])
		}
	}
	return text, ""
}

// splitCall reads a "name(args)" call.
func splitCall(text string) (string, []string, bool) {
	open := strings.IndexByte(text, '(')
	if open <= 0 {
		return "", nil, false
	}
	name := strings.TrimSpace(text[:open])
	if !isIdentifier(name) {
		return "", nil, false
	}
	closing := strings.LastIndexByte(text, ')')
	if closing < open {
		return "", nil, false
	}
	return name, splitArgs(text[open+1 : closing]), true
}

// splitArgs splits a comma-separated list outside parentheses. Spaces stay part
// of an argument, because "ORG table + 4" is one expression while
// "BYTE 0x00 0x00" carries two values; the assembler counts those values itself.
func splitArgs(text string) []string {
	var args []string
	var current strings.Builder
	depth := 0
	flush := func() {
		if value := strings.TrimSpace(current.String()); value != "" {
			args = append(args, value)
		}
		current.Reset()
	}
	for index := 0; index < len(text); index++ {
		switch char := text[index]; char {
		case '(', '[':
			depth++
			current.WriteByte(char)
		case ')', ']':
			depth--
			current.WriteByte(char)
		case ',':
			if depth > 0 {
				current.WriteByte(char)
				continue
			}
			flush()
		default:
			current.WriteByte(char)
		}
	}
	flush()
	return args
}

// expandQuoted substitutes a macro's parameters and reprocesses its statements.
func (p *preprocessor) expandQuoted(
	definition macro,
	args []string,
	pos Pos,
	depth int,
) error {
	body := definition.body
	for index, param := range definition.params {
		value := ""
		if index < len(args) {
			value = args[index]
		}
		body = replaceIdentifier(body, param, value)
	}
	return p.statements(body, pos, depth+1)
}

// replaceIdentifier substitutes whole identifiers only, so a parameter named
// "a" does not rewrite "aClass".
func replaceIdentifier(text, name, value string) string {
	if name == "" {
		return text
	}
	var out strings.Builder
	for index := 0; index < len(text); {
		if !strings.HasPrefix(text[index:], name) {
			out.WriteByte(text[index])
			index++
			continue
		}
		before := index > 0 && isIdentifierByte(text[index-1])
		after := index+len(name) < len(text) &&
			isIdentifierByte(text[index+len(name)])
		if before || after {
			out.WriteByte(text[index])
			index++
			continue
		}
		out.WriteString(value)
		index += len(name)
	}
	return out.String()
}

func isIdentifierByte(char byte) bool {
	return char == '_' || char >= 'a' && char <= 'z' ||
		char >= 'A' && char <= 'Z' || char >= '0' && char <= '9'
}
