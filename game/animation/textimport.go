package animation

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// The text form holds composited frames rather than tile sheets, so importing one rebuilds the sheet
// and the sprites from the pictures. A pixel's index carries the palette group in its high nibble and
// the color in its low one, which is how the pinned editor keeps both through a composited image;
// the picture's palette holds the four groups. See docs/reference/animations.md.
const (
	// textSections is how many sections the pinned text form holds: modes 1 and 3 with their weapon
	// layer, then modes 5 to 12.
	textSections = 10
	// sheetCells is how many eight-pixel cells one tile sheet holds.
	sheetCells = (sheetWidth / 8) * (sheetHeight / 8)
	// textSprites bounds one import's sprite list, in the same terms the engine reads.
	textSprites = 1024
	// bodyColumns is how many eight-pixel columns a paired frame's body keeps: the weapon layer is
	// exported from column 30 onwards, so the body's own pixels there are lost with the format.
	bodyColumns = partnerX / 8
	// canvasColumns is how many columns the canvas holds.
	canvasColumns = CanvasWidth / 8
)

// ErrTextImport reports a text-form animation the importer cannot rebuild: a section count the
// format does not hold, an image that is not an indexed picture of the right size, colors that do
// not agree on one palette, or more blocks than a sheet holds.
var ErrTextImport = fault.Code{
	ID:   "game.animation_text_import",
	Kind: fault.InvalidData,
}

// TextFile is what a text-form animation holds once its files are read: the parsed script, and the
// images it names under the names the script uses.
type TextFile struct {
	Script *Script
	Images map[string][]byte
}

// TextPayloads is what one text-form animation rebuilds: the section table, the frame stream, the two
// OAM streams, the palette, and the tile sheet the frames draw from. The frame stream names the sheet
// by index; a plan fills in the address once it has appended the sheet.
type TextPayloads struct {
	Section   []byte
	FrameData []byte
	Right     []byte
	Left      []byte
	Palette   []byte
	Sheets    [][]byte
}

// ImportText rebuilds the payloads a text-form animation describes. Each eight-pixel block of a
// frame becomes one sprite per palette group it holds, so the picture comes back as it was drawn; the
// sprite layout is this importer's own, not the one the exported animation started with.
func ImportText(file TextFile) (*TextPayloads, error) {
	if file.Script == nil || len(file.Script.Blocks) != textSections {
		return nil, ErrTextImport
	}
	images := make(map[string]*image.Paletted, len(file.Images))
	palette, err := textPalette(file, images)
	if err != nil {
		return nil, err
	}
	payloads := &TextPayloads{
		Palette: palette,
	}
	atlas := &sheetAtlas{
		tiles: make([]byte, sheetWidth*sheetHeight/2),
		cells: make(map[string]int, sheetCells),
	}
	sprites := &spriteList{}
	frame := make([]byte, 0, 1024)
	section := make([]byte, SectionSlots*4)
	for position, block := range file.Script.Blocks {
		mode := blockMode(position)
		putUint32(section, mode*4, uint32(len(frame))) // #nosec G115 -- a frame stream length.
		body, err := frameStream(block, position < 2, file, images, atlas, sprites)
		if err != nil {
			return nil, err
		}
		frame = append(frame, body.body...)
		if !body.paired {
			continue
		}
		frame = append(frame, body.partner...)
		putUint32(section, (mode+1)*4, uint32(len(frame))) // #nosec G115 -- a frame stream length.
	}
	payloads.FrameData = frame
	payloads.Section = section
	payloads.Right = sprites.records
	payloads.Left, err = mirrorOAM(sprites.records)
	if err != nil {
		return nil, err
	}
	payloads.Sheets = [][]byte{atlas.tiles}
	return payloads, nil
}

// blockMode is the mode one section heads: the text form writes modes 1 and 3 with their weapon
// layer and then modes 5 to 12, so a section's position decides the mode it belongs to.
func blockMode(position int) int {
	if position < 2 {
		return position * 2
	}
	return position + 2
}

// textPalette reads the four palette groups from the first image and requires every other image to
// hold the same ones, because one animation has one palette.
func textPalette(file TextFile, images map[string]*image.Paletted) ([]byte, error) {
	var palette []byte
	for _, block := range file.Script.Blocks {
		for _, line := range block.Lines {
			if !line.Draws {
				continue
			}
			picture, err := textImage(file, images, line.Image)
			if err != nil {
				return nil, err
			}
			groups := paletteBytes(picture.Palette)
			if palette == nil {
				palette = groups
				continue
			}
			if !bytes.Equal(palette, groups) {
				return nil, ErrTextImport
			}
		}
	}
	if palette == nil {
		return nil, ErrTextImport
	}
	return palette, nil
}

