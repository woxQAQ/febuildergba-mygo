package ea

// Language selects the event code table, matching the assembler's -language
// switch. Data directives assemble under any language; an empty language leaves
// only those, so a payload that writes event scripts needs its game.
type Language string

const (
	LanguageFE6 Language = "FE6"
	LanguageFE7 Language = "FE7"
	LanguageFE8 Language = "FE8"
)

// codeParam is one value a code carries: where it lands in the code's bytes and
// whether it is written as a pointer.
type codeParam struct {
	offset  int
	size    int
	pointer bool
}

// eventCode is one Event Assembler code template: the opcode stored in the first
// two bytes, the bytes the code occupies, and the values it carries. A repeatable
// code writes one copy per group of values, which is how ASMC takes several
// routine addresses.
type eventCode struct {
	id     int
	size   int
	params []codeParam
	repeat bool
}

// value is a carried value that is not a pointer.
func value(offset, size int) codeParam {
	return codeParam{
		offset: offset,
		size:   size,
	}
}

// pointer is a carried value written as a ROM pointer.
func pointer(offset, size int) codeParam {
	return codeParam{
		offset:  offset,
		size:    size,
		pointer: true,
	}
}

// eventCodes holds the codes the vendored tree writes, with the layouts the
// Event Assembler language raws give them (ASM Code.txt, Memory manipulation.txt,
// Stall.txt, Change music.txt, End of event.txt, Event ID manipulation.txt).
var eventCodes = map[Language]map[string]eventCode{
	LanguageFE6: {
		"ASMC": {
			id:   0x17,
			size: 8,
			params: []codeParam{
				pointer(4, 4),
			},
			repeat: true,
		},
		"ENDA": {
			id:   0x06,
			size: 8,
		},
		"SOUN": {
			id:   0x3C,
			size: 8,
			params: []codeParam{
				value(4, 4),
			},
		},
		"STAL": {
			id:   0x02,
			size: 8,
			params: []codeParam{
				value(4, 4),
			},
			repeat: true,
		},
		"EVBIT_MODIFY": {
			id:   0x1020,
			size: 4,
			params: []codeParam{
				value(2, 2),
			},
		},
	},
	LanguageFE7: {
		"ASMC": {
			id:   0x3E,
			size: 8,
			params: []codeParam{
				pointer(4, 4),
			},
			repeat: true,
		},
		"ENDA": {
			id:   0x0A,
			size: 8,
		},
		"SOUN": {
			id:   0x7F,
			size: 4,
			params: []codeParam{
				value(2, 2),
			},
		},
		"STAL": {
			id:   0x02,
			size: 4,
			params: []codeParam{
				value(2, 2),
			},
			repeat: true,
		},
		"EVBIT_MODIFY": {
			id:   0x1020,
			size: 4,
			params: []codeParam{
				value(2, 2),
			},
		},
	},
	LanguageFE8: {
		"ASMC": {
			id:   0xD40,
			size: 8,
			params: []codeParam{
				pointer(4, 4),
			},
			repeat: true,
		},
		"ENDA": {
			id:   0x120,
			size: 4,
		},
		"SVAL": {
			id:   0x540,
			size: 8,
			params: []codeParam{
				value(2, 2),
				value(4, 4),
			},
		},
		"SETVAL": {
			id:   0x540,
			size: 8,
			params: []codeParam{
				value(2, 2),
				value(4, 4),
			},
		},
		"SOUN": {
			id:   0x1620,
			size: 4,
			params: []codeParam{
				value(2, 2),
			},
		},
		"STAL": {
			id:   0xE20,
			size: 4,
			params: []codeParam{
				value(2, 2),
			},
			repeat: true,
		},
		"EVBIT_MODIFY": {
			id:   0x1020,
			size: 4,
			params: []codeParam{
				value(2, 2),
			},
		},
	},
}

// lookupCode finds the template for a statement under the payload's language.
func (o Options) lookupCode(name string) (eventCode, bool) {
	if o.Language == "" {
		return eventCode{}, false
	}
	code, ok := eventCodes[o.Language][name]
	return code, ok
}

// copies reports how many times the code repeats for a number of values.
func (c eventCode) copies(count int) int {
	if len(c.params) == 0 {
		return 1
	}
	return count / len(c.params)
}

// encode writes one code, one copy per group of values.
func (c eventCode) encode(values []int64) []byte {
	copies := c.copies(len(values))
	data := make([]byte, 0, c.size*copies)
	for copyIndex := range copies {
		block := make([]byte, c.size)
		// #nosec G115 -- the opcode occupies the two bytes it is written into.
		block[0] = byte(c.id)
		// #nosec G115 -- the high byte of the same opcode.
		block[1] = byte(c.id >> 8)
		for paramIndex, param := range c.params {
			index := copyIndex*len(c.params) + paramIndex
			if index >= len(values) {
				break
			}
			carried := values[index]
			if param.pointer {
				carried |= pointerBase
			}
			for offset := range param.size {
				block[param.offset+offset] = byte( // #nosec G115 -- one byte per step.
					carried >> (8 * offset),
				)
			}
		}
		data = append(data, block...)
	}
	return data
}
