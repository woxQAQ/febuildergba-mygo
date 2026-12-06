package animation

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// The pinned editor also exchanges one battle animation as a serialized stream plus the files it
// names: the decompressed frame dump, and one PNG per tile sheet. The stream holds the section
// table and the three uncompressed payload streams, so an import is a byte mapping rather than the
// reconstruction the text form needs. See docs/reference/animations.md.
const (
	// sheetColumns is how many eight-pixel columns a sheet PNG holds: the 256-pixel tile area and
	// the column the pinned editor writes its palette ramp into.
	sheetColumns = sheetWidth/8 + 1
	// paletteMarkRows is how many rows of that column the ramp covers: eight bytes for each of the
	// four palette groups' two rows.
	paletteMarkRows = PaletteGroups * 2
	// nameField is the fixed-width name a stream carries.
	nameField = nameSize
	// sectionField is the section table's length inside the stream.
	sectionField = sectionSize
)

// ErrSerialized reports a stream the pinned layout cannot supply: a missing marker, a truncated
// array, or a payload whose length contradicts its own header.
var ErrSerialized = fault.Code{
	ID:   "game.animation_serialized",
	Kind: fault.InvalidData,
}

// SheetImage is one sheet PNG a serialized animation names.
type SheetImage struct {
	Name string
	PNG  []byte
}

// Serialized is one animation in the pinned editor's serialized form: the stream, the frame dump,
// and the sheet images the stream refers to by index.
type Serialized struct {
	Stream []byte
	// FrameData is the decompressed frame dump, with each frame record naming its sheet by index
	// rather than by address.
	FrameData []byte
	Sheets    []SheetImage
}

// ExportSerialize writes one record as the pinned editor's serialized form. The base name is the
// stream's file name without its extension, which the dump and the sheets are named after.
func ExportSerialize(data []byte, record Record, base string) (*Serialized, error) {
	renderer, err := NewRenderer(data, record)
	if err != nil {
		return nil, err
	}
	sheets := sheetAddresses(renderer)
	frameData := slices.Clone(renderer.frame)
	palette := slices.Clone(renderer.palette)
	if err := numberSheets(frameData, sheets); err != nil {
		return nil, err
	}
	serialized := &Serialized{
		FrameData: frameData,
	}
	for index, address := range sheets {
		sheet, err := renderer.sheet(0x08000000 + address)
		if err != nil {
			return nil, err
		}
		encoded, err := encodeSheet(sheet, palette)
		if err != nil {
			return nil, err
		}
		serialized.Sheets = append(serialized.Sheets, SheetImage{
			Name: fmt.Sprintf("%s Sheet %d.png", base, index+1),
			PNG:  encoded,
		})
	}
	stream, err := buildStream(record, renderer, base, serialized.Sheets, palette)
	if err != nil {
		return nil, err
	}
	serialized.Stream = stream
	return serialized, nil
}

// sheetAddresses lists the tile sheets a record's frames name, in the order the frames reach them,
// which is the order the stream's indices use.
func sheetAddresses(renderer *Renderer) []int {
	var sheets []int
	for _, frame := range framesOf(renderer.frame, 0, len(renderer.frame)) {
		at, ok := resolve(renderer.data, frame.Graphics)
		if !ok || slices.Contains(sheets, at) {
			continue
		}
		sheets = append(sheets, at)
	}
	return sheets
}

// numberSheets replaces each frame record's sheet address with that sheet's index.
func numberSheets(frameData []byte, sheets []int) error {
	for at := 0; at+12 <= len(frameData); {
		if frameData[at+3] != frameMark {
			at += 4
			continue
		}
		address := int(gba.Uint32(frameData, at+4))
		index := -1
		for position, sheet := range sheets {
			if 0x08000000+sheet == address {
				index = position
				break
			}
		}
		if index < 0 {
			return ErrSerialized
		}
		// #nosec G115 -- an index into the sheets the image holds.
		putUint32(frameData, at+4, uint32(index))
		at += 12
	}
	return nil
}

