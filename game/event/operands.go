package event

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
)

// OperandLimit bounds one operand enumeration. It matches the bound the text
// usage index uses, so both queries walk roughly the same amount of script.
const OperandLimit = 131072

// ScriptOperand is one confirmed operand the script index reached, named by the
// resource its field refers to rather than by the field's display name. Value is
// either a direct text ID or a native GBA address, depending on Target.
type ScriptOperand struct {
	Field  string
	Target ScriptTarget
	Value  int64
	// Address is the instruction holding the operand; Pointer is the entry root
	// that reached it.
	Address int
	Pointer int
	// Scope is the chapter ID, or WorldMapScripts / QuoteScripts for the
	// independent directories.
	Scope int
	// Record is the physical quote-table index, -1 outside quote scripts.
	Record int
	Source string
}

// OperandUses enumerates the operands with a confirmed resource contract, so a
// caller can check what a script names without walking scripts itself. A partial
// walk still returns what it read; complete reports whether the whole script
// graph was read.
func (s *Editor) OperandUses() (operands []ScriptOperand, complete bool) {
	s.Refresh()
	if s.context.Validate(s.image.Data) != nil {
		return nil, false
	}
	incomplete := false
	complete = s.walkScriptRows(
		func(scope int, entry ScriptEntry, row scriptRow) {
			values, rowComplete := scriptOperands(row)
			if !rowComplete {
				incomplete = true
			}
			for _, value := range values {
				operands = append(operands, ScriptOperand{
					Field:   value.field,
					Target:  value.target,
					Value:   value.value,
					Address: row.instruction.Address,
					Pointer: entry.Pointer,
					Scope:   scope,
					Record:  entry.Record,
					Source:  entry.Source,
				})
			}
		},
	)
	slices.SortFunc(operands, func(a, b ScriptOperand) int {
		if a.Address != b.Address {
			return a.Address - b.Address
		}
		return int(a.Target) - int(b.Target)
	})
	return operands, complete && !incomplete
}

// operandValue is one operand value read from an instruction's raw bytes.
type operandValue struct {
	field  string
	target ScriptTarget
	value  int64
}

// scriptOperands reads every field with a resource contract. An indirect operand
// holds a variable name rather than a value, so it is skipped and the row is
// reported incomplete instead of being guessed.
func scriptOperands(row scriptRow) ([]operandValue, bool) {
	if row.definition == nil || row.instruction.Op == ScriptASM {
		return nil, false
	}
	var result []operandValue
	complete := true
	for _, field := range row.definition.fields {
		if field.Target == ScriptNoTarget {
			continue
		}
		value := field.value(row.instruction.Raw)
		if field.isIndirect(value) {
			complete = false
			continue
		}
		if value == 0 {
			continue
		}
		result = append(result, operandValue{
			field:  field.ID,
			target: field.Target,
			value:  value,
		})
	}
	return result, complete
}

// walkScriptRows visits every instruction row of every script scope, and reports
// whether the whole graph was read. Accumulating the scopes here keeps the text
// index and the operand enumeration on the same traversal; a scope, entry and
// program that one of them skipped would otherwise silently disagree.
func (s *Editor) walkScriptRows(
	visit func(scope int, entry ScriptEntry, row scriptRow),
) bool {
	complete := true
	chapters := s.records.Table(records.Chapters)
	var scopes []int
	if chapters == nil || chapters.Err != nil {
		complete = false
	} else {
		for _, row := range chapters.Rows {
			scopes = append(scopes, row.ID)
		}
	}
	if s.WorldMapEventsAvailable() {
		scopes = append(scopes, WorldMapScripts)
	}
	if s.QuoteScriptsAvailable() {
		scopes = append(scopes, QuoteScripts)
	}
	remaining := OperandLimit
	for _, chapter := range scopes {
		if remaining <= 0 {
			return false
		}
		index, err := s.scriptIndex(chapter)
		if err != nil {
			complete = false
			continue
		}
		complete = complete && !index.partial
		for _, entry := range index.entries {
			// The directory owns world-map contexts independently of chapters.
			if chapter != WorldMapScripts && entry.WorldMap {
				continue
			}
			if entry.Err != nil {
				complete = false
				continue
			}
			// A cleared entry root is how an unused slot is recorded, so it is
			// skipped rather than counted as unread.
			if entry.Address == 0 {
				continue
			}
			program, ok := index.programs[entry.Address]
			if !ok {
				complete = false
				continue
			}
			complete = complete && program.Complete
			for _, row := range program.rows {
				remaining--
				if remaining < 0 {
					return false
				}
				visit(chapter, entry, row)
			}
		}
	}
	return complete
}
