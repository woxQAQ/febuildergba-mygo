package testutil

import (
	"encoding/binary"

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
		sheet     = 0x1D9000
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
	f.MarkPosition("animation_sheet", sheet)
	f.WritePointer(slot, table)

	// Two display modes address the decoded frame data: mode 0 holds two frames and mode 1
	// holds one, so a test can state where a range begins and ends.
	for mode := range 12 {
		start := 0
		switch {
		case mode == 1:
			start = 40
		case mode > 1:
			start = 64
		}
		f.WriteU32(section+mode*4, uint32(start)) // #nosec G115 -- a fixture's own offset.
	}
	writeStream := func(at int, payload []byte) {
		encoded, err := gba.CompressLZ77(payload)
		if err != nil {
			panic("animation fixture stream: " + err.Error())
		}
		f.WriteAt(at, encoded)
	}
	writeStream(sheet, fixtureSheet())
	writeStream(frame, fixtureFrameData(sheet))
	writeStream(rightward, fixtureOAM())
	writeStream(leftward, fixtureOAM())
	writeStream(palette, fixturePalette())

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

// fixtureSheet is a 256×64 four-bit tile sheet: tile zero is color one, tile one is color
// two, and the rest is transparent, so a test can say which tile a sprite drew.
func fixtureSheet() []byte {
	sheet := make([]byte, 256*64/2)
	for at := range 32 {
		sheet[at] = 0x11
		sheet[32+at] = 0x22
	}
	return sheet
}

// fixtureFrameData holds three frame records: two inside mode 0's range and one inside
// mode 1's. Each names the sheet and the start of its sprites.
func fixtureFrameData(sheetAt int) []byte {
	data := make([]byte, 64)
	write := func(at int) {
		data[at+3] = 0x86
		// #nosec G115 -- a fixture's own offsets.
		binary.LittleEndian.PutUint32(data[at+4:], uint32(0x08000000+sheetAt))
		binary.LittleEndian.PutUint32(data[at+8:], 0)
	}
	write(4)
	write(20)
	write(44)
	data[0] = 0x00
	data[1] = 0x00
	data[2] = 0x00
	data[3] = 0x85
	return data
}

// fixtureOAM is one sprite at the canvas origin, drawing tile zero with palette group one,
// followed by the end of the list.
func fixtureOAM() []byte {
	oam := make([]byte, spriteSize*2)
	oam[1] = 0x00                                          // square, no rotation
	oam[3] = 0x00                                          // one tile, no flip
	oam[4] = 0x00                                          // sheet cell 0,0
	oam[5] = 0x10                                          // palette group one
	binary.LittleEndian.PutUint16(oam[6:], uint16(0xFF6C)) // -0x94: the canvas origin
	binary.LittleEndian.PutUint16(oam[8:], uint16(0xFFA8)) // -0x58
	oam[spriteSize] = 1
	return oam
}

// fixturePalette is four sixteen-color groups: group one draws color one in red, so a
// test can see which group a sprite selected.
func fixturePalette() []byte {
	palette := make([]byte, 128)
	binary.LittleEndian.PutUint16(palette[32+2:], 0x001F)
	binary.LittleEndian.PutUint16(palette[2:], 0x03E0)
	return palette
}

// spriteSize is one OAM record, restated here because the fixture writes it by field.
const spriteSize = 12
