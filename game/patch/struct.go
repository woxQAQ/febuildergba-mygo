package patch

import (
	"encoding/binary"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// ErrStruct marks an unusable record table or a value that does not fit its
// field.
var ErrStruct = fault.Code{
	ID:   "game.invalid_patch_struct",
	Kind: fault.InvalidData,
}

// StructTable is a definition's record table resolved against one snapshot: where
// it starts, how long a record is, how many records it holds, and the fields each
// record carries.
type StructTable struct {
	Start  int
	Size   int
	Count  int
	Fields []StructField
}

// Record returns the offset of one record, or a negative offset when the index is
// outside the table.
func (t *StructTable) Record(index int) int {
	if index < 0 || index >= t.Count {
		return -1
	}
	return t.Start + index*t.Size
}

// Values reads one record's field values from an image without binding a draft,
// which is what a record list needs.
func (t *StructTable) Values(image []byte, index int) ([]uint32, error) {
	at := t.Record(index)
	if at < 0 || at+t.Size > len(image) {
		return nil, fault.New(
			ErrStruct,
			"game.read_patch_struct",
			fault.Context{
				Field: "index",
				Range: &fault.Range{
					Offset: at,
					Length: t.Size,
					Size:   len(image),
				},
			},
			nil,
		)
	}
	values := make([]uint32, len(t.Fields))
	for position, field := range t.Fields {
		values[position] = readStructField(image[at:], field)
	}
	return values, nil
}

// StructTable resolves the definition's table against the current snapshot. A
// table reached through a pointer is read at that pointer; one given by address is
// read where it is. The record count is either a literal or the search a definition
// uses to find the terminator, in which case the bytes between the two positions
// hold whole records.
func (e *Editor) StructTable(d *Definition) (*StructTable, error) {
	if d == nil || d.Install == nil || d.Install.Struct == nil {
		return nil, ErrStruct
	}
	spec := d.Install.Struct
	image := e.context.Capture()
	if err := e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	start, err := e.catalog.resolve(image.Data, d, structLocation(spec))
	if err != nil {
		return nil, err
	}
	if spec.Pointer != "" {
		target, ok := gba.Pointer(image.Data, start)
		if !ok {
			return nil, fault.New(
				ErrStruct,
				"game.read_patch_struct",
				fault.Context{
					Path:  d.Path,
					Field: spec.Pointer,
					Range: &fault.Range{
						Offset: start,
						Length: 4,
						Size:   len(image.Data),
					},
				},
				nil,
			)
		}
		start = target
	}
	if spec.DataSize <= 0 || start < 0 || start >= len(image.Data) {
		return nil, fault.New(
			ErrStruct,
			"game.read_patch_struct",
			fault.Context{
				Path: d.Path,
				Range: &fault.Range{
					Offset: start,
					Length: spec.DataSize,
					Size:   len(image.Data),
				},
			},
			nil,
		)
	}
	count, err := e.structCount(image.Data, d, spec, start)
	if err != nil {
		return nil, err
	}
	table := &StructTable{
		Start: start,
		Size:  spec.DataSize,
		Count: count,
	}
	table.Fields = slices.Clone(spec.Fields)
	return table, nil
}

// structLocation names the expression the table is resolved from.
func structLocation(spec *StructInstall) string {
	if spec.Pointer != "" {
		return spec.Pointer
	}
	return spec.Address
}

// structCount resolves the record count. A literal is the count itself; a search
// names where the table ends, so the bytes before it are counted in whole records.
// The legacy page caps the count at MAX_EXPLANDS_SIZE when a definition sets one.
func (e *Editor) structCount(
	data []byte,
	d *Definition,
	spec *StructInstall,
	start int,
) (int, error) {
	count := 0
	if expr := strings.TrimSpace(spec.DataCount); strings.HasPrefix(expr, "$") {
		end, err := e.catalog.resolveFrom(data, d, expr, start)
		if err != nil {
			return 0, err
		}
		if end <= start {
			return 0, fault.New(
				ErrStruct,
				"game.read_patch_struct",
				fault.Context{
					Path:  d.Path,
					Field: spec.DataCount,
					Range: &fault.Range{
						Offset: start,
						Length: end - start,
						Size:   len(data),
					},
				},
				nil,
			)
		}
		count = (end - start + spec.DataSize - 1) / spec.DataSize
	} else {
		value, err := plainAddress(expr)
		if err != nil {
			return 0, err
		}
		count = value
	}
	if spec.MaxExpand > 0 && count > spec.MaxExpand {
		count = spec.MaxExpand
	}
	if count < 1 {
		return 0, fault.New(ErrStruct, "game.read_patch_struct", fault.Context{
			Path:  d.Path,
			Field: spec.DataCount,
		}, nil)
	}
	if start+count*spec.DataSize > len(data) {
		return 0, fault.New(ErrStruct, "game.read_patch_struct", fault.Context{
			Path:  d.Path,
			Field: spec.DataCount,
			Range: &fault.Range{
				Offset: start,
				Length: count * spec.DataSize,
				Size:   len(data),
			},
		}, nil)
	}
	return count, nil
}

// StructDraft edits one record of a definition's table. It binds the definition,
// the document revision and the record's address, so a preview cannot be applied to
// another revision.
type StructDraft struct {
	binding    edit.Stamp
	definition *Definition
	table      *StructTable
	index      int
	values     []uint32
	original   []uint32
}

// NewStructDraft resolves one record against the current snapshot.
func (e *Editor) NewStructDraft(
	d *Definition,
	index int,
) (result *StructDraft, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.read_patch_struct",
			fault.Context{
				Path: d.Path,
			},
		)
	}()
	table, err := e.StructTable(d)
	if err != nil {
		return nil, err
	}
	at := table.Record(index)
	if at < 0 {
		return nil, fault.New(
			ErrStruct,
			"game.read_patch_struct",
			fault.Context{
				Path:  d.Path,
				Field: "index",
			},
			nil,
		)
	}
	image := e.context.Capture()
	values, err := table.Values(image.Data, index)
	if err != nil {
		return nil, err
	}
	return &StructDraft{
		binding:    image.Stamp(),
		definition: d,
		table:      table,
		index:      index,
		values:     values,
		original:   slices.Clone(values),
	}, nil
}

