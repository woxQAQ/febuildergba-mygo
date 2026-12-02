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
	// FrameDataLimit is the decoded length of the frame stream the engine can hold. The
	// pinned editor warns above it rather than refusing the drawing, because a larger
	// animation may still run.
	FrameDataLimit = 10200
	// OAMDataLimit is the same limit for one decoded OAM stream.
	OAMDataLimit = 22512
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
	// PaletteGroups is how many sixteen-color groups an OAM entry can select.
	PaletteGroups = 4
	// magicMotionMode is the mode whose records say whether the animation draws a cast: the pinned
	// editor reads the indirect attack motion there.
	magicMotionMode = 4
	// castCommand is the command byte a cast record carries.
	castCommand = 0x05
	// paletteLimit bounds a palette stream: four groups of sixteen colors.
	paletteLimit = PaletteGroups * 16 * 2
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
	// Wait is the halfword the record holds before its command byte: how long the engine keeps
	// this frame, which the exported script writes as the number before "p-".
	Wait int
}

// Section is one display mode's range of frames.
type Section struct {
	Index  int
	Frames []Frame
}

// Direction selects which of a record's two OAM streams a drawing uses. The pinned editor
// switches to the left-hand one to show where the enemy's half of the exchange stands.
type Direction uint8

const (
	// RightHand is the stream a record shows for the near side, stored at RightWord.
	RightHand Direction = iota
	// LeftHand is the far side's, stored at LeftWord.
	LeftHand
)

// View is what one drawing shows: a mode and frame number, the OAM stream that places the
// sprites, and whether the first palette group's colors are exchanged with another's.
type View struct {
	Mode  int
	Frame int
	Hand  Direction
	// PaletteSwap, when not zero, draws every sprite of the first palette group with that
	// group's colors and the sprites of that group with the first's, which is how the
	// pinned editor's palette exchange shows one drawing under another palette.
	PaletteSwap int
}

// Drawing is one drawn frame and what drawing it cost, so a page can report the sizes the
// pinned editor warns about without decoding the payloads a second time.
type Drawing struct {
	Image *image.RGBA
	// Indices is the drawing as the engine holds it: one byte per canvas pixel, zero where
	// nothing was drawn, and otherwise the palette group in the high nibble and the color index in
	// the low one. An export writes it as an indexed image, which keeps the group a sprite selected.
	Indices []uint8
	// Groups is how many palette groups the frame's sprites select. More than one is what
	// the pinned editor calls an animation over sixteen colors.
	Groups int
	// FrameBytes and OAMBytes are the decoded lengths of the streams the drawing read.
	FrameBytes int
	OAMBytes   int
}

// OverBudget reports a drawing whose decoded streams are larger than the engine holds. The
// pinned editor warns about these rather than refusing them.
func (d Drawing) OverBudget() bool {
	return d.FrameBytes > FrameDataLimit || d.OAMBytes > OAMDataLimit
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
			Wait:     int(gba.Uint16(frameData, at)),
		})
		at += 8
	}
	return frames
}

// sprite is one decoded OAM record.
type sprite struct {
	sheetX  int
	sheetY  int
	width   int
	height  int
	x       int
	y       int
	palette int
	flipH   bool
	flipV   bool
	// rotation and double come from the record's own flags: a rotated sprite is drawn through the
	// affine matrix its index names, and a double-sized one draws it inside twice the area.
	rotation bool
	double   bool
	affine   int
}

// matrices is the affine parameter set one OAM stream declares: four 8.8 fixed-point values per
// index, which is the engine's own numbering.
type matrices [32][4]int

// identity reports whether one matrix leaves a sprite where it is, which is what an untouched index
// holds.
func identity(m [4]int) bool {
	return m[0] == 256 && m[1] == 0 && m[2] == 0 && m[3] == 256
}

// Renderer draws frames of one record. It decodes the frame data, the mode table, the
// palette, and the tile sheets a frame names once, so a page that moves between modes and
// frames, or plays them, does not decompress the same streams again for every drawing.
type Renderer struct {
	data     []byte
	record   Record
	frame    []byte
	starts   []int
	sections []Section
	palette  []byte
	sheets   map[int][]byte
	// hands holds the decoded OAM stream per direction; a direction is decoded when a
	// drawing uses it, because a record may hold one stream the image cannot decode.
	hands [2][]byte
}