// encodeSheet writes one tile sheet as an indexed PNG: the four palette groups in the palette, the
// sheet's own pixels drawn with the first group, and the ramp the pinned editor reads.
func encodeSheet(sheet, palette []byte) ([]byte, error) {
	if len(sheet) < sheetWidth*sheetHeight/2 {
		return nil, ErrSerialized
	}
	width := sheetColumns * 8
	picture := image.NewPaletted(
		image.Rect(0, 0, width, sheetHeight),
		sheetPalette(palette),
	)
	for y := range sheetHeight {
		for x := range sheetWidth {
			picture.SetColorIndex(x, y, uint8(sheetIndex(sheet, x, y))) // #nosec G115 -- a four-bit index.
		}
	}
	// The ramp the pinned exporter leaves in the extra column: every four-bit value from zero
	// upwards, two pixels per byte, which is how its importer recognizes a sheet it wrote.
	ramp := 0
	for y := range paletteMarkRows {
		for x := sheetWidth; x < width; x += 2 {
			low := uint8(ramp & 0x0F)       // #nosec G115 -- a four-bit index.
			high := uint8(ramp >> 4 & 0x0F) // #nosec G115 -- a four-bit index.
			picture.SetColorIndex(x, y, low)
			picture.SetColorIndex(x+1, y, high)
			ramp++
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		return nil, fault.Wrap(err, "animation.encode_sheet", fault.Context{})
	}
	return out.Bytes(), nil
}

// sheetPalette builds the 256-entry palette of a sheet PNG: one entry per color of the four
// groups, then black, which is where the pinned exporter leaves the colors it does not use.
func sheetPalette(palette []byte) color.Palette {
	entries := make(color.Palette, 256)
	// Every entry has to hold a color: the pinned exporter blacks out the entries past the groups
	// it writes, and a PNG palette cannot carry a hole.
	for index := range entries {
		entries[index] = color.RGBA{
			A: 0xFF,
		}
	}
	for group := range PaletteGroups {
		for index := range 16 {
			at := group*32 + index*2
			if at+2 > len(palette) {
				continue
			}
			word := gba.Uint16(palette, at)
			entries[group*16+index] = color.RGBA{
				R: uint8(word&0x1F) << 3,     // #nosec G115 -- five bits shifted into a byte.
				G: uint8(word>>5&0x1F) << 3,  // #nosec G115 -- five bits shifted into a byte.
				B: uint8(word>>10&0x1F) << 3, // #nosec G115 -- five bits shifted into a byte.
				A: 0xFF,
			}
		}
	}
	return entries
}

// buildStream writes the serialized stream: the frame dump's name, one name per sheet, the record's
// name, the section table, and the three uncompressed payload streams.
func buildStream(
	record Record,
	renderer *Renderer,
	base string,
	sheets []SheetImage,
	palette []byte,
) ([]byte, error) {
	if record.Section < 0 {
		return nil, ErrSerialized
	}
	section := renderer.data[record.Section : record.Section+sectionField]
	right, err := renderer.hand(RightHand)
	if err != nil {
		return nil, err
	}
	left, err := renderer.hand(LeftHand)
	if err != nil {
		return nil, err
	}
	stream := slices.Clone(javaHeader)
	stream = appendName(stream, dumpName(base))
	stream = append(stream, filesClass...)
	stream = appendBig32(stream, len(sheets))
	stream = append(stream, listCountMark...)
	stream = appendBig32(stream, len(sheets))
	stream = append(stream, firstElement...)
	for index, sheet := range sheets {
		if index > 0 {
			stream = append(stream, elementMark...)
		}
		stream = appendName(stream, sheet.Name)
	}
	stream = append(stream, listEnd...)
	stream = append(stream, serializedName(record.Name)...)
	stream = append(stream, sectionsClass...)
	stream = appendBig32(stream, sectionField)
	stream = append(stream, section...)
	for _, payload := range [][]byte{right, left, palette} {
		stream = append(stream, byteArrayMark...)
		stream = append(stream, objectNumber(len(sheets))...)
		stream = appendBig32(stream, len(payload))
		stream = append(stream, payload...)
	}
	return stream, nil
}

// dumpName is the name the pinned layout gives the frame dump beside the stream.
func dumpName(base string) string {
	return base + " Frame Data.dmp"
}

// appendName writes one file name: its length as a big-endian halfword, then its bytes.
func appendName(stream []byte, name string) []byte {
	stream = append(stream, byte(len(name)>>8), byte(len(name))) // #nosec G115 -- a name fits a halfword.
	return append(stream, name...)
}

// appendBig32 writes one big-endian word, which is how the serialization frame counts and lengths
// are stored.
func appendBig32(stream []byte, value int) []byte {
	// #nosec G115 -- the values are file and array lengths.
	word := uint32(value)
	return append(stream,
		byte(word>>24&0xFF),
		byte(word>>16&0xFF),
		byte(word>>8&0xFF),
		byte(word&0xFF),
	)
}

// objectNumber is the handle the pinned exporter gives the three payload arrays: the constant it
// derives from the sheet count.
func objectNumber(sheets int) []byte {
	// #nosec G115 -- a sheet count times two fits a 24-bit handle.
	value := uint32(0x7E0000 + 8 + sheets*2)
	return []byte{byte(value >> 16 & 0xFF), byte(value >> 8 & 0xFF), byte(value & 0xFF)}
}

// serializedName stores the twelve-byte name the pinned layout holds: each group of four bytes
// written backwards, and the last byte cleared.
func serializedName(name string) []byte {
	field := make([]byte, nameField)
	copy(field, name)
	field[nameField-1] = 0
	out := make([]byte, nameField)
	for group := range 3 {
		for index := range 4 {
			out[group*4+index] = field[group*4+3-index]
		}
	}
	return out
}

// putUint32 writes one little-endian word.
func putUint32(data []byte, at int, value uint32) {
	data[at] = byte(value & 0xFF)
	data[at+1] = byte(value >> 8 & 0xFF)
	data[at+2] = byte(value >> 16 & 0xFF)
	data[at+3] = byte(value >> 24 & 0xFF)
}

// SerializedPayloads is what a serialized stream holds, once the files it names are read.
type SerializedPayloads struct {
	// Section is the twelve-offset section table, Right and Left the decompressed OAM streams, and
	// Palette the four groups of sixteen colors.
	Section []byte
	Right   []byte
	Left    []byte
	Palette []byte
	// FrameData is the frame dump, and Sheets the tile bytes each frame record indexes, decoded
	// from the PNGs the caller read.
	FrameData []byte
	Sheets    [][]byte
}

// ReadSerialize resolves a serialized stream and the files it names. The stream locates its arrays
// by the markers the pinned layout leaves between them, because that is how the pinned importer
// finds them; a stream whose markers or lengths do not hold up is refused rather than guessed at.
func ReadSerialize(stream, frameData []byte, sheets [][]byte) (*SerializedPayloads, error) {
	if len(frameData)%4 != 0 {
		return nil, ErrSerialized
	}
	payloads := &SerializedPayloads{
		FrameData: slices.Clone(frameData),
	}
	at := sectionStart(stream)
	if at < 0 {
		return nil, ErrSerialized
	}
	payloads.Section = slices.Clone(stream[at : at+sectionField])
	at += sectionField
	arrays, err := readArrays(stream[at:])
	if err != nil {
		return nil, err
	}
	payloads.Right, payloads.Left = arrays[0], arrays[1]
	payloads.Palette = arrays[2]
	if len(payloads.Right)%spriteSize != 0 || len(payloads.Left)%spriteSize != 0 {
		return nil, ErrSerialized
	}
	for _, sheet := range sheets {
		tiles, err := decodeSheet(sheet)
		if err != nil {
			return nil, err
		}
		payloads.Sheets = append(payloads.Sheets, tiles)
	}
	return payloads, nil
}

// sectionStart finds the section table: the pinned layout puts it after the last of the stream's
// own markers, which is the one that introduces an array of bytes.
func sectionStart(stream []byte) int {
	at := bytes.Index(stream, sectionsClass)
	if at < 0 {
		return -1
	}
	at += len(sectionsClass)
	if at+8 > len(stream) {
		return -1
	}
	length := int(gbaBig32(stream, at))
	if length != sectionField || at+4+length > len(stream) {
		return -1
	}
	return at + 4
}

// readArrays reads the three uncompressed byte arrays that follow the section table.
func readArrays(stream []byte) ([3][]byte, error) {
	var arrays [3][]byte
	at := 0
	for index := range 3 {
		if at+len(byteArrayMark) > len(stream) ||
			!bytes.Equal(stream[at:at+len(byteArrayMark)], byteArrayMark) {
			return arrays, ErrSerialized
		}
		at += len(byteArrayMark) + 3
		if at+4 > len(stream) {
			return arrays, ErrSerialized
		}
		length := int(gbaBig32(stream, at))
		at += 4
		if length < 0 || at+length > len(stream) {
			return arrays, ErrSerialized
		}
		arrays[index] = slices.Clone(stream[at : at+length])
		at += length
	}
	return arrays, nil
}

// decodeSheet reads one sheet PNG back into four-bit tile bytes. The image has to be indexed: a
// true-color sheet cannot say which palette index a pixel was, which is what the tiles store.
func decodeSheet(content []byte) ([]byte, error) {
	decoded, err := png.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, fault.Wrap(err, "animation.decode_sheet", fault.Context{})
	}
	paletted, ok := decoded.(*image.Paletted)
	if !ok {
		return nil, ErrSerialized
	}
	bounds := paletted.Bounds()
	if bounds.Dx() < sheetWidth || bounds.Dy() != sheetHeight {
		return nil, ErrSerialized
	}
	tiles := make([]byte, sheetWidth*sheetHeight/2)
	for y := range sheetHeight {
		for x := range sheetWidth {
			index := paletted.ColorIndexAt(bounds.Min.X+x, bounds.Min.Y+y)
			if index > 0x0F {
				return nil, ErrSerialized
			}
			setSheetIndex(tiles, x, y, int(index))
		}
	}
	return tiles, nil
}

// setSheetIndex writes one pixel of the tiled four-bit sheet, in the layout sheetIndex reads.
func setSheetIndex(sheet []byte, x, y, index int) {
	tile := (y/8)*(sheetWidth/8) + x/8
	at := tile*32 + (y%8)*4 + (x%8)/2
	if at >= len(sheet) {
		return
	}
	if x%2 == 0 {
		sheet[at] = sheet[at]&0xF0 | byte(index&0x0F) // #nosec G115 -- a four-bit index.
		return
	}
	sheet[at] = sheet[at]&0x0F | byte(index&0x0F)<<4 // #nosec G115 -- a four-bit index.
}

// gbaBig32 reads one big-endian word, which is how the serialization stores its lengths.
func gbaBig32(data []byte, at int) uint32 {
	if at+4 > len(data) {
		return 0
	}
	return uint32(data[at])<<24 | uint32(data[at+1])<<16 |
		uint32(data[at+2])<<8 | uint32(data[at+3])
}