// Current checks the document and interpretation captured by NewStructDraft.
func (d *StructDraft) Current(
	e *Editor,
) bool {
	return d != nil && d.binding.Current(e.context)
}

// Index is the record the draft edits.
func (d *StructDraft) Index() int {
	return d.index
}

// Table is the resolved table the draft works on.
func (d *StructDraft) Table() *StructTable {
	return d.table
}

// Address is where the draft's record starts.
func (d *StructDraft) Address() int {
	return d.table.Record(d.index)
}

// Fields returns the record's fields in definition order.
func (d *StructDraft) Fields() []StructField {
	return slices.Clone(d.table.Fields)
}

// Values returns the field values as the draft holds them.
func (d *StructDraft) Values() []uint32 {
	return slices.Clone(d.values)
}

// Original returns the values the record held when the draft was opened.
func (d *StructDraft) Original() []uint32 {
	return slices.Clone(d.original)
}

// Set replaces one field's value. Values outside the field's width are refused, so
// a preview never writes a truncated number.
func (d *StructDraft) Set(position int, value uint32) error {
	if position < 0 || position >= len(d.values) {
		return fault.New(ErrStruct, "game.edit_patch_struct", fault.Context{
			Field: "field",
		}, nil)
	}
	field := d.table.Fields[position]
	if !structValueFits(field, value) {
		return fault.New(ErrStruct, "game.edit_patch_struct", fault.Context{
			Path:  d.definition.Path,
			Field: field.Type,
			Range: &fault.Range{
				Length: field.Width,
			},
		}, nil)
	}
	d.values[position] = value
	return nil
}

// Modified reports whether any field differs from the record's original bytes.
func (d *StructDraft) Modified() bool {
	return !slices.Equal(d.values, d.original)
}

// PlanStructWrite freezes the changed fields as one editable plan. Each field is
// written where the record holds it, through the same declaration review as every
// other install.
func (e *Editor) PlanStructWrite(
	draft *StructDraft,
) (result *InstallPlan, err error) {
	if draft == nil || !draft.Current(e) {
		return nil, rom.ErrStale
	}
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_patch_install",
			fault.Context{
				Path: draft.definition.Path,
			},
		)
	}()
	image := e.context.Capture()
	recorder := &conflictRecorder{
		check: e.source.ProtectRange,
	}
	protection := romwrite.Protection{}
	if recorder.check != nil {
		protection.Range = recorder.protection
	}
	builder := romwrite.NewBuilder(image.Data, protection)
	owner := romwrite.Owner{
		Resource: "patch",
		ID:       -1,
	}
	at := draft.Address()
	// Fields may share a byte, as the two nibble halves do, so the record is
	// composed first and written as the runs that differ.
	record := slices.Clone(image.Data[at : at+draft.table.Size])
	field := make([]int, len(record))
	for position, definition := range draft.table.Fields {
		value := draft.values[position]
		if value == draft.original[position] {
			continue
		}
		content := structFieldBytes(record, definition, value)
		copy(record[definition.Offset:], content)
		for index := range content {
			field[definition.Offset+index] = position
		}
	}
	plan := &InstallPlan{
		definition: draft.definition.Path,
	}
	for start := 0; start < len(record); {
		if record[start] == image.Data[at+start] {
			start++
			continue
		}
		end := start
		for end < len(record) && record[end] != image.Data[at+end] {
			end++
		}
		offset := at + start
		content := record[start:end]
		if err := builder.Patch(owner, offset, content); err != nil {
			return nil, err
		}
		plan.moves = append(plan.moves, InstallMove{
			Operation: field[start],
			Address:   offset,
			Before:    slices.Clone(image.Data[offset : offset+len(content)]),
			After:     slices.Clone(content),
			Size:      len(content),
		})
		start = end
	}
	if len(plan.moves) == 0 {
		return nil, fault.New(
			ErrStruct,
			"game.plan_patch_install",
			fault.Context{
				Path: draft.definition.Path,
			},
			nil,
		)
	}
	plan.commit = edit.NewCommit(
		image.Stamp(),
		"patch.install",
		builder.Plan().Edit,
	)
	plan.conflicts = recorder.conflicts
	return plan, nil
}