// NewRenderer decodes the payloads one record names. A record whose palette or frame data
// does not decode is reported here rather than at the first drawing.
func NewRenderer(data []byte, record Record) (*Renderer, error) {
	if record.Section < 0 || record.Frame < 0 || record.Palette < 0 ||
		record.Right < 0 {
		return nil, ErrFrame
	}
	frameData, err := gba.DecompressLZ77(data[record.Frame:], payloadLimit)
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
	sections, err := record.Sections(data)
	if err != nil {
		return nil, err
	}
	return &Renderer{
		data:     data,
		record:   record,
		frame:    frameData,
		starts:   starts,
		sections: sections,
		palette:  palette,
		sheets:   make(map[int][]byte, 2),
	}, nil
}

// Sections reports the modes the record divides its frame data into.
func (r *Renderer) Sections() []Section {
	return slices.Clone(r.sections)
}

// Draw renders one frame of one mode onto a transparent canvas. Records are drawn last to
// first, which is the order the pinned renderer uses; a rotation or scaling entry is drawn
// untransformed, because the affine matrices are not part of this step.
//
// Modes 1 and 3 pair a body with the weapon table beside it: their image is laid over the
// same-numbered frame of the next mode. An animation whose mode 0 says it has no weapon has
// no such pair, and a weapon table that holds no frame with that number is drawn as no
// pair either, which is how the pinned renderer treats both cases.
func (r *Renderer) Draw(view View) (*Drawing, error) {
	if view.PaletteSwap < 0 || view.PaletteSwap >= PaletteGroups {
		return nil, ErrFrame
	}
	if view.Hand != LeftHand && view.Hand != RightHand {
		return nil, ErrFrame
	}
	body, err := r.layer(view)
	if err != nil {
		return nil, err
	}
	if !wholeStream(view.Mode) || r.weaponless() {
		return body, nil
	}
	base, err := r.layer(View{
		Mode:        view.Mode + 1,
		Frame:       view.Frame,
		Hand:        view.Hand,
		PaletteSwap: view.PaletteSwap,
	})
	if err != nil {
		return body, nil
	}
	base.Indices = compose(base.Indices, body.Indices)
	base.Image = paint(base.Indices, r.palette)
	base.Groups = max(base.Groups, body.Groups)
	if base.OAMBytes < body.OAMBytes {
		base.OAMBytes = body.OAMBytes
	}
	return base, nil
}

// Layer draws one mode's own frame, without composing the mode beside it, which is what an
// export needs: the text format keeps the body and its weapon layer as separate images.
func (r *Renderer) Layer(view View) (*Drawing, error) {
	if view.PaletteSwap < 0 || view.PaletteSwap >= PaletteGroups ||
		(view.Hand != LeftHand && view.Hand != RightHand) {
		return nil, ErrFrame
	}
	return r.layer(view)
}

// MagicMotion reports the command the pinned editor reads from mode 5: an indirect attack motion holds
// a cast command, which is what makes an animation able to show a thrown-weapon or magic attack. It is
// not a magic animation; see docs/reference/magic-animations.md.
func (r *Renderer) MagicMotion() bool {
	for _, step := range r.Steps(magicMotionMode) {
		if !step.Draws && step.Command&0xFF == castCommand {
			return true
		}
	}
	return false
}

// Weaponless reports the marker the pinned renderer reads from mode 0: a 0x85 record whose first
// byte is 0x02 says the class attacks without a weapon, so modes 1 and 3 have no weapon layer.
func (r *Renderer) Weaponless() bool {
	return r.weaponless()
}

// layer draws one mode's own frame. A mode without that frame number is reported, so the
// caller can tell "no pair" from "draws nothing".
func (r *Renderer) layer(view View) (*Drawing, error) {
	var chosen *Section
	for index := range r.sections {
		if r.sections[index].Index == view.Mode {
			chosen = &r.sections[index]
			break
		}
	}
	if chosen == nil || view.Frame < 0 || view.Frame >= len(chosen.Frames) {
		return nil, ErrFrame
	}
	entry := chosen.Frames[view.Frame]
	sheet, err := r.sheet(entry.Graphics)
	if err != nil {
		return nil, err
	}
	oam, err := r.hand(view.Hand)
	if err != nil {
		return nil, err
	}
	indices := make([]uint8, CanvasWidth*CanvasHeight)
	sprites, affine := parseSprites(oam, entry.OAM)
	groups := make(map[int]bool, PaletteGroups)
	for _, one := range sprites {
		groups[one.palette] = true
	}
	for _, one := range slices.Backward(sprites) {
		drawSprite(indices, sheet, one, view.PaletteSwap, affine)
	}
	return &Drawing{
		Image:      paint(indices, r.palette),
		Indices:    indices,
		Groups:     len(groups),
		FrameBytes: len(r.frame),
		OAMBytes:   len(oam),
	}, nil
}

