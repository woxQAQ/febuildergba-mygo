package patch

import (
	"encoding/binary"
	"image"
	"image/color"
	"slices"
)

// bankColours is the number of colors one 4bpp palette bank holds. Entry zero of
// every bank is the transparent color, so a bank names fifteen others.
const bankColours = 16

// encodeBanks quantises a picture into per-tile palette banks. A slot with more
// than one palette row shows a picture through a tile map whose entries carry the
// bank, so every 8x8 tile has to name its colors inside one bank. A tile takes
// the first bank that already holds all of them, otherwise a new bank starts; a
// tile whose colors do not fit in one bank is refused rather than silently
// remapped.
func encodeBanks(
	source image.Image,
	banks int,
) (palette, tiles, entries []byte, err error) {
	if banks < 1 || banks > 16 {
		return nil, nil, nil, ErrImage
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	cell := make([]color.NRGBA, 0, 8*8)
	used := make([]color.NRGBA, 0, bankColours-1)
	palettes := make([][]color.NRGBA, 0, banks)
	tileBanks := make([]int, 0, width/8*(height/8))
	tiles = make([]byte, 0, width*height/2)
	for y := 0; y < height; y += 8 {
		for x := 0; x < width; x += 8 {
			cell, used = cell[:0], used[:0]
			for dy := range 8 {
				for dx := range 8 {
					pixel := bgr555Pixel(
						source.At(bounds.Min.X+x+dx, bounds.Min.Y+y+dy),
					)
					cell = append(cell, pixel)
					if pixel.A != 0 && !slices.Contains(used, pixel) {
						used = append(used, pixel)
					}
				}
			}
			if len(used) >= bankColours {
				return nil, nil, nil, ErrImage
			}
			bank := -1
			for index, row := range palettes {
				if rowHolds(row, used) {
					bank = index
					break
				}
			}
			if bank < 0 {
				if len(palettes) >= banks {
					return nil, nil, nil, ErrImage
				}
				palettes = append(palettes, slices.Clone(used))
				bank = len(palettes) - 1
			}
			packed, err := packTile(cell, palettes[bank])
			if err != nil {
				return nil, nil, nil, err
			}
			tiles = append(tiles, packed...)
			tileBanks = append(tileBanks, bank)
		}
	}
	palette = make([]byte, banks*bankColours*2)
	for index, row := range palettes {
		for slot, pixel := range row {
			binary.LittleEndian.PutUint16(
				palette[index*bankColours*2+(slot+1)*2:],
				packBGR555(pixel),
			)
		}
	}
	return palette, tiles, mapEntries(tileBanks), nil
}

// bgr555Pixel converts one source pixel to the color a BGR555 entry holds,
// keeping transparency.
func bgr555Pixel(raw color.Color) color.NRGBA {
	_, _, _, alpha := raw.RGBA()
	if alpha == 0 {
		return color.NRGBA{}
	}
	pixel := color.NRGBAModel.Convert(raw).(color.NRGBA)
	return color.NRGBA{
		R: expandChannel(pixel.R),
		G: expandChannel(pixel.G),
		B: expandChannel(pixel.B),
		A: 255,
	}
}

// expandChannel quantises one channel to five bits and expands it again, which is
// what the displayed color is.
func expandChannel(value uint8) uint8 {
	quantised := (uint16(value)*31 + 127) / 255
	return uint8(quantised<<3 | quantised>>2) // #nosec G115 -- five bits.
}

// rowHolds reports whether a bank already names every color a tile uses.
func rowHolds(row, used []color.NRGBA) bool {
	for _, pixel := range used {
		if !slices.Contains(row, pixel) {
			return false
		}
	}
	return true
}

// packBGR555 spells one color the way a palette entry stores it.
func packBGR555(pixel color.NRGBA) uint16 {
	quantise := func(v uint8) uint16 {
		return (uint16(v)*31 + 127) / 255
	}
	return quantise(pixel.R) | quantise(pixel.G)<<5 | quantise(pixel.B)<<10
}

// packTile writes one 8x8 cell as 32 bytes of 4bpp indices into its bank.
func packTile(cell, bank []color.NRGBA) ([]byte, error) {
	packed := make([]byte, 32)
	for index, pixel := range cell {
		var slot byte
		if pixel.A != 0 {
			found := slices.Index(bank, pixel)
			if found < 0 {
				return nil, ErrImage
			}
			slot = byte(
				found + 1,
			) // #nosec G115 -- a bank names fifteen colors.
		}
		packed[index/2] |= slot << ((index % 2) * 4)
	}
	return packed, nil
}