// textImage decodes one image the script names, once, and checks it is a picture this importer can
// read: an indexed image of a canvas the format holds.
func textImage(
	file TextFile,
	images map[string]*image.Paletted,
	name string,
) (*image.Paletted, error) {
	if picture, ok := images[name]; ok {
		return picture, nil
	}
	content, ok := file.Images[name]
	if !ok {
		return nil, ErrTextImport
	}
	decoded, err := png.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, fault.Wrap(err, "animation.read_frame_image", fault.Context{
			Path: name,
		})
	}
	picture, ok := decoded.(*image.Paletted)
	if !ok {
		return nil, ErrTextImport
	}
	bounds := picture.Bounds()
	if bounds.Dy() != CanvasHeight ||
		(bounds.Dx() != WideWidth && bounds.Dx() != CanvasWidth) {
		return nil, ErrTextImport
	}
	images[name] = picture
	return picture, nil
}

// paletteBytes turns a picture's palette into the four groups the animation holds: sixteen colors per
// group, the first four groups of the picture, in the engine's five-bit words.
func paletteBytes(palette color.Palette) []byte {
	out := make([]byte, PaletteGroups*32)
	for group := range PaletteGroups {
		for index := range 16 {
			entry := group*16 + index
			if entry >= len(palette) {
				continue
			}
			red, green, blue, _ := palette[entry].RGBA()
			word := red>>11<<0 | green>>11<<5 | blue>>11<<10
			setUint16(out, group*32+index*2, uint16(word)) // #nosec G115 -- a five-bit word.
		}
	}
	return out
}

// stream is one section's contribution: the body's records and, for a paired section, the weapon
// layer's.
type stream struct {
	body    []byte
	partner []byte
	paired  bool
}

// frameStream writes one section's records. A paired section writes the same commands into both
// streams, because the engine plays both modes from the same script, and each frame's sprite list
// lives in the one OAM stream at its own offset.
func frameStream(
	block ScriptBlock,
	paired bool,
	file TextFile,
	images map[string]*image.Paletted,
	atlas *sheetAtlas,
	sprites *spriteList,
) (stream, error) {
	out := stream{
		paired: paired,
	}
	for _, line := range block.Lines {
		if !line.Draws {
			word := line.Command
			out.body = appendWord(out.body, word)
			if paired {
				out.partner = appendWord(out.partner, word)
			}
			continue
		}
		picture, err := textImage(file, images, line.Image)
		if err != nil {
			return stream{}, err
		}
		columns := canvasColumns
		if paired {
			columns = bodyColumns
		}
		bodyOffset, err := sprites.add(atlas, picture, 0, columns)
		if err != nil {
			return stream{}, err
		}
		out.body = appendFrame(out.body, line.Wait, bodyOffset)
		if !paired {
			continue
		}
		partnerOffset, err := sprites.add(atlas, picture, partnerX, canvasColumns)
		if err != nil {
			return stream{}, err
		}
		out.partner = appendFrame(out.partner, line.Wait, partnerOffset)
	}
	out.body = append(out.body, termMark, 0, 0, 0)
	if paired {
		out.partner = append(out.partner, termMark, 0, 0, 0)
	}
	return out, nil
}

// appendFrame writes one frame record. The sheet is named by index zero because the import holds one
// sheet; a plan replaces that index with the address it appended at.
func appendFrame(stream []byte, wait, oam int) []byte {
	stream = append(stream,
		byte(wait&0xFF),    // #nosec G115 -- a halfword field.
		byte(wait>>8&0xFF), // #nosec G115 -- a halfword field.
		0,                  // the sheet index a plan fills in
		frameMark,
	)
	stream = append(stream, 0, 0, 0, 0)
	return appendUint32(stream, uint32(oam)) // #nosec G115 -- an OAM stream offset.
}

// appendWord writes one command record.
func appendWord(stream []byte, word uint32) []byte {
	return appendUint32(stream, word)
}

// spriteList collects the OAM records one import writes. Every frame's list ends with the record that
// tells the engine the list is done.
type spriteList struct {
	records []byte
}

