package ea

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// pointerBase turns a payload offset into the address a pointer holds.
const pointerBase = 0x08000000

// romWindow bounds the addresses a pointer can hold. ORG accepts either
// spelling, because the wrapper defines table macros as addresses while
// free-area bases arrive as offsets.
const romWindow = 0x02000000

// offset converts an address in the ROM window to a file offset and leaves
// anything else alone.
func offset(address int64) int64 {
	if address >= pointerBase && address < pointerBase+romWindow {
		return address - pointerBase
	}
	return address
}

// writeWidths is the number of bytes each data directive takes per argument.
var writeWidths = map[string]int{
	"BYTE":  1,
	"SHORT": 2,
	"WORD":  4,
	"POIN":  4,
}

// origin is one saved write cursor. The pinned assembler lets a payload push the
// cursor before any ORG sets it, so an undefined origin is a state rather than a
// failure; writes still require a known one.
type origin struct {
	offset int
	known  bool
}

// pending is one value to encode once every label is known.
type pending struct {
	offset  int
	op      string
	terms   []term
	data    []byte // used by INCBIN
	pos     Pos
	version int
}

// assembler walks statements in source order. Sizes never depend on symbol
// values, so labels are placed during the walk and expressions are resolved
// afterwards; that keeps forward references working.
type assembler struct {
	fsys     fs.FS
	history  []map[string]string
	version  int
	org      int
	known    bool
	unplaced map[string]bool
	stack    []origin
	labels   map[string]int
	pending  []pending
	extent   int
}

func assemble(
	instrs []instr,
	fsys fs.FS,
	history []map[string]string,
	options Options,
) (*Program, error) {
	a := &assembler{
		fsys:     fsys,
		history:  history,
		labels:   make(map[string]int),
		unplaced: make(map[string]bool),
		org:      options.Origin,
		known:    options.Origin != 0,
	}
	if err := a.walk(instrs); err != nil {
		return nil, err
	}
	return a.finish()
}

func (a *assembler) walk(instrs []instr) error {
	for _, item := range instrs {
		if item.op == "" {
			if !a.known {
				a.unplaced[item.name] = true
				continue
			}
			a.labels[item.name] = a.org
			continue
		}
		if err := a.step(item); err != nil {
			return err
		}
	}
	return nil
}

func (a *assembler) step(item instr) error {
	a.version = item.version
	switch item.op {
	case "ORG":
		return a.setOrigin(item)
	case "PUSH":
		a.stack = append(a.stack, origin{offset: a.org, known: a.known})
		return nil
	case "POP":
		if len(a.stack) == 0 {
			return posError(ErrSyntax, "ea.pop", item.pos, "POP without PUSH")
		}
		saved := a.stack[len(a.stack)-1]
		a.stack = a.stack[:len(a.stack)-1]
		a.org, a.known = saved.offset, saved.known
		a.grow(a.org)
		return nil
	case "ALIGN":
		return a.align(item)
	case "INCBIN":
		return a.incbin(item)
	}
	if item.op == "ERROR" {
		return posError(ErrSyntax, "ea.error", item.pos,
			"ERROR "+strings.Join(item.args, " "))
	}
	width, ok := writeWidths[item.op]
	if !ok {
		return posError(ErrUnsupported, "ea.statement", item.pos,
			"statement "+item.name)
	}
	if !a.known {
		return posError(ErrSyntax, "ea.write", item.pos,
			item.op+" before ORG")
	}
	// The number of values decides how far the cursor moves, so it is counted
	// while walking; a label not placed yet counts as zero.
	terms := make([]term, 0, len(item.args))
	for _, group := range item.args {
		parsed, err := a.terms(group, item.pos, a.org)
		if err != nil {
			return err
		}
		terms = append(terms, parsed...)
	}
	a.pending = append(a.pending, pending{
		offset:  a.org,
		op:      item.op,
		terms:   terms,
		pos:     item.pos,
		version: item.version,
	})
	a.org += width * len(terms)
	a.grow(a.org)
	return nil
}

// setOrigin moves the write cursor. The address has to be known during the
// walk, so a payload cannot place its first byte relative to a later label.
func (a *assembler) setOrigin(item instr) error {
	if len(item.args) == 0 {
		return posError(ErrSyntax, "ea.org", item.pos, "ORG without an address")
	}
	address, err := a.evaluate(item.args[0], item.pos, a.org)
	if err != nil {
		return err
	}
	address = offset(address)
	if address < 0 {
		return posError(ErrSyntax, "ea.org", item.pos,
			"negative address "+item.args[0])
	}
	a.org = int(address)
	a.known = true
	a.grow(a.org)
	return nil
}

