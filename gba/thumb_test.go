package gba_test

import (
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// ldr builds an LDR halfword whose pool offset is words away from the aligned
// program counter.
func ldr(words int) uint16 {
	return 0x4800 | uint16(
		words&0xFF,
	) // #nosec G115 -- an 8-bit immediate field
}

// TestLiteralsReadsThePoolWord covers the shape of the scan: a load names the
// word it reads, and the pool word is returned uninterpreted.
func TestLiteralsReadsThePoolWord(t *testing.T) {
	data := make([]byte, 0x40)
	// At 0x10: LDR with immediate 1 -> pool at ((0x10+4)&~3) + 4 = 0x18.
	data[0x10] = byte(ldr(1) & 0xFF)
	data[0x11] = byte(ldr(1) >> 8)
	data[0x18] = 0x34
	data[0x19] = 0x12
	data[0x1A] = 0x08
	literals := gba.Literals(data, 0, len(data))
	if len(literals) != 1 {
		t.Fatalf("literals: %+v", literals)
	}
	literal := literals[0]
	if literal.Instruction != 0x10 || literal.Pool != 0x18 {
		t.Fatalf("literal: %+v", literal)
	}
	if literal.Value != 0x081234 {
		t.Fatalf("value: %#x", literal.Value)
	}
}

// TestLiteralsSkipsBranchPairsAndOutOfRangePools covers the two boundaries the
// pinned scan keeps: a two-halfword branch is skipped whole, and a load whose
// pool lies outside the image names nothing.
func TestLiteralsSkipsBranchPairsAndOutOfRangePools(t *testing.T) {
	data := make([]byte, 0x40)
	// A branch with link at 0x10; its second halfword looks like a load.
	data[0x10] = 0x00
	data[0x11] = 0xE8
	second := ldr(0)
	data[0x12] = byte(second & 0xFF)
	data[0x13] = byte(second >> 8)
	// At 0x20 a load whose immediate points past the end of the image.
	far := ldr(0x40)
	data[0x20] = byte(far & 0xFF)
	data[0x21] = byte(far >> 8)
	literals := gba.Literals(data, 0, len(data))
	if len(literals) != 0 {
		t.Fatalf("literals: %+v", literals)
	}
}
