package animation

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"strconv"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// The pinned editor exchanges one battle animation as a line-oriented script plus the frame
// images it names. This file reads and writes that shape: the script text, the wide frame images,
// and the mode blocks the text is divided into. The text is the *syntax* the pinned editor parses;
// see docs/reference/animations.md for the full inventory and for what a compatible importer has
// to reconstruct from the images.
const (
	// WideWidth is the canvas an exported frame image uses: the body at its own size, then the
	// weapon layer starting eight pixels before the body's right edge, which is where the pinned
	// exporter blits it.
	WideWidth = 488
	// partnerX is where the weapon layer starts inside a wide image.
	partnerX = CanvasWidth - 8
	// scriptEnd closes a block, and scriptTrailer closes the file.
	scriptEnd     = "~~~"
	scriptTrailer = "/// - End of animation"
	// commandMark is the byte that makes a four-byte record a command, and frameMark the one that
	// makes it a frame.
	commandMark = 0x85
	frameMark   = 0x86
	termMark    = 0x80
	// musicCommand is the command word that plays a song.
	musicCommand = 0x48
	// loopEndCommand ends a loop; its halfword says how many frames the loop holds.
	loopEndCommand = 0x01
)

// ErrScript reports a script line the pinned syntax cannot express or one that contradicts the
// block it is in.
var ErrScript = fault.Code{
	ID:   "game.animation_script",
	Kind: fault.InvalidData,
}

// Step is one record of a mode's frame stream as the script writes it: a command, or a frame the
// mode draws.
type Step struct {
	// Draws reports whether this step is a frame; Command is meaningful otherwise.
	Draws bool
	// Command is a command record's word: the three bytes at its start, with the 0x85 mark
	// dropped.
	Command uint32
	// Frame is the frame's index inside its mode, and Wait how long it holds, which the script
	// writes before "p-".
	Frame int
	Wait  int
}

// Block is one section of the script: one mode, and the mode whose frames are composed into the
// same images. Modes 1 and 3 pair with 2 and 4 because a body and its weapon are stored apart;
// every other mode stands alone.
type Block struct {
	Mode    int
	Partner int // -1 when the mode stands alone
	Steps   []Step
}

// Steps lists one mode's own records in order, as the exporter writes them: commands in the order
// the stream holds them, and the frames it draws. An unknown record is skipped, which is what the
// pinned exporter does, and the terminator ends the mode.
func (r *Renderer) Steps(mode int) []Step {
	start, end := sectionRange(r.starts, mode, len(r.frame))
	frame := 0
	var steps []Step
	for at := start; at+4 <= end && at+4 <= len(r.frame); at += 4 {
		switch r.frame[at+3] {
		case termMark:
			return steps
		case commandMark:
			steps = append(steps, Step{
				Command: uint32(r.frame[at]) |
					uint32(r.frame[at+1])<<8 |
					uint32(r.frame[at+2])<<16,
			})
		case frameMark:
			if at+12 > len(r.frame) {
				return steps
			}
			steps = append(steps, Step{
				Draws: true,
				Frame: frame,
				Wait:  int(gba.Uint16(r.frame, at)),
			})
			frame++
			at += 8
		}
	}
	return steps
}

// Blocks divides the record into the script's sections: the modes in order, with modes 1 and 3
// carrying their weapon layer unless the animation has no weapon.
func (r *Renderer) Blocks() []Block {
	weaponless := r.weaponless()
	var blocks []Block
	for mode := range SectionSlots {
		// Modes 2 and 4 never head a section: their frames are drawn as part of 1 and 3.
		if mode == 1 || mode == 3 {
			continue
		}
		block := Block{
			Mode:    mode,
			Partner: -1,
		}
		if (mode == 0 || mode == 2) && !weaponless {
			block.Partner = mode + 1
		}
		block.Steps = r.Steps(mode)
		blocks = append(blocks, block)
	}
	return blocks
}

// FrameImage is one image a script names, with the name the script uses.
type FrameImage struct {
	Name string
	PNG  []byte
}

// Exported is one animation in the text format: the script, and the images it names.
type Exported struct {
	Script []byte
	Frames []FrameImage
}