// readStructField reads one field from the start of a record.
func readStructField(record []byte, field StructField) uint32 {
	if field.Offset < 0 || field.Offset+field.Width > len(record) {
		return 0
	}
	switch field.Type {
	case "l":
		return uint32(record[field.Offset] & 0x0F)
	case "h":
		return uint32(record[field.Offset] >> 4 & 0x0F)
	}
	var value uint32
	for index := range field.Width {
		value |= uint32(record[field.Offset+index]) << (8 * index)
	}
	return value
}

// structFieldBytes spells a field value the way the record stores it.
func structFieldBytes(record []byte, field StructField, value uint32) []byte {
	switch field.Type {
	case "l":
		return []byte{
			record[field.Offset]&0xF0 | byte(value&0x0F),
		} // #nosec G115 -- four bits.
	case "h":
		return []byte{
			record[field.Offset]&0x0F | byte(value&0x0F)<<4,
		} // #nosec G115 -- four bits.
	}
	content := make([]byte, field.Width)
	for index := range field.Width {
		content[index] = byte(
			value >> (8 * index),
		) // #nosec G115 -- one byte per step.
	}
	return content
}

// structValueFits reports whether a value fits the field's width and signedness.
func structValueFits(field StructField, value uint32) bool {
	switch field.Type {
	case "l", "h":
		return value <= 0x0F
	case "b":
		// A signed byte is stored as its two's complement, so the draft keeps
		// the stored byte and the editor shows the signed reading.
		return value <= 0xFF
	}
	return field.Width == 4 || value < 1<<(8*field.Width)
}

// PlanStructExpand grows a definition's table: the records move to a new table past
// the end of the image, the definition's own terminator follows them, and the pointer
// slot is repointed. A table given by address cannot move, so it cannot grow either.
func (e *Editor) PlanStructExpand(
	d *Definition,
	count int,
) (result *InstallPlan, err error) {
	if d == nil || d.Install == nil || d.Install.Struct == nil {
		return nil, ErrStruct
	}
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_patch_struct_expand",
			fault.Context{
				Path: d.Path,
			},
		)
	}()
	spec := d.Install.Struct
	if spec.Pointer == "" {
		return nil, fault.New(
			ErrStruct,
			"game.plan_patch_struct_expand",
			fault.Context{
				Path:  d.Path,
				Field: "address",
			},
			nil,
		)
	}
	table, err := e.StructTable(d)
	if err != nil {
		return nil, err
	}
	if count <= table.Count || (spec.MaxExpand > 0 && count > spec.MaxExpand) {
		return nil, fault.New(
			ErrStruct,
			"game.plan_patch_struct_expand",
			fault.Context{
				Path:  d.Path,
				Field: "count",
			},
			nil,
		)
	}
	image := e.context.Capture()
	terminator, err := structTerminator(spec.DataCount)
	if err != nil {
		return nil, err
	}
	content := make([]byte, count*table.Size+len(terminator))
	copy(content, image.Data[table.Start:table.Start+table.Count*table.Size])
	copy(content[count*table.Size:], terminator)
	recorder := &conflictRecorder{
		check: e.source.ProtectRange,
	}
	protection := romwrite.Protection{}
	if recorder.check != nil {
		protection.Range = recorder.protection
	}
	builder := romwrite.NewOverwritingBuilder(image.Data, protection)
	owner := romwrite.Owner{
		Resource: "patch",
		ID:       -1,
	}
	address, err := builder.Append(content)
	if err != nil {
		return nil, err
	}
	plan := &InstallPlan{
		definition: d.Path,
	}
	plan.moves = append(plan.moves, InstallMove{
		Address:  address,
		After:    slices.Clone(content),
		Size:     len(content),
		Appended: true,
	})
	site, err := e.catalog.resolve(image.Data, d, spec.Pointer)
	if err != nil {
		return nil, err
	}
	recorder.operation = 1
	word := make([]byte, 4)
	// #nosec G115 -- a ROM offset below 32 bits.
	binary.LittleEndian.PutUint32(word, uint32(0x08000000+address))
	if err := builder.Patch(owner, site, word); err != nil {
		return nil, err
	}
	plan.moves = append(plan.moves, InstallMove{
		Operation: 1,
		Address:   site,
		Before:    slices.Clone(image.Data[site : site+4]),
		After:     word,
		Size:      4,
	})
	plan.commit = edit.NewCommit(
		image.Stamp(),
		"patch.install",
		builder.Plan().Edit,
	)
	plan.conflicts = recorder.conflicts
	return plan, nil
}

