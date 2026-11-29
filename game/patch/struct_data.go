package patch

import (
	"encoding/binary"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// StructDataName is the file a definition exchanges its records through. The pinned
// patch maker names it with UPDATE_FROM_NAME and falls back to the definition's own
// base name.
func StructDataName(d *Definition) string {
	if d == nil || d.Install == nil || d.Install.Struct == nil {
		return ""
	}
	if name := strings.TrimSpace(d.Install.Struct.Target); name != "" {
		return name
	}
	base := path.Base(d.Path)
	return strings.TrimSuffix(base, path.Ext(base))
}

// StructData reads the record data a patch bundle ships beside its definition, when it
// ships one.
func (c Catalog) StructData(
	d *Definition,
) (content []byte, name string, err error) {
	name = StructDataName(d)
	if name == "" {
		return nil, "", ErrStruct
	}
	joined, ok := payloadPath(d.Dir, name)
	if !ok {
		return nil, name, ErrAddress
	}
	content, err = fs.ReadFile(c.FS, joined)
	if err != nil {
		return nil, name, err
	}
	return content, name, nil
}

// ExportStruct spells the definition's records the way the pinned patch maker writes
// them: one line per record, a tab before each field in definition order (so the line
// starts with an empty column), and a pointer column carrying `address=content`. A pointer column carries `address=content`, so an import
// can refuse to overwrite a pointer whose target moved.
func (e *Editor) ExportStruct(d *Definition) (result []byte, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.export_patch_struct",
			fault.Context{
				Path: d.Path,
			},
		)
	}()
	table, err := e.StructTable(d)
	if err != nil {
		return nil, err
	}
	image := e.context.Capture()
	data := image.Data
	var out strings.Builder
	for index := range table.Count {
		at := table.Start + index*table.Size
		for _, field := range table.Fields {
			out.WriteByte('\t')
			out.WriteString(
				strconv.FormatUint(
					uint64(readStructField(data[at:], field)),
					16,
				),
			)
			if field.Type != "P" {
				continue
			}
			// A pointer column carries the content behind the pointer, so an import can
			// tell a live pointer from one an uninstall left behind.
			target := toOffset(int(readStructField(data[at:], field)))
			if !gba.Within(data, target, 4) {
				continue
			}
			out.WriteByte('=')
			out.WriteString(strconv.FormatUint(
				uint64(binary.LittleEndian.Uint32(data[target:])),
				16,
			))
		}
		out.WriteString("\n")
	}
	return []byte(out.String()), nil
}

// PlanStructImport freezes the writes that restore the records a data file holds.
// Records the file does not name are cleared, because the pinned importer fills them,
// and a pointer column whose recorded content no longer matches is left alone rather
// than pointed at whatever the ROM holds now.
func (e *Editor) PlanStructImport(
	d *Definition,
	content []byte,
) (result *InstallPlan, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_patch_struct_import",
			fault.Context{
				Path: d.Path,
			},
		)
	}()
	table, err := e.StructTable(d)
	if err != nil {
		return nil, err
	}
	lines := structDataLines(content)
	if len(lines) > table.Count {
		// Growing the table is its own decision, so the operator makes it first.
		return nil, fault.New(
			ErrStruct,
			"game.plan_patch_struct_import",
			fault.Context{
				Path:  d.Path,
				Field: "count",
				Range: &fault.Range{
					Length: len(lines),
					Size:   table.Count,
				},
			},
			nil,
		)
	}
	image := e.context.Capture()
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
	plan := &InstallPlan{
		definition: d.Path,
	}
	for index := range table.Count {
		at := table.Start + index*table.Size
		record := slices.Clone(image.Data[at : at+table.Size])
		if index >= len(lines) {
			// The pinned importer clears records the file does not name.
			record = make([]byte, table.Size)
		} else {
			cells := lines[index]
			for position, field := range table.Fields {
				if position+1 >= len(cells) {
					break
				}
				if err := importStructField(
					record,
					field,
					cells[position+1],
					image.Data,
				); err != nil {
					return nil, err
				}
			}
		}
		if slices.Equal(record, image.Data[at:at+table.Size]) {
			continue
		}
		if err := builder.Patch(owner, at, record); err != nil {
			return nil, err
		}
		plan.moves = append(plan.moves, InstallMove{
			Operation: index,
			Address:   at,
			Before:    slices.Clone(image.Data[at : at+table.Size]),
			After:     record,
			Size:      table.Size,
		})
	}
	if len(plan.moves) == 0 {
		return nil, fault.New(
			ErrStruct,
			"game.plan_patch_struct_import",
			fault.Context{
				Path: d.Path,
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

// structDataLines splits a data file into one cell list per record.
func structDataLines(content []byte) [][]string {
	var lines [][]string
	for line := range strings.SplitSeq(string(content), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, strings.Split(line, "\t"))
	}
	return lines
}

// importStructField writes one cell into a record. A pointer cell may carry the
// content it expects to find behind the pointer; a mismatch leaves the field as it is,
// which is how the pinned importer avoids resurrecting an uninstalled pointer.
func importStructField(
	record []byte,
	field StructField,
	cell string,
	data []byte,
) error {
	valueText, expectedText, guarded := strings.Cut(
		strings.TrimSpace(cell),
		"=",
	)
	value, err := comboValueEmpty(valueText)
	if err != nil {
		return fault.New(
			ErrStruct,
			"game.plan_patch_struct_import",
			fault.Context{
				Field: cell,
			},
			err,
		)
	}
	if field.Type == "P" && guarded {
		expected, err := comboValueEmpty(expectedText)
		if err != nil {
			return fault.New(
				ErrStruct,
				"game.plan_patch_struct_import",
				fault.Context{
					Field: cell,
				},
				err,
			)
		}
		target := toOffset(int(value))
		if !gba.Within(data, target, 4) ||
			binary.LittleEndian.Uint32(data[target:]) != expected {
			return nil
		}
	}
	content := structFieldBytes(record, field, value)
	copy(record[field.Offset:], content)
	return nil
}

// comboValueEmpty reads a hexadecimal cell, treating an empty one as zero.
func comboValueEmpty(text string) (uint32, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	return comboValue(text)
}
