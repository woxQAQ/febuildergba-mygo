package ea

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// pointerBase turns a payload offset into the address a pointer holds.
const pointerBase = 0x08000000

// codeAlignment is the offset multiple an event code needs.
const codeAlignment = 4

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
	offset int
	op     string
	terms  []term
	data   []byte     // used by INCBIN
	code   *eventCode // set for event codes
	// protected counts the regions PROTECT declared above this write, so a
	// definition can place its bytes first and protect them afterwards.
	protected int
	pos       Pos
	version   int
}

// Range is a half-open byte range a payload protects from its own writes.
type Range struct {
	Start int
	End   int
}

// assembler walks statements in source order. Sizes never depend on symbol
// values, so labels are placed during the walk and expressions are resolved
// afterwards; that keeps forward references working.
type assembler struct {
	fsys      fs.FS
	options   Options
	history   []map[string]string
	version   int
	protected []Range
	org       int
	known     bool
	unplaced  map[string]bool
	stack     []origin
	labels    map[string]int
	pending   []pending
	extent    int
}

func assemble(
	instrs []instr,
	fsys fs.FS,
	history []map[string]string,
	options Options,
) (*Program, error) {
	a := &assembler{
		fsys:     fsys,
		options:  options,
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
		a.stack = append(a.stack, origin{
			offset: a.org,
			known:  a.known,
		})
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
	switch item.op {
	case "ERROR":
		return posError(ErrSyntax, "ea.error", item.pos,
			"ERROR "+strings.Join(item.args, " "))
	case "BL":
		return a.branchLink(item)
	case "{", "}":
		// Braces group statements in the assembler's own scopes. Symbols stay
		// flat here, so a block changes nothing about the bytes it holds.
		return nil
	case "STRING":
		return a.stringBytes(item)
	case "MESSAGE", "WARNING":
		// The assembler prints these to its log and writes nothing.
		return nil
	case "ASSERT":
		return a.assert(item)
	case "PROTECT":
		return a.protect(item)
	}
	if template, ok := a.options.lookupCode(item.op); ok {
		return a.code(item, template)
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
	terms, err := a.termValues(item)
	if err != nil {
		return err
	}
	a.pending = append(a.pending, pending{
		offset:    a.org,
		op:        item.op,
		terms:     terms,
		protected: len(a.protected),
		pos:       item.pos,
		version:   item.version,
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
	// Aligning only moves the cursor. The assembler leaves the bytes it skips
	// untouched, so a gap keeps whatever the input already holds.
	remainder := a.org % int(size)
	if remainder != 0 {
		a.org += int(size) - remainder
		a.grow(a.org)
	}
	return nil
}

// termValues parses every value a statement carries, in source order.
func (a *assembler) termValues(item instr) ([]term, error) {
	terms := make([]term, 0, len(item.args))
	for _, group := range item.args {
		parsed, err := a.terms(group, item.pos, a.org)
		if err != nil {
			return nil, err
		}
		terms = append(terms, parsed...)
	}
	return terms, nil
}

// stringBytes writes a String() argument as text. The pinned editor reads it as
// Shift-JIS with a terminator; the tree only passes ASCII, so anything wider
// stops instead of guessing an encoding.
func (a *assembler) stringBytes(item instr) error {
	if len(item.args) != 1 {
		return posError(ErrSyntax, "ea.string", item.pos,
			"String takes one text")
	}
	text := strings.Trim(item.args[0], "\"")
	data := make([]byte, 0, len(text)+1)
	for index := 0; index < len(text); index++ {
		if text[index] >= 0x80 {
			return posError(ErrUnsupported, "ea.string", item.pos,
				"non-ASCII text "+text)
		}
		data = append(data, text[index])
	}
	data = append(data, 0)
	if !a.known {
		return posError(ErrSyntax, "ea.write", item.pos, "String before ORG")
	}
	a.pending = append(a.pending, pending{
		offset:    a.org,
		op:        "STRING",
		data:      data,
		protected: len(a.protected),
		pos:       item.pos,
		version:   item.version,
	})
	a.org += len(data)
	a.grow(a.org)
	return nil
}

// assert reports a failing ASSERT, which the assembler spells as a negative
// value.
func (a *assembler) assert(item instr) error {
	terms, err := a.termValues(item)
	if err != nil {
		return err
	}
	if len(terms) != 1 {
		return posError(
			ErrSyntax,
			"ea.assert",
			item.pos,
			"ASSERT takes one value",
		)
	}
	condition, err := a.evaluate(terms[0].text, item.pos, a.org)
	if err != nil {
		return err
	}
	if condition < 0 {
		return posError(ErrSyntax, "ea.assert", item.pos, "assertion failed")
	}
	return nil
}

// protect records a region the payload refuses to write over. One address
// protects the four bytes at it, two protect the range between them.
func (a *assembler) protect(item instr) error {
	terms, err := a.termValues(item)
	if err != nil {
		return err
	}
	if len(terms) == 0 || len(terms) > 2 {
		return posError(ErrSyntax, "ea.protect", item.pos,
			"PROTECT takes one or two addresses")
	}
	start, err := a.evaluate(terms[0].text, item.pos, a.org)
	if err != nil {
		return err
	}
	begin := int(offset(start))
	end := begin + 4
	if len(terms) == 2 {
		limit, err := a.evaluate(terms[1].text, item.pos, a.org)
		if err != nil {
			return err
		}
		end = int(offset(limit))
	}
	if end < begin {
		return posError(ErrSyntax, "ea.protect", item.pos,
			"protected region ends before it starts")
	}
	a.protected = append(a.protected, Range{
		Start: begin,
		End:   end,
	})
	return nil
}

// code places one event code, one copy per group of values.
func (a *assembler) code(item instr, template eventCode) error {
	if !a.known {
		return posError(ErrSyntax, "ea.write", item.pos,
			item.op+" before ORG")
	}
	terms, err := a.termValues(item)
	if err != nil {
		return err
	}
	if len(template.params) > 0 && len(terms)%len(template.params) != 0 {
		return posError(
			ErrSyntax,
			"ea.code",
			item.pos,
			item.op+" takes a multiple of "+strconv.Itoa(
				len(template.params),
			)+" values",
		)
	}
	if a.org%codeAlignment != 0 {
		return posError(ErrSyntax, "ea.code", item.pos,
			item.op+" is not aligned to "+strconv.Itoa(codeAlignment)+" bytes")
	}
	templateCopy := template
	a.pending = append(a.pending, pending{
		offset:    a.org,
		op:        item.op,
		terms:     terms,
		code:      &templateCopy,
		protected: len(a.protected),
		pos:       item.pos,
		version:   item.version,
	})
	a.org += template.size * max(1, template.copies(len(terms)))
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
			fault.Context{
				Path: item.args[0],
			},
			err,
		)
	}
	if !a.known {
		return posError(ErrSyntax, "ea.incbin", item.pos, "#incbin before ORG")
	}
	a.pending = append(a.pending, pending{
		offset:    a.org,
		op:        "INCBIN",
		data:      data,
		protected: len(a.protected),
		pos:       item.pos,
		version:   item.version,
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
		switch {
		case item.code != nil:
			encoded, err := a.encodeCode(item)
			if err != nil {
				return nil, err
			}
			data = encoded
		case item.op != "INCBIN" && item.op != "STRING" && item.op != "BL":
			encoded, err := a.encode(item)
			if err != nil {
				return nil, err
			}
			data = encoded
		}
		if len(data) == 0 {
			continue
		}
		if err := a.checkProtected(item, len(data)); err != nil {
			return nil, err
		}
		program.Writes = append(program.Writes, Write{
			Offset: item.offset,
			Data:   append([]byte(nil), data...),
		})
	}
	return program, nil
}

// branchLink writes a Thumb branch with link, which is how a definition calls a
// routine that already sits in the ROM.
func (a *assembler) branchLink(item instr) error {
	if !a.known {
		return posError(ErrSyntax, "ea.write", item.pos, "BL before ORG")
	}
	terms, err := a.termValues(item)
	if err != nil {
		return err
	}
	if len(terms) != 1 {
		return posError(ErrSyntax, "ea.bl", item.pos, "BL takes one address")
	}
	target, err := a.evaluate(terms[0].text, item.pos, a.org)
	if err != nil {
		return err
	}
	encoded, err := thumbBranchLink(int(offset(target)), a.org)
	if err != nil {
		return posError(ErrSyntax, "ea.bl", item.pos, err.Error())
	}
	a.pending = append(a.pending, pending{
		offset:    a.org,
		op:        "BL",
		data:      encoded,
		protected: len(a.protected),
		pos:       item.pos,
		version:   item.version,
	})
	a.org += len(encoded)
	a.grow(a.org)
	return nil
}

// thumbBranchLink encodes the two halfwords of a Thumb BL from a site to a
// target. The branch is relative to the site plus four, the pipeline-adjusted
// value the processor adds, and reaches any offset inside a GBA image.
func thumbBranchLink(target, site int) ([]byte, error) {
	delta := target - (site + 4)
	if delta < -0x400000 || delta >= 0x400000 {
		return nil, errBranchRange
	}
	data := make([]byte, 4)
	putHalfword(data, 0, 0xF000|(delta>>12&0x7FF))
	putHalfword(data, 2, 0xF800|(delta>>1&0x7FF))
	return data, nil
}

// putHalfword writes a 16-bit value in the order a GBA stores it.
func putHalfword(data []byte, at, value int) {
	for index := range 2 {
		data[at+index] = byte( // #nosec G115 -- one byte per step.
			value >> (8 * index),
		)
	}
}

type exprText string

func (e exprText) Error() string {
	return string(e)
}

const errBranchRange = exprText("branch target out of range")

// checkProtected refuses a write that overlaps a region protected above it. A
// definition may write first and protect the same bytes afterwards, which is how
// a hook keeps later statements off its own bytes.
func (a *assembler) checkProtected(item pending, length int) error {
	for _, region := range a.protected[:item.protected] {
		if item.offset < region.End && item.offset+length > region.Start {
			return posError(ErrSyntax, "ea.protect", item.pos,
				"write over the protected region at "+hex(region.Start))
		}
	}
	return nil
}

// encodeCode writes one event code copy per group of values.
func (a *assembler) encodeCode(item pending) ([]byte, error) {
	a.version = item.version
	values := make([]int64, 0, len(item.terms))
	for _, argument := range item.terms {
		value, err := a.evaluate(argument.text, item.pos, item.offset)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return item.code.encode(values), nil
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
	evaluator := &evaluator{
		input: text,
		scope: scope{
			labels:  a.labels,
			values:  a.currentValues(),
			offset:  offset,
			lenient: true,
		},
	}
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
		fault.Context{
			Path: pos.File,
		},
		fmt.Errorf("%d: %s", pos.Line, detail),
	)
}