// structTerminator returns the bytes a definition searches for at the end of its
// table, so a grown table stops where the definition expects.
func structTerminator(expr string) ([]byte, error) {
	expr = strings.TrimSpace(expr)
	if !strings.HasPrefix(expr, "$") {
		return nil, nil
	}
	match := grepPattern.FindStringSubmatch(expr[1:])
	if match == nil {
		return nil, fault.New(
			ErrStruct,
			"game.plan_patch_struct_expand",
			fault.Context{
				Field: expr,
			},
			nil,
		)
	}
	need, _, err := parseMaskedBytes(match[5])
	if err != nil {
		return nil, err
	}
	return need, nil
}

// listName matches a definition's LISTNAME: the field it names for the record list,
// as a type letter, the offset inside the record and the kind it shows as.
var listName = regexp.MustCompile(`^\$([WBbDPlh])([0-9]+)(?::(.*))?$`)

// ListField resolves the field a definition names for naming records, when it names
// one.
func (t *StructTable) ListField(expr string) (StructField, bool) {
	match := listName.FindStringSubmatch(strings.TrimSpace(expr))
	if match == nil {
		return StructField{}, false
	}
	width, ok := fieldWidths[match[1][0]]
	if !ok {
		return StructField{}, false
	}
	offset, err := plainAddress(match[2])
	if err != nil || offset < 0 || offset+width > t.Size {
		return StructField{}, false
	}
	return StructField{
		Offset: offset,
		Type:   match[1],
		Width:  width,
		Kind:   strings.TrimSpace(match[3]),
	}, true
}

// ListValue reads the value the record list shows for one record.
func (t *StructTable) ListValue(
	image []byte,
	index int,
	field StructField,
) (uint32, bool) {
	at := t.Record(index)
	if at < 0 || at+t.Size > len(image) {
		return 0, false
	}
	return readStructField(image[at:], field), true
}

// fieldWidths maps the legacy type letters to the width each field occupies.
var fieldWidths = map[byte]int{
	'W': 2,
	'B': 1,
	'b': 1,
	'D': 4,
	'P': 4,
	'l': 1,
	'h': 1,
}

// ComboOption is one entry of the resource a definition names for a field, such as
// the anime list a class may use.
type ComboOption struct {
	Value uint32
	Label string
}

// comboKind is the kind prefix a definition uses to point a field at a resource.
const comboKind = "$COMBO "

// ComboOptions reads the resource a field's kind names. The file lives beside the
// definition and holds `id=label` lines with hexadecimal ids, which is the format the
// pinned loader reads.
func (c Catalog) ComboOptions(
	d *Definition,
	kind string,
) ([]ComboOption, error) {
	kind = strings.TrimSpace(kind)
	rest, found := strings.CutPrefix(kind, comboKind)
	if !found {
		return nil, nil
	}
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), ":"))
	if name == "" {
		return nil, nil
	}
	joined, ok := payloadPath(d.Dir, name)
	if !ok {
		return nil, ErrAddress
	}
	data, err := fs.ReadFile(c.FS, joined)
	if err != nil {
		return nil, err
	}
	var options []ComboOption
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") ||
			strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") {
			continue
		}
		line = strings.TrimSpace(clipLegacyComment(line))
		key, label, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		value, err := comboValue(key)
		if err != nil {
			continue
		}
		options = append(options, ComboOption{
			Value: value,
			Label: label,
		})
	}
	return options, nil
}

// clipLegacyComment drops a trailing comment the way the pinned file reader does: only
// a `//` that follows whitespace starts one.
func clipLegacyComment(line string) string {
	for _, marker := range []string{
		"{J}",
		"{U}",
		"//",
	} {
		index := strings.Index(line, marker)
		if index <= 0 {
			continue
		}
		if line[index-1] == ' ' || line[index-1] == '\t' {
			line = line[:index-1]
		}
	}
	return line
}

// comboValue reads one resource key, which is hexadecimal with or without a prefix.
func comboValue(text string) (uint32, error) {
	text = strings.TrimSpace(text)
	if rest, found := strings.CutPrefix(text, "0x"); found {
		text = rest
	}
	value, err := strconv.ParseUint(text, 16, 32)
	if err != nil {
		return 0, err
	}
	return uint32(value), nil
}
