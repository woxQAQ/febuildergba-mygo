package testutil

import (
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// NewAnimationFixture writes the battle animation list at the version's slot: two
// readable rows whose payloads are real streams, then a row of zeroes, which is where
// the scan stops. It also writes an item-or-weapon list and points one class record's
// animation word at it, so the whole chain from a class to a list number is exercised.
//
// Addresses come from the version files the domain reads, not from the domain itself.
func NewAnimationFixture(version string) *FixtureBuilder {
	var f *FixtureBuilder
	var slot, classStride, classWord int
	switch version {
	case versionFE8U:
		f = NewMinimalFE8U()
		slot, classStride, classWord = 0x59BD8, 84, 52
	case versionFE8J:
		f = NewMinimalFE8J()
		slot, classStride, classWord = 0x5A97C, 84, 52
	case versionFE7U:
		f = NewMinimalFE7U()
		slot, classStride, classWord = 0x541F4, 84, 52
	case versionFE7J:
		f = NewMinimalFE7J()
		slot, classStride, classWord = 0x549DC, 84, 52
	case versionFE6:
		f = NewMinimalFE6()
		slot, classStride, classWord = 0x4B0F8, 72, 48
	default:
		panic("unsupported animation fixture")
	}
	const (
		table     = 0x1D0000
		section   = 0x1D1000
		frame     = 0x1D2000
		rightward = 0x1D3000
		leftward  = 0x1D4000
		palette   = 0x1D5000
		spList    = 0x1D8000
		classBase = 0x204000
	)
	f.MarkPosition("animation_list", slot)
	f.MarkPosition("animation_rows", table)
	f.MarkPosition("animation_section", section)
	f.MarkPosition("animation_frame", frame)
	f.MarkPosition("animation_right", rightward)
	f.MarkPosition("animation_left", leftward)
	f.MarkPosition("animation_palette", palette)
	f.MarkPosition("animation_sp", spList)
	f.WritePointer(slot, table)

	// The section table addresses the decoded frame data by mode; the values only have to
	// be offsets inside it.
	for mode := range 12 {
		f.WriteU32(section+mode*4, uint32(mode*16)) // #nosec G115 -- a fixture's own offset.
	}
	writeStream := func(at int, payload []byte) {
		encoded, err := gba.CompressLZ77(payload)
		if err != nil {
			panic("animation fixture stream: " + err.Error())
		}
		f.WriteAt(at, encoded)
	}
	writeStream(frame, make([]byte, 0x40))
	writeStream(rightward, []byte{0x01, 0x02, 0x03, 0x04})
	writeStream(leftward, []byte{0x05, 0x06, 0x07, 0x08})
	writeStream(palette, make([]byte, 32))

	writeRow := func(index int, name string) {
		at := table + index*32
		f.WriteAt(at, []byte(name))
		f.WritePointer(at+12, section)
		f.WritePointer(at+16, frame)
		f.WritePointer(at+20, rightward)
		f.WritePointer(at+24, leftward)
		f.WritePointer(at+28, palette)
	}
	writeRow(0, "lorm_sp1")
	writeRow(1, "lorf_sw1")

	// The list a class names: one item row and one weapon-type row, then a zero word.
	// A row stores the item or weapon type in the low byte, its selector in the next,
	// and a one-based animation number in the high halfword.
	f.WriteU32(spList, 0x00010022)
	f.WriteU32(spList+4, 0x00020103)
	f.WriteU32(spList+8, 0)
	// Class 1 reaches the list; class 0 names nothing.
	f.WritePointer(classBase+classStride+classWord, spList)
	return f
}