// ExportText writes one record as the pinned editor's text format. The base name is the file name
// without its extension, which the images are named after, so a caller writing the files has to
// keep those names next to the script.
func ExportText(data []byte, record Record, base string) (*Exported, error) {
	renderer, err := NewRenderer(data, record)
	if err != nil {
		return nil, err
	}
	exported := &Exported{}
	indexes := make(map[[2]int]int, 8)
	var lines []string
	for _, block := range renderer.Blocks() {
		lines = append(lines, fmt.Sprintf("/// - Mode %d", block.Mode+1))
		for _, step := range block.Steps {
			if !step.Draws {
				lines = append(lines, commandLine(step.Command))
				continue
			}
			section := renderer.section(block.Mode)
			if step.Frame >= len(section.Frames) {
				return nil, ErrFrame
			}
			frame := section.Frames[step.Frame]
			key := [2]int{frame.Graphics, frame.OAM}
			index, seen := indexes[key]
			if !seen {
				encoded, err := encodeFrame(renderer, block, step.Frame)
				if err != nil {
					return nil, err
				}
				index = len(exported.Frames)
				indexes[key] = index
				exported.Frames = append(exported.Frames, FrameImage{
					Name: frameName(base, index),
					PNG:  encoded,
				})
			}
			lines = append(lines, fmt.Sprintf(
				"%d p- %s",
				step.Wait,
				frameName(base, index),
			))
		}
		lines = append(lines, scriptEnd)
	}
	lines = append(lines, scriptTrailer)
	exported.Script = []byte(strings.Join(lines, "\n") + "\n")
	return exported, nil
}

// encodeFrame draws one frame as a wide indexed image: the body where it is drawn, and its weapon
// layer eight pixels before the body's right edge, which is the layout the pinned importer folds
// back. The index of each pixel is the palette group in the high nibble and the color in the low
// one, which is how the pinned format keeps both; the file's palette holds the four groups.
func encodeFrame(renderer *Renderer, block Block, frame int) ([]byte, error) {
	body, err := renderer.Layer(View{
		Mode:  block.Mode,
		Frame: frame,
	})
	if err != nil {
		return nil, err
	}
	wide := make([]uint8, WideWidth*CanvasHeight)
	blit(wide, 0, 0, body.Indices)
	if block.Partner >= 0 {
		partner, err := renderer.Layer(View{
			Mode:  block.Partner,
			Frame: frame,
		})
		if err == nil {
			blit(wide, partnerX, 0, partner.Indices)
		}
	}
	picture := image.NewPaletted(
		image.Rect(0, 0, WideWidth, CanvasHeight),
		sheetPalette(renderer.palette),
	)
	for at, index := range wide {
		picture.SetColorIndex(at%WideWidth, at/WideWidth, index)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		return nil, fault.Wrap(err, "animation.encode_frame", fault.Context{})
	}
	return out.Bytes(), nil
}

// section reports one mode's frames, which Steps numbers.
func (r *Renderer) section(mode int) Section {
	for _, section := range r.sections {
		if section.Index == mode {
			return section
		}
	}
	return Section{
		Index: mode,
	}
}

// blit copies one index canvas onto the wide image at an offset, skipping the pixels nothing drew.
func blit(canvas []uint8, x, y int, source []uint8) {
	for row := range CanvasHeight {
		dy := y + row
		if dy < 0 || dy >= CanvasHeight {
			continue
		}
		for column := range CanvasWidth {
			dx := x + column
			if dx < 0 || dx >= WideWidth {
				continue
			}
			index := source[row*CanvasWidth+column]
			if index == 0 {
				continue
			}
			canvas[dy*WideWidth+dx] = index
		}
	}
}

// frameName is the name the pinned exporter gives one frame image.
func frameName(base string, index int) string {
	return fmt.Sprintf("%s_%03d.png", base, index)
}

// commandLine writes one command record as a script line. The pinned reader accepts the music and
// loop commands as their own letters and every other command as its three bytes in hex.
func commandLine(command uint32) string {
	switch command & 0xFF {
	case musicCommand:
		return "S" + strings.ToUpper(strconv.FormatUint(uint64(command>>8&0xFFFF), 16))
	case loopEndCommand:
		if frames := command >> 8 & 0xFFFF; frames > 0 {
			return "L\nC01"
		}
		return "C01"
	}
	return "C" + strings.ToUpper(strconv.FormatUint(uint64(command), 16))
}

// Script is one parsed script: the sections it holds, in file order.
type Script struct {
	Blocks []ScriptBlock
}

// ScriptBlock is one section of a parsed script.
type ScriptBlock struct {
	// Mode is zero-based: the text numbers modes from one, and a block's number is the mode it
	// heads.
	Mode int
	// Partner is the mode drawn with this one, or -1 when the block stands alone.
	Partner int
	Lines   []ScriptLine
}