// align pads the cursor to a multiple, writing zeros the way the assembler
// does, so the padding is part of the payload.
func (a *assembler) align(item instr) error {
	if len(item.args) == 0 {
		return posError(ErrSyntax, "ea.align", item.pos, "ALIGN without a size")
	}
	size, err := a.evaluate(item.args[0], item.pos, a.org)
	if err != nil {
		return err
	}
	if size <= 0 || size > 1<<16 {
		return posError(ErrSyntax, "ea.align", item.pos,
			"alignment "+item.args[0])
	}
	if !a.known {
		// Aligning an origin no statement has set yet changes nothing.
		return nil
	}
	remainder := a.org % int(size)
	if remainder == 0 {
		return nil
	}
	padding := int(size) - remainder
	a.pending = append(a.pending, pending{
		offset:  a.org,
		op:      "PAD",
		data:    make([]byte, padding),
		pos:     item.pos,
		version: item.version,
	})
	a.org += padding
	a.grow(a.org)
	return nil
}

func (a *assembler) incbin(item instr) error {
	if len(item.args) == 0 {
		return posError(ErrSyntax, "ea.incbin", item.pos, "missing file")
	}
	data, err := fs.ReadFile(a.fsys, item.args[0])
	if err != nil {
		return fault.New(
			ErrMissing,
			"ea.incbin",
			fault.Context{Path: item.args[0]},
			err,
		)
	}
	if !a.known {
		return posError(ErrSyntax, "ea.incbin", item.pos, "#incbin before ORG")
	}
	a.pending = append(a.pending, pending{
		offset:  a.org,
		op:      "INCBIN",
		data:    data,
		pos:     item.pos,
		version: item.version,
	})
	a.org += len(data)
	a.grow(a.org)
	return nil
}

func (a *assembler) grow(offset int) {
	if offset > a.extent {
		a.extent = offset
	}
}

// finish encodes the pending values once every label is placed.
func (a *assembler) finish() (*Program, error) {
	program := &Program{
		Symbols: make(map[string]int, len(a.labels)),
		Extent:  a.extent,
	}
	for name, offset := range a.labels {
		if a.unplaced[name] {
			continue
		}
		program.Symbols[name] = offset
	}
	for _, item := range a.pending {
		data := item.data
		if item.op != "INCBIN" && item.op != "PAD" {
			encoded, err := a.encode(item)
			if err != nil {
				return nil, err
			}
			data = encoded
		}
		if len(data) == 0 {
			continue
		}
		program.Writes = append(program.Writes, Write{
			Offset: item.offset,
			Data:   append([]byte(nil), data...),
		})
	}
	return program, nil
}

func (a *assembler) encode(item pending) ([]byte, error) {
	width := writeWidths[item.op]
	data := make([]byte, 0, width*len(item.terms))
	a.version = item.version
	for _, argument := range item.terms {
		value, err := a.evaluate(argument.text, item.pos, item.offset)
		if err != nil {
			return nil, err
		}
		if item.op == "POIN" {
			value |= pointerBase
		}
		for index := range width {
			data = append(data, byte( // #nosec G115 -- one byte per width step.
				value>>(8*index),
			))
		}
	}
	return data, nil
}

// terms counts the values one directive argument carries, resolving names
// leniently because labels may still be ahead.
func (a *assembler) terms(text string, pos Pos, offset int) ([]term, error) {
	evaluator := &evaluator{input: text, scope: scope{
		labels:  a.labels,
		values:  a.currentValues(),
		offset:  offset,
		lenient: true,
	}}
	terms, err := evaluator.terms()
	if err != nil {
		return nil, fault.Wrap(err, "ea.terms", fault.Context{
			Path:  pos.File,
			Field: text,
		})
	}
	return terms, nil
}

// evaluate resolves one expression against the labels placed so far. offset is
// what CURRENTOFFSET answers, which is the statement's own write address.
func (a *assembler) evaluate(text string, pos Pos, offset int) (int64, error) {
	value, err := eval(text, scope{
		labels: a.labels,
		values: a.currentValues(),
		offset: offset,
	})
	if err != nil {
		return 0, fault.Wrap(err, "ea.evaluate", fault.Context{
			Path:  pos.File,
			Field: text,
		})
	}
	return value, nil
}

// currentValues returns the macros in force at the statement being assembled.
func (a *assembler) currentValues() map[string]string {
	if a.version < 0 || a.version >= len(a.history) {
		return nil
	}
	return a.history[a.version]
}

func posError(code fault.Code, op string, pos Pos, detail string) error {
	return fault.New(
		code,
		op,
		fault.Context{Path: pos.File},
		fmt.Errorf("%d: %s", pos.Line, detail),
	)
}
