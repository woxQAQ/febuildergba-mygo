package animation

import (
	"image"
	"image/color"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// A frame is one 0x86 record: a compressed 256×64 tile sheet, and a list of sprites
// inside the record's own OAM stream. The pinned renderer composes them onto a
// 248×160 canvas, so this one does too.
const (
	// CanvasWidth and CanvasHeight are the pinned renderer's canvas in pixels.
	CanvasWidth  = 248
	CanvasHeight = 160
	// sheetWidth and sheetHeight are the tile sheet a frame draws from.
	sheetWidth  = 256
	sheetHeight = 64
	// originX and originY place a sprite's stored position on the canvas.
	originX = 0x94
	originY = 0x58
	// spriteSize is one OAM record.
	spriteSize = 12
	// maxSprites bounds one frame's list.
	maxSprites = 128
	// paletteGroups is how many sixteen-color groups an OAM entry can select.
	paletteGroups = 4
	// paletteLimit bounds a palette stream: four groups of sixteen colors.
	paletteLimit = paletteGroups * 16 * 2
)

var ErrFrame = fault.Code{
	ID:   "game.animation_frame_unreadable",
	Kind: fault.InvalidData,
}

// Frame names one drawn frame of a section.
type Frame struct {
	Index int
	// At is the record's offset inside the decompressed frame data, Graphics the
	// cartridge address of the compressed sheet it names, and OAM the start of its
	// sprites inside the decompressed OAM stream.
	At       int
	Graphics int
	OAM      int
}

// Section is one display mode's range of frames.
type Section struct {
	Index  int
	Frames []Frame
}

// Sections splits the frame data into the ranges the section table addresses. A section
// whose start is zero takes the second entry's start; one whose end is zero runs to the
// end of the stream, which is how the pinned reader repairs the two damaged shapes it
// expects to meet.
func (r Record) Sections(data []byte) ([]Section, error) {
	if r.Section < 0 || r.Frame < 0 {
		return nil, ErrFrame
	}
	frameData, err := gba.DecompressLZ77(data[r.Frame:], payloadLimit)
	if err != nil {
		return nil, err
	}
	starts, err := sectionStarts(data, r.Section)
	if err != nil {
		return nil, err
	}
	if len(starts) == 0 {
		return nil, ErrFrame
	}
	sections := make([]Section, 0, len(starts))
	for index := range starts {
		start, end := sectionRange(starts, index, len(frameData))
		if start >= end {
			continue
		}
		sections = append(sections, Section{
			Index:  index,
			Frames: framesOf(frameData, start, end),
		})
	}
	return sections, nil
}

// wholeStream reports the modes whose frame numbers count over the whole decoded stream.
// The pinned renderer treats modes 1 and 3 that way: their frames are the ones the body and
// weapon tables interleave, so a number cannot be read off their own range alone.
func wholeStream(mode int) bool {
	return mode == 1 || mode == 3 || mode >= SectionSlots
}

// sectionRange is one mode's range inside the decoded frame data, repaired the way the
// pinned reader repairs it: a zero start falls back to the second entry's start, a zero end
// runs to the end of the stream, and modes 1 and 3 address the whole stream.
func sectionRange(starts []int, index, length int) (start, end int) {
	if wholeStream(index) {
		return 0, length
	}
	start, end = starts[index], length
	if index+1 < len(starts) {
		end = starts[index+1]
	}
	if start == 0 {
		end = starts[1]
	}
	if end == 0 || end > length {
		end = length
	}
	return start, end
}

// sectionStarts reads the mode table: one offset per display mode, each a position in
// the decoded frame data.
func sectionStarts(data []byte, at int) ([]int, error) {
	if !gba.Within(data, at, sectionSize) {
		return nil, ErrFrame
	}
	starts := make([]int, SectionSlots)
	for index := range SectionSlots {
		starts[index] = int(gba.Uint32(data, at+index*4))
	}
	if len(starts) < 2 || starts[1] == 0 {
		return nil, ErrFrame
	}
	return starts, nil
}

// framesOf lists the frame records inside one range. A frame record is four bytes whose
// last byte is 0x86, followed by the sheet pointer and the OAM start; the walk skips
// those two words, so a frame is twelve bytes.
func framesOf(frameData []byte, start, end int) []Frame {
	frames := make([]Frame, 0, 8)
	for at := start; at+4 <= end && at+4 <= len(frameData); at += 4 {
		if frameData[at+3] != 0x86 {
			continue
		}
		if at+12 > len(frameData) {
			break
		}
		frames = append(frames, Frame{
			Index:    len(frames),
			At:       at,
			Graphics: int(gba.Uint32(frameData, at+4)),
			OAM:      int(gba.Uint32(frameData, at+8)),
		})
		at += 8
	}
	return frames
}

// sprite is one decoded OAM record.
type sprite struct {
	sheetX, sheetY int
	width, height  int
	x, y           int
	palette        int
	flipH, flipV   bool
}

// Render draws one frame of one mode onto a transparent canvas. Records are drawn last to
// first, which is the order the pinned renderer uses; a rotation or scaling entry is drawn
// untransformed, because the affine matrices are not part of this step.
//
// Modes 1 and 3 pair a body with the weapon table beside it: their image is laid over the
// same-numbered frame of the next mode. An animation whose mode 0 says it has no weapon has
// no such pair, and a weapon table that holds no frame with that number is drawn as no
// pair either, which is how the pinned renderer treats both cases.
func Render(data []byte, record Record, mode, frame int) (*image.RGBA, error) {
	paint, err := newPainter(data, record)
	if err != nil {
		return nil, err
	}
	sections, err := paint.sections()
	if err != nil {
		return nil, err
	}
	body, err := paint.frame(sections, mode, frame)
	if err != nil {
		return nil, err
	}
	if !wholeStream(mode) || paint.weaponless() {
		return body, nil
	}
	base, err := paint.frame(sections, mode+1, frame)
	if err != nil {
		return body, nil
	}
	compose(base, body)
	return base, nil
}

// painter holds the payloads a render decodes once, so composing two modes does not decode
// them twice.
type painter struct {
	data     []byte
	record   Record
	frameRaw []byte
	starts   []int
	sheet    []byte
	palette  []byte
	oam      []byte
}

func newPainter(data []byte, record Record) (*painter, error) {
	if record.Section < 0 || record.Frame < 0 || record.Palette < 0 ||
		record.Right < 0 {
		return nil, ErrFrame
	}
	frameRaw, err := gba.DecompressLZ77(data[record.Frame:], payloadLimit)
	if err != nil {
		return nil, err
	}
	starts, err := sectionStarts(data, record.Section)
	if err != nil {
		return nil, err
	}
	palette, err := gba.DecompressLZ77(data[record.Palette:], paletteLimit)
	if err != nil {
		return nil, err
	}
	oam, err := gba.DecompressLZ77(data[record.Right:], payloadLimit)
	if err != nil {
		return nil, err
	}
	return &painter{
		data:     data,
		record:   record,
		frameRaw: frameRaw,
		starts:   starts,
		palette:  palette,
		oam:      oam,
	}, nil
}

func (p *painter) sections() ([]Section, error) {
	return p.record.Sections(p.data)
}

// frame draws one frame of one mode. A mode without that frame number is reported, so the
// caller can tell "no pair" from "draws nothing".
func (p *painter) frame(sections []Section, mode, frame int) (*image.RGBA, error) {
	var chosen *Section
	for index := range sections {
		if sections[index].Index == mode {
			chosen = &sections[index]
			break
		}
	}
	if chosen == nil || frame < 0 || frame >= len(chosen.Frames) {
		return nil, ErrFrame
	}
	entry := chosen.Frames[frame]
	sheetAt, ok := resolve(p.data, entry.Graphics)
	if !ok {
		return nil, ErrFrame
	}
	if p.sheet == nil {
		sheet, err := gba.DecompressLZ77(p.data[sheetAt:], payloadLimit)
		if err != nil {
			return nil, err
		}
		if len(sheet) < sheetWidth*sheetHeight/2 {
			return nil, ErrFrame
		}
		p.sheet = sheet
	}
	canvas := image.NewRGBA(image.Rect(0, 0, CanvasWidth, CanvasHeight))
	sprites := parseSprites(p.oam, entry.OAM)
	for _, one := range slices.Backward(sprites) {
		drawSprite(canvas, p.sheet, p.palette, one)
	}
	return canvas, nil
}

// weaponless reports the marker the pinned renderer reads from mode 0: a 0x85 record whose
// first byte is 0x02 says the class attacks without a weapon, so modes 1 and 3 have no
// weapon table to compose with.
func (p *painter) weaponless() bool {
	start, end := sectionRange(p.starts, 0, len(p.frameRaw))
	for at := start; at+4 <= end && at+4 <= len(p.frameRaw); at += 4 {
		if p.frameRaw[at+3] == 0x85 && p.frameRaw[at] == 0x02 {
			return true
		}
	}
	return false
}

// compose draws overlay onto base, skipping the transparent index.
func compose(base, overlay *image.RGBA) {
	for y := range CanvasHeight {
		for x := range CanvasWidth {
			pixel := overlay.RGBAAt(x, y)
			if pixel.A == 0 {
				continue
			}
			base.SetRGBA(x, y, pixel)
		}
	}
}

// parseSprites decodes the records starting at one offset. A record whose first byte is
// one ends the list; a pair of FF bytes in the last two of the first four marks an
// affine matrix, which is skipped here; anything else stops the walk rather than being
// guessed at.
func parseSprites(oam []byte, start int) []sprite {
	sprites := make([]sprite, 0, 8)
	for index := range maxSprites {
		at := start + index*spriteSize
		if !gba.Within(oam, at, spriteSize) {
			break
		}
		if oam[at] == 1 {
			break
		}
		if oam[at+2] == 0xFF && oam[at+3] == 0xFF {
			// An affine matrix record: the walk stays in step, the transform is dropped.
			continue
		}
		if oam[at] != 0 {
			break
		}
		palette := int(oam[at+5] >> 4 & 0xF)
		if palette >= paletteGroups {
			// The pinned reader calls this a broken frame and draws nothing for the record.
			continue
		}
		width, height := spriteArea(oam[at+1], oam[at+3])
		if width == 0 || height == 0 {
			continue
		}
		sprites = append(sprites, sprite{
			sheetX:  int(oam[at+4] & 0x1F),
			sheetY:  int(oam[at+4] >> 5 & 0x07),
			width:   width * 8,
			height:  height * 8,
			x:       int(int16(gba.Uint16(oam, at+6))) + originX, // #nosec G115 -- the stored position is signed.
			y:       int(int16(gba.Uint16(oam, at+8))) + originY, // #nosec G115 -- the stored position is signed.
			palette: palette,
			flipV:   oam[at+3]&0x10 != 0,
			flipH:   oam[at+3]&0x20 != 0,
		})
	}
	return sprites
}

// spriteArea decodes a sprite's size in tiles. The two bytes hold the GBA shape and size
// fields in their top two bits, which is the pair the pinned reader decodes.
func spriteArea(align, area byte) (width, height int) {
	shape := align & 0xC0
	size := area & 0xC0
	scales := map[byte][2]int{ // shape → size factor per size field
		0x00: {1, 1}, // square
		0x40: {2, 1}, // horizontal
		0x80: {1, 2}, // vertical
	}
	factor, ok := scales[shape]
	if !ok {
		return 0, 0
	}
	multiplier := map[byte]int{
		0x00: 1,
		0x40: 2,
		0x80: 4,
		0xC0: 8,
	}[size]
	if multiplier == 0 {
		return 0, 0
	}
	return factor[0] * multiplier, factor[1] * multiplier
}

// drawSprite copies one sprite's pixels onto the canvas, skipping the transparent index
// and clipping the parts that fall outside.
func drawSprite(canvas *image.RGBA, sheet, palette []byte, s sprite) {
	colors := paletteColors(palette, s.palette)
	for y := range s.height {
		dy := s.y + y
		if dy < 0 || dy >= CanvasHeight {
			continue
		}
		sourceY := y
		if s.flipV {
			sourceY = s.height - 1 - y
		}
		for x := range s.width {
			dx := s.x + x
			if dx < 0 || dx >= CanvasWidth {
				continue
			}
			sourceX := x
			if s.flipH {
				sourceX = s.width - 1 - x
			}
			index := sheetIndex(
				sheet,
				s.sheetX*8+sourceX,
				s.sheetY*8+sourceY,
			)
			if index == 0 {
				continue
			}
			canvas.SetRGBA(dx, dy, colors[index])
		}
	}
}

// sheetIndex reads one pixel of the tiled four-bit sheet. Tiles are eight by eight and
// laid out row-major, so a pixel's byte is decided by its tile and its row inside it.
func sheetIndex(sheet []byte, x, y int) int {
	if x < 0 || y < 0 || x >= sheetWidth || y >= sheetHeight {
		return 0
	}
	tile := (y/8)*(sheetWidth/8) + x/8
	at := tile*32 + (y%8)*4 + (x%8)/2
	if at >= len(sheet) {
		return 0
	}
	if x%2 == 0 {
		return int(sheet[at] & 0x0F)
	}
	return int(sheet[at] >> 4)
}

// paletteColors decodes the sixteen colors one sprite group selects. Index zero is
// transparent, and a color is the GBA's five-bit-per-channel word.
func paletteColors(palette []byte, group int) [16]color.RGBA {
	var colors [16]color.RGBA
	at := group * 32
	for index := range 16 {
		if at+index*2+1 >= len(palette) {
			continue
		}
		word := gba.Uint16(palette, at+index*2)
		if index == 0 || word == 0 {
			continue
		}
		colors[index] = color.RGBA{
			R: uint8(word&0x1F) << 3,     // #nosec G115 -- five bits shifted into a byte.
			G: uint8(word>>5&0x1F) << 3,  // #nosec G115 -- five bits shifted into a byte.
			B: uint8(word>>10&0x1F) << 3, // #nosec G115 -- five bits shifted into a byte.
			A: 0xFF,
		}
	}
	return colors
}
