package gba

// Literal is one PC-relative Thumb load and the word it reads. The pinned
// editor's reference search finds pointers this way, because code names most
// payloads through the literal pool rather than through a declared table.
type Literal struct {
	// Instruction is the offset of the LDR halfword; Pool is the word it reads.
	// Both are ROM offsets, so a caller can navigate to either.
	Instruction int
	Pool        int
	// Value is the word at Pool, uninterpreted.
	Value uint32
}

// ldrPCBase is the opcode mask and value of `LDR Rd, [PC, #imm]`, which reads a
// word four bytes past the aligned program counter.
const (
	ldrPCMask = 0xF800
	ldrPCBase = 0x4800
)

// Literals scans data[start:limit] for PC-relative Thumb loads and their pool
// words, following the pinned scan: every halfword is looked at, a two-halfword
// branch is skipped whole so its second half is not read as an instruction, and
// a load whose pool word falls outside the image is left out. The scan does not
// separate code from data, so callers filter Value; that is why a literal is
// evidence, not a declaration.
func Literals(data []byte, start, limit int) []Literal {
	if start < 0 {
		start = 0
	}
	start &^= 1
	if limit <= 0 || limit > len(data) {
		limit = len(data)
	}
	var literals []Literal
	for at := start; at+2 <= limit; {
		halfword := Uint16(data, at)
		if halfword&ldrPCMask == ldrPCBase {
			// The program counter reads four bytes past the instruction, and the
			// offset counts words from that aligned position.
			pool := ((at + 4) &^ 3) + int(halfword&0xFF)*4
			if Within(data, pool, 4) {
				literals = append(literals, Literal{
					Instruction: at,
					Pool:        pool,
					Value:       Uint32(data, pool),
				})
			}
			at += 2
			continue
		}
		if halfword&0xF800 == 0xE800 {
			// A branch with link is two halfwords; skipping both keeps the second
			// from being mistaken for an instruction.
			at += 4
			continue
		}
		at += 2
	}
	return literals
}
