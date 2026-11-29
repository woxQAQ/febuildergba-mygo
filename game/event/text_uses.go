package event

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/game/text"
)

// TextUse names the script operand source in the shared text usage list.
const TextUse = "event_script"

// TextUses indexes confirmed direct text operands from chapter entries, static
// calls, the independent world-map directory and native quote scripts. Aliases retain their entry
// context; repeated visits to the same operand within that context collapse.
// Dynamic operands, opaque instructions, damaged entries and scan limits leave
// useful partial results. No script or ASM callback is executed.
func (s *Editor) TextUses(id uint16) ([]text.Use, bool) {
	s.Refresh()
	if s.context.Validate(s.image.Data) != nil {
		return nil, false
	}
	if s.textUses == nil {
		s.indexTextUses()
	}
	return slices.Clone(s.textUses[id]), s.textUsesComplete
}

// TextOperand is a confirmed direct text ID at one named instruction field.
type TextOperand struct {
	Field string
	ID    uint16
}

func scriptTextOperands(row scriptRow) ([]TextOperand, bool) {
	if row.definition == nil || row.instruction.Op == ScriptASM {
		return nil, false
	}
	var result []TextOperand
	complete := true
	for _, field := range row.definition.fields {
		if field.Target != ScriptTextTarget {
			continue
		}
		value := field.value(row.instruction.Raw)
		if field.isIndirect(value) || value < 0 || value > 0xFFFF {
			complete = false
			continue
		}
		if value != 0 {
			// #nosec G115 -- Direct text operands were bounded above.
			result = append(
				result,
				TextOperand{
					Field: field.ID,
					ID:    uint16(value),
				},
			)
		}
	}
	return result, complete
}

// TextOperands reads confirmed fields even in a partial, read-only script.
// Reading a reference never grants permission to modify the instruction.
func (d *ScriptDraft) TextOperands(index int) []TextOperand {
	if index < 0 || index >= len(d.rows) {
		return nil
	}
	result, _ := scriptTextOperands(d.rows[index])
	return result
}

func (s *Editor) indexTextUses() {
	s.textUses = make(map[uint16][]text.Use)
	seen := make(map[text.Use]bool)
	incomplete := false
	// Bound the combined query as well as each existing script graph walk.
	s.textUsesComplete = s.walkScriptRows(
		func(chapter int, entry ScriptEntry, row scriptRow) {
			operands, complete := scriptTextOperands(row)
			if !complete {
				incomplete = true
			}
			for _, operand := range operands {
				use := text.Use{
					Kind:    TextUse,
					ID:      chapter,
					Field:   operand.Field,
					Pointer: entry.Pointer,
					Address: row.instruction.Address,
					Source:  entry.Source,
				}
				if chapter == QuoteScripts {
					use.Record = entry.Record
				}
				if !seen[use] {
					seen[use] = true
					s.textUses[operand.ID] = append(s.textUses[operand.ID], use)
				}
			}
		},
	)
	s.textUsesComplete = s.textUsesComplete && !incomplete
}
