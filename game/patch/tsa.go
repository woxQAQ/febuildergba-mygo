package patch

import "encoding/binary"

// headerMapMargin is the two columns the pinned writer leaves out of a tile map
// it stores in the header form. Entries there keep whatever the ROM held.
const headerMapMargin = 2

// headerRowStride is the tile index step between header-form rows. The pinned
// reader and writer both fold the row width, the margin and a fixed 0x42 into
// this step, so rows are 32 tile indices apart in every picture.
const headerRowStride = 32

// plainToHeaderMap stores a plain tile map in the header form the FE8J 32-bit
// routine reads: a two-byte header with the covered extent, then the rows from
// the bottom up, each carrying every column but the margin.
func plainToHeaderMap(entries []byte, width, height int) []byte {
	columns := width/8 - headerMapMargin
	rows := height / 8
	if columns < 1 || rows < 1 {
		return nil
	}
	headerx, headery := columns-1, rows-1
	size := 2 + (headerx+1)*(headery+1)*2
	out := make([]byte, size)
	// #nosec G115 -- the extent is bounded by the picture's own size.
	out[0], out[1] = byte(headerx), byte(headery)
	at, to := 0, 2+(headery*(headerx+1))*2
	if to > size {
		return out
	}
	for row := 0; row <= headery; row++ {
		start := to
		for column := 0; column <= headerx; column++ {
			if at+1 >= len(entries) {
				return out
			}
			copy(out[to:], entries[at:at+2])
			at += 2
			to += 2
		}
		// Rows are stored bottom up: the row above starts one stored row before
		// this one, and the source moves past the margin columns it does not hold.
		at += headerMapMargin * 2
		to = start - (headerx+1)*2
	}
	return out
}

// headerToPlainMap reads the header form back into the tile grid the picture is
// drawn on. Entries the header does not cover stay zero.
func headerToPlainMap(entries []byte, width, height int) []uint16 {
	tiles := make([]uint16, width/8*(height/8))
	if len(entries) < 2 {
		return tiles
	}
	headerx, headery := int(entries[0]), int(entries[1])
	if headerx > 32 || headery > 32 {
		return tiles
	}
	if headerx*headery > len(tiles) {
		tiles = make([]uint16, headerx*headery)
	}
	at := 2
	row := headery * headerRowStride
	if row >= len(tiles) {
		return tiles
	}
	for y := 0; y <= headery; y++ {
		start := row
		for x := 0; x <= headerx; x++ {
			if at+1 >= len(entries) || row >= len(tiles) {
				return tiles
			}
			tiles[row] = binary.LittleEndian.Uint16(entries[at:])
			at += 2
			row++
		}
		row = start - headerRowStride
	}
	return tiles
}

// mapEntries spells a tile map: the tiles in the order they are stored, in the
// palette bank each needs.
func mapEntries(banks []int) []byte {
	entries := make([]byte, len(banks)*2)
	for index, bank := range banks {
		// #nosec G115 -- a 10-bit tile index and a 4-bit bank.
		word := uint16(index&0x3FF) | uint16(bank&0xF)<<12
		binary.LittleEndian.PutUint16(entries[index*2:], word)
	}
	return entries
}