// ScriptLine is one parsed line: a frame to draw, or a command record.
type ScriptLine struct {
	Draws bool
	// Wait and Image describe a frame; Image is the file name relative to the script.
	Wait  int
	Image string
	// Command is a command record's word, already carrying its mark out of the way, and Loop
	// reports the C01 that ends a run opened by L.
	Command uint32
	Loop    bool
}

// ParseText reads the pinned editor's text format. A line it cannot place, a frame without an
// image name, or a loop that is never closed is refused rather than skipped: a script that loses a
// line would import an animation that plays differently from the one it was exported from.
//
// The text numbers its sections from one and marks them only in comments, so a block's number here
// is its position in the file. Whether a block carries a weapon layer is positional as well: the
// pinned exporter writes modes 1 and 3 with their partner and never writes 2 or 4 on their own, and
// the importer applies that rule when it builds the streams.
func ParseText(content []byte) (*Script, error) {
	script := &Script{}
	open := &ScriptBlock{
		Mode:    0,
		Partner: -1,
	}
	openLoop := false
	for number, raw := range strings.Split(string(content), "\n") {
		line := stripComment(raw)
		if line == "" || strings.HasPrefix(line, "///") {
			continue
		}
		if strings.HasPrefix(line, scriptEnd) {
			if openLoop {
				return nil, scriptLineError(number, ErrScript)
			}
			script.Blocks = append(script.Blocks, *open)
			open = &ScriptBlock{
				Mode:    len(script.Blocks),
				Partner: -1,
			}
			continue
		}
		switch {
		case line == "L":
			if openLoop {
				return nil, scriptLineError(number, ErrScript)
			}
			openLoop = true
		case strings.HasPrefix(line, "C"):
			command, err := parseHex(line[1:])
			if err != nil {
				return nil, scriptLineError(number, err)
			}
			if command&0xFF == loopEndCommand {
				openLoop = false
			}
			open.Lines = append(open.Lines, ScriptLine{
				Command: 0x85000000 | command&0xFFFFFF,
			})
		case strings.HasPrefix(line, "S"):
			song, err := parseHex(line[1:])
			if err != nil {
				return nil, scriptLineError(number, err)
			}
			open.Lines = append(open.Lines, ScriptLine{
				Command: 0x85000000 | (song&0xFFFF)<<8 | musicCommand,
			})
		default:
			wait, name, ok := parseFrameLine(line)
			if !ok {
				return nil, scriptLineError(number, ErrScript)
			}
			open.Lines = append(open.Lines, ScriptLine{
				Draws: true,
				Wait:  wait,
				Image: name,
			})
		}
	}
	if len(open.Lines) > 0 {
		// A file without its closing mark still holds one section: the last one the lines were
		// written into.
		if openLoop {
			return nil, scriptLineError(len(script.Blocks), ErrScript)
		}
		script.Blocks = append(script.Blocks, *open)
	}
	if len(script.Blocks) == 0 {
		return nil, ErrScript
	}
	return script, nil
}

// stripComment cuts the comment the pinned syntax allows after a line's content.
func stripComment(line string) string {
	line = strings.TrimSpace(line)
	if index := strings.IndexAny(line, "#@"); index >= 0 {
		line = line[:index]
	}
	return strings.TrimSpace(line)
}

// parseHex reads the hexadecimal number a command line carries.
func parseHex(text string) (uint32, error) {
	digits := strings.TrimSpace(text)
	if digits == "" {
		return 0, ErrScript
	}
	value, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return 0, ErrScript
	}
	// #nosec G115 -- the parse refused anything wider than thirty-two bits.
	return uint32(value), nil
}

// parseFrameLine reads one frame line: the hold, then "p-" and the image's file name.
func parseFrameLine(line string) (wait int, name string, ok bool) {
	at := strings.Index(line, "p-")
	if at <= 0 {
		return 0, "", false
	}
	wait, err := strconv.Atoi(strings.TrimSpace(line[:at]))
	if err != nil || wait < 0 {
		return 0, "", false
	}
	name = strings.TrimSpace(line[at+2:])
	if name == "" {
		return 0, "", false
	}
	return wait, name, true
}

// scriptLineError names the line a script was refused at, and keeps the cause so a report can say
// what about that line was wrong.
func scriptLineError(number int, err error) error {
	context := fault.Context{
		Field: strconv.Itoa(number + 1),
	}
	if err == nil || errors.Is(err, ErrScript) {
		return fault.Wrap(ErrScript, "animation.parse_script", context)
	}
	return fault.Wrap(err, "animation.parse_script", context)
}
