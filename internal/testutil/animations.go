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
		starts := []int{0, 40, 64, 96}
		start := 96
		if mode < len(starts) {
			start = starts[mode]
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
	writeStream(leftward, fixtureOAMLeft())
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
	f.MarkPosition("animation_class0", classBase)
	f.MarkPosition("animation_class1", classBase+classStride)
	f.MarkPosition("animation_class0_word", classBase+classWord)
	f.MarkPosition("animation_class1_word", classBase+classStride+classWord)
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

// fixtureFrameData holds four frame records: two inside mode 0's range, one in mode 1's and
// one in mode 2's. The last names a different sprite list, so composition is visible.
func fixtureFrameData(sheetAt int) []byte {
	data := make([]byte, 128)
	write := func(at, oam int) {
		data[at+3] = 0x86
		// #nosec G115 -- a fixture's own offsets.
		binary.LittleEndian.PutUint32(data[at+4:], uint32(0x08000000+sheetAt))
		// #nosec G115 -- a fixture's own offsets.
		binary.LittleEndian.PutUint32(data[at+8:], uint32(oam))
	}
	write(4, 0)
	write(20, 0)
	write(44, 0)
	write(68, 24)
	data[3] = 0x85
	return data
}

// fixtureOAM holds two sprite lists: the first draws tile zero with palette group one at the
// canvas origin, the second tile one with group zero eight pixels to the right. Each list
// ends with a record whose first byte is one.
func fixtureOAM() []byte {
	oam := make([]byte, spriteSize*4)
	writeSprite(oam, 0, 0, 1, 0)
	oam[spriteSize] = 1
	writeSprite(oam, spriteSize*2, 1, 0, 8)
	oam[spriteSize*3] = 1
	return oam
}

// fixtureOAMLeft is the far side's stream: it draws tile one with group zero at the origin,
// so a drawing that uses it differs from one that uses the other stream.
func fixtureOAMLeft() []byte {
	oam := make([]byte, spriteSize*2)
	writeSprite(oam, 0, 1, 0, 0)
	oam[spriteSize] = 1
	return oam
}

// writeSprite writes one OAM record: a cell of the sheet, the palette group it draws with,
// and its place on the canvas.
func writeSprite(oam []byte, at, cell, group, x int) {
	// #nosec G115 -- a fixture's own cell, group and position.
	oam[at+4] = byte(cell)
	// #nosec G115 -- a fixture's own cell, group and position.
	oam[at+5] = byte(group << 4)
	// #nosec G115 -- a fixture's own cell, group and position.
	binary.LittleEndian.PutUint16(oam[at+6:], uint16(x-0x94))
	// The stored Y is signed, so the origin is written as its two's complement.
	binary.LittleEndian.PutUint16(oam[at+8:], 0xFFA8)
}

// fixturePalette is four sixteen-color groups. Group zero draws color one green and color two
// blue, and group one draws color one red, so a test can read which group a sprite selected
// and which group a palette exchange made it use.
func fixturePalette() []byte {
	palette := make([]byte, 128)
	binary.LittleEndian.PutUint16(palette[2:], 0x03E0)    // group zero, color one: green
	binary.LittleEndian.PutUint16(palette[2*2:], 0x7C00)  // group zero, color two: blue
	binary.LittleEndian.PutUint16(palette[32+2:], 0x001F) // group one, color one: red
	return palette
}

// spriteSize is one OAM record, restated here because the fixture writes it by field.
const spriteSize = 12

// NewAnimationMatrixFixture writes an animation whose one frame draws one eight-pixel sprite through
// an affine matrix, so a test can check what a rotation or a scale does to the picture. The sheet's
// first tile is split down the middle: its left half is color one and its right half color two,
// which is what makes a rotation visible.
func NewAnimationMatrixFixture(version string, matrix [4]int16, double bool) *FixtureBuilder {
	f := NewAnimationFixture(version)
	sheet := 0x1D9000
	// A full sheet: tile zero is split down the middle, its left half color one and its right half
	// color two, and every other tile is empty.
	tiles := make([]byte, 256*64/2)
	for row := range 8 {
		tiles[row*4+0] = 0x11
		tiles[row*4+1] = 0x11
		tiles[row*4+2] = 0x22
		tiles[row*4+3] = 0x22
	}
	encoded, err := gba.CompressLZ77(tiles)
	if err != nil {
		panic("matrix fixture sheet: " + err.Error())
	}
	f.WriteAt(sheet, encoded)

	oam := make([]byte, spriteSize*3)
	// One matrix record: slot one is written as the number after it, then the four parameters in the
	// engine's 8.8 fixed point.
	oam[0] = 2
	oam[2], oam[3] = 0xFF, 0xFF
	// The four parameters are stored as the two's complement words the engine reads.
	binary.LittleEndian.PutUint16(oam[4:], uint16(matrix[0]))  // #nosec G115 -- fixed point.
	binary.LittleEndian.PutUint16(oam[6:], uint16(matrix[1]))  // #nosec G115 -- fixed point.
	binary.LittleEndian.PutUint16(oam[8:], uint16(matrix[2]))  // #nosec G115 -- fixed point.
	binary.LittleEndian.PutUint16(oam[10:], uint16(matrix[3])) // #nosec G115 -- fixed point.
	// One sprite that uses it: square, rotation flag, and the matrix index in the last byte.
	// The sprite names that slot the way the records do: the slot shifted left by one.
	sprite := []byte{0, 0x01, 0, 2, 0, 0, 0x6C, 0xFF, 0xA8, 0xFF, 0, 0}
	if double {
		sprite[1] |= 0x02
	}
	copy(oam[spriteSize:], sprite)
	oam[spriteSize*2] = 1
	encoded, err = gba.CompressLZ77(oam)
	if err != nil {
		panic("matrix fixture oam: " + err.Error())
	}
	f.WriteAt(0x1D3000, encoded)
	f.WriteAt(0x1D4000, encoded)
	return f
}

// NewAnimationCastFixture writes an animation whose indirect attack motion holds a cast command, which
// is what the pinned editor reads to tell that a class can show a thrown or magic attack.
func NewAnimationCastFixture(version string) *FixtureBuilder {
	f := NewAnimationFixture(version)
	// Mode 5 gets a range of its own in the section table: the base fixture ends every mode from the
	// fifth onwards at the same offset, which leaves them empty.
	starts := []int{0, 40, 64, 96, 96, 112}
	for mode := range 12 {
		start := 112
		if mode < len(starts) {
			start = starts[mode]
		}
		f.WriteU32(0x1D1000+mode*4, uint32(start)) // #nosec G115 -- a fixture offset.
	}
	// Mode 5's range is then offsets 96 to 112, where a command record carries the cast byte.
	data := make([]byte, 128)
	write := func(at, oam int) {
		data[at+3] = 0x86
		binary.LittleEndian.PutUint32(data[at+4:], uint32(0x08000000+0x1D9000)) // #nosec G115 -- a fixture offset.
		binary.LittleEndian.PutUint32(data[at+8:], uint32(oam))                 // #nosec G115 -- a fixture offset.
	}
	write(4, 0)
	write(20, 0)
	write(44, 0)
	write(68, 24)
	// The cast command the check looks for, inside mode 5's range.
	data[96], data[99] = 0x05, 0x85
	data[100] = 0x01
	data[103] = 0x80
	encoded, err := gba.CompressLZ77(data)
	if err != nil {
		panic("cast fixture frame data: " + err.Error())
	}
	f.WriteAt(0x1D2000, encoded)
	return f
}