// add writes one layer's sprites and reports where its list starts.
func (l *spriteList) add(
	atlas *sheetAtlas,
	picture *image.Paletted,
	layerX, columns int,
) (int, error) {
	offset := len(l.records)
	blocks := canvasBlocks(picture, layerX, columns)
	for _, block := range blocks {
		cell, err := atlas.cell(block.indices)
		if err != nil {
			return 0, err
		}
		// #nosec G115 -- a cell index into a 32×8 grid.
		cellIndex := byte(cell)
		// #nosec G115 -- the palette group is a four-bit value.
		group := byte(block.group << 4)
		l.records = append(l.records,
			0, 0, 0, 0,
			cellIndex,
			group,
		)
		// The record stores the position relative to the canvas origin the renderer adds back.
		l.records = append(l.records, signedHalf(block.x-originX)...)
		l.records = append(l.records, signedHalf(block.y-originY)...)
		l.records = append(l.records, 0, 0)
	}
	if len(l.records)/spriteSize > textSprites {
		return 0, ErrTextImport
	}
	// The end of the list, which the engine reads as "no more sprites".
	l.records = append(l.records, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	return offset, nil
}

// block is one eight-pixel square of a frame that holds pixels of one palette group.
type block struct {
	x       int
	y       int
	group   int
	indices []uint8
}

// canvasBlocks splits one layer of a picture into the eight-pixel squares it draws, one per palette
// group it holds: a sprite selects one group, so a square that mixes groups becomes one sprite per
// group, each transparent where the other group's pixels are.
func canvasBlocks(picture *image.Paletted, layerX, columns int) []block {
	bounds := picture.Bounds()
	var blocks []block
	for cellY := range CanvasHeight / 8 {
		for cellX := range columns {
			indices := make([]uint8, 64)
			groups := make(map[int]bool, PaletteGroups)
			for y := range 8 {
				for x := range 8 {
					index := textPixel(bounds, picture, layerX+cellX*8+x, cellY*8+y)
					if index == 0 {
						continue
					}
					indices[y*8+x] = index
					groups[int(index>>4&0x0F)] = true
				}
			}
			if len(groups) == 0 {
				continue
			}
			for group := range PaletteGroups {
				if !groups[group] {
					continue
				}
				one := make([]uint8, 64)
				for at, index := range indices {
					if int(index>>4&0x0F) != group {
						continue
					}
					one[at] = index & 0x0F
				}
				blocks = append(blocks, block{
					x:       layerX + cellX*8,
					y:       cellY * 8,
					group:   group,
					indices: one,
				})
			}
		}
	}
	return blocks
}

// textPixel reads one pixel of a layer as the group-and-color byte the picture holds. A pixel outside
// the picture, or one that holds no color, draws nothing.
func textPixel(bounds image.Rectangle, picture *image.Paletted, x, y int) uint8 {
	if x < bounds.Min.X || y < bounds.Min.Y ||
		x >= bounds.Max.X || y >= bounds.Max.Y {
		return 0
	}
	index := picture.ColorIndexAt(x, y)
	if index == 0 || index >= PaletteGroups*16 {
		return 0
	}
	return index
}

// sheetAtlas builds the tile sheet: one cell per distinct eight-pixel square, in the order the frames
// reach them.
type sheetAtlas struct {
	tiles []byte
	cells map[string]int
}

// cell reports the cell one square occupies, adding it when it is new.
func (a *sheetAtlas) cell(indices []uint8) (int, error) {
	key := string(indices)
	if cell, ok := a.cells[key]; ok {
		return cell, nil
	}
	if len(a.cells) >= sheetCells {
		return 0, ErrTextImport
	}
	cell := len(a.cells)
	a.cells[key] = cell
	for y := range 8 {
		for x := range 8 {
			setSheetIndex(a.tiles, (cell%32)*8+x, (cell/32)*8+y, int(indices[y*8+x]))
		}
	}
	return cell, nil
}

// mirrorOAM derives the far side's stream from the near side's, as the pinned editor does: each sprite
// is flipped horizontally and placed where the mirror of its own width puts it.
func mirrorOAM(records []byte) ([]byte, error) {
	mirrored := append([]byte(nil), records...)
	for at := 0; at+spriteSize <= len(mirrored); at += spriteSize {
		if mirrored[at] == 1 {
			continue
		}
		if mirrored[at+2] == 0xFF && mirrored[at+3] == 0xFF {
			continue
		}
		width, _ := spriteArea(mirrored[at+1], mirrored[at+3])
		if width == 0 {
			return nil, ErrTextImport
		}
		mirrored[at+3] |= 0x10
		stored := int(int16(gba.Uint16(mirrored, at+6))) // #nosec G115 -- a signed position.
		// #nosec G115 -- mirrored positions stay inside a halfword.
		value := uint16(int16(-(width * 8) - stored))
		mirrored[at+6], mirrored[at+7] = byte(value&0xFF), byte(value>>8&0xFF)
	}
	return mirrored, nil
}

// signedHalf encodes one signed position the way an OAM record stores it.
func signedHalf(value int) []byte {
	clamped := int16(max(math.MinInt16, min(math.MaxInt16, value))) // #nosec G115 -- clamped above.
	return []byte{byte(clamped), byte(uint16(clamped) >> 8)}        // #nosec G115 -- halfword bytes.
}

// appendUint32 writes one little-endian word at the end of a slice.
func appendUint32(stream []byte, value uint32) []byte {
	return append(stream,
		byte(value&0xFF),
		byte(value>>8&0xFF),
		byte(value>>16&0xFF),
		byte(value>>24&0xFF),
	)
}

// setUint16 writes one little-endian halfword at an offset.
func setUint16(data []byte, at int, value uint16) {
	if at+2 > len(data) {
		return
	}
	data[at] = byte(value & 0xFF)
	data[at+1] = byte(value >> 8 & 0xFF)
}