// sheet decodes one frame's tile sheet, reusing the decode when a later frame of the same
// record names the same one.
func (r *Renderer) sheet(address int) ([]byte, error) {
	at, ok := resolve(r.data, address)
	if !ok {
		return nil, ErrFrame
	}
	if sheet, seen := r.sheets[at]; seen {
		return sheet, nil
	}
	sheet, err := gba.DecompressLZ77(r.data[at:], payloadLimit)
	if err != nil {
		return nil, err
	}
	if len(sheet) < sheetWidth*sheetHeight/2 {
		return nil, ErrFrame
	}
	r.sheets[at] = sheet
	return sheet, nil
}

// hand decodes one direction's OAM stream, keeping the decode for the next drawing.
func (r *Renderer) hand(direction Direction) ([]byte, error) {
	if r.hands[direction] != nil {
		return r.hands[direction], nil
	}
	at := r.record.Right
	if direction == LeftHand {
		at = r.record.Left
	}
	if at < 0 {
		return nil, ErrFrame
	}
	oam, err := gba.DecompressLZ77(r.data[at:], payloadLimit)
	if err != nil {
		return nil, err
	}
	r.hands[direction] = oam
	return oam, nil
}

// weaponless reports the marker the pinned renderer reads from mode 0: a 0x85 record whose
// first byte is 0x02 says the class attacks without a weapon, so modes 1 and 3 have no
// weapon table to compose with.
func (r *Renderer) weaponless() bool {
	start, end := sectionRange(r.starts, 0, len(r.frame))
	for at := start; at+4 <= end && at+4 <= len(r.frame); at += 4 {
		if r.frame[at+3] == 0x85 && r.frame[at] == 0x02 {
			return true
		}
	}
	return false
}

// compose draws overlay onto base, skipping the pixels nothing drew.
func compose(base, overlay []uint8) []uint8 {
	for at, index := range overlay {
		if index == 0 {
			continue
		}
		base[at] = index
	}
	return base
}

// paint turns one index canvas into the picture the palette makes of it.
func paint(indices []uint8, palette []byte) *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, CanvasWidth, CanvasHeight))
	colors := make([]color.RGBA, PaletteGroups*16)
	for group := range PaletteGroups {
		groupColors := paletteColors(palette, group)
		copy(colors[group*16:], groupColors[:])
	}
	for at, index := range indices {
		if index == 0 {
			continue
		}
		entry := int(index>>4&0x0F)*16 + int(index&0x0F)
		if entry >= len(colors) {
			continue
		}
		canvas.SetRGBA(at%CanvasWidth, at/CanvasWidth, colors[entry])
	}
	return canvas
}

// parseSprites decodes the records starting at one offset. A record whose first byte is
// one ends the list; a pair of FF bytes in the last two of the first four marks an
// affine matrix, which is skipped here; anything else stops the walk rather than being
// guessed at.
func parseSprites(oam []byte, start int) ([]sprite, *matrices) {
	sprites := make([]sprite, 0, 8)
	affine := &matrices{}
	for index := range affine {
		affine[index] = [4]int{256, 0, 0, 256}
	}
	for index := range maxSprites {
		at := start + index*spriteSize
		if !gba.Within(oam, at, spriteSize) {
			break
		}
		if oam[at] == 1 {
			break
		}
		if oam[at+2] == 0xFF && oam[at+3] == 0xFF {
			// An affine matrix record: it carries the four parameters for the slot it names, one
			// higher than the slot itself, and the walk stays in step because it occupies one record
			// like a sprite. The numbering is the one every local dump agrees on; see the notes in
			// docs/reference/animations.md.
			slot := max(0, int(oam[at]&0x1F)-1)
			affine[slot] = [4]int{
				int(int16(gba.Uint16(oam, at+4))),  // #nosec G115 -- 8.8 fixed point.
				int(int16(gba.Uint16(oam, at+6))),  // #nosec G115 -- 8.8 fixed point.
				int(int16(gba.Uint16(oam, at+8))),  // #nosec G115 -- 8.8 fixed point.
				int(int16(gba.Uint16(oam, at+10))), // #nosec G115 -- 8.8 fixed point.
			}
			continue
		}
		if oam[at] != 0 {
			break
		}
		palette := int(oam[at+5] >> 4 & 0xF)
		if palette >= PaletteGroups {
			// The pinned reader calls this a broken frame and draws nothing for the record.
			continue
		}
		width, height := spriteArea(oam[at+1], oam[at+3])
		if width == 0 || height == 0 {
			continue
		}
		sprites = append(sprites, sprite{
			sheetX:   int(oam[at+4] & 0x1F),
			sheetY:   int(oam[at+4] >> 5 & 0x07),
			width:    width * 8,
			height:   height * 8,
			x:        int(int16(gba.Uint16(oam, at+6))) + originX, // #nosec G115 -- the stored position is signed.
			y:        int(int16(gba.Uint16(oam, at+8))) + originY, // #nosec G115 -- the stored position is signed.
			palette:  palette,
			flipV:    oam[at+3]&0x10 != 0,
			flipH:    oam[at+3]&0x20 != 0,
			rotation: oam[at+1]&0x01 != 0,
			double:   oam[at+1]&0x02 != 0,
			// A sprite names its matrix with the record's low bits shifted left by one, which is
			// what makes the numbering match the matrix records on every dump we checked.
			affine: int(oam[at+3]&0x1F) / 2,
		})
	}
	return sprites, affine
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

// drawSprite copies one sprite's indices onto the canvas, skipping the transparent index and
// clipping the parts that fall outside. Each written byte is the group the color belongs to and the
// colour's slot inside it, which is what makes a later export keep the group.
func drawSprite(
	indices []uint8,
	sheet []byte,
	s sprite,
	swap int,
	affine *matrices,
) {
	group := exchanged(s.palette, swap)
	if s.rotation && !identity(affine[s.affine]) {
		drawAffine(indices, sheet, s, group, affine[s.affine])
		return
	}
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
			// #nosec G115 -- the group and the slot are both four-bit values.
			indices[dy*CanvasWidth+dx] = uint8(group<<4 | index)
		}
	}
}

// drawAffine draws one sprite through its matrix. The engine's rule is the inverse mapping: each
// pixel of the bounding box is transformed back into the sprite's own eight-pixel area, the box being
// the sprite's size or twice it when the record asks for that, and every sample outside the area is
// transparent.
func drawAffine(indices []uint8, sheet []byte, s sprite, group int, m [4]int) {
	width, height := s.width, s.height
	boxWidth, boxHeight := width, height
	if s.double {
		boxWidth, boxHeight = width*2, height*2
	}
	for y := range boxHeight {
		dy := s.y + y
		if dy < 0 || dy >= CanvasHeight {
			continue
		}
		// The box is centered on the sprite's middle, so the transform turns around that point.
		relativeY := y - boxHeight/2
		for x := range boxWidth {
			dx := s.x + x
			if dx < 0 || dx >= CanvasWidth {
				continue
			}
			relativeX := x - boxWidth/2
			sourceX := (m[0]*relativeX+m[1]*relativeY)>>8 + width/2
			sourceY := (m[2]*relativeX+m[3]*relativeY)>>8 + height/2
			if sourceX < 0 || sourceY < 0 || sourceX >= width || sourceY >= height {
				continue
			}
			index := sheetIndex(
				sheet,
				s.sheetX*8+sourceX,
				s.sheetY*8+sourceY,
			)
			if index == 0 {
				continue
			}
			// #nosec G115 -- the group and the slot are both four-bit values.
			indices[dy*CanvasWidth+dx] = uint8(group<<4 | index)
		}
	}
}

// exchanged is the palette group one sprite draws with when the first group's colors are
// exchanged with another's: the two groups trade, and every other group keeps its own.
func exchanged(group, swap int) int {
	switch group {
	case 0:
		return swap
	case swap:
		return 0
	default:
		return group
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
