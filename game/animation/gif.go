package animation

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"math"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// A battle animation also leaves the editor as an animated GIF: every section's frames in order, each
// held for the wait its record stores, with the pauses the attack commands add. The pinned editor
// exports the whole animation this way and ignores the mode the page is showing, so this does too.
const (
	// FrameRate is the engine's animation rate, which the GIF's centisecond delays are derived from.
	FrameRate = 60
	// firstHold is how long the pinned editor holds the first frame of an animation.
	firstHold = 30
	// axeHold is how long it holds after the command that throws an axe, in engine frames.
	axeHold = 24
	// maxGIFFrames bounds one export, so a damaged stream cannot fill memory with frames.
	maxGIFFrames = 512
)

// hitHolds are the pauses the pinned editor adds after a loop command, per section: an attack holds
// longer before the hit lands.
var hitHolds = [...]int{15, 0, 15, 0, 25, 25, 25, 25, 0, 0, 0, 8}

// ErrGIF reports an animation this export cannot encode: no frame draws, or one that needs more frames
// than the bound allows.
var ErrGIF = fault.Code{
	ID:   "game.animation_gif",
	Kind: fault.InvalidData,
}

// ExportGIF writes one record as an animated GIF. Frames are the drawn picture of every section, in
// the order the engine plays them, and the delay of each is the wait its record stores plus the pauses
// the pinned editor adds around an attack.
func ExportGIF(data []byte, record Record) ([]byte, error) {
	renderer, err := NewRenderer(data, record)
	if err != nil {
		return nil, err
	}
	animation := &gif.GIF{}
	delays := make([]int, 0, 16)
	hold := 0
	for _, block := range renderer.Blocks() {
		for _, step := range block.Steps {
			if !step.Draws {
				hold = pauseOf(step.Command, block.Mode, hold)
				continue
			}
			if len(animation.Image) >= maxGIFFrames {
				return nil, ErrGIF
			}
			// The drawn picture, which is what the preview shows: a paired section draws its weapon
			// layer with the body.
			drawn, err := renderer.Draw(View{
				Mode:  block.Mode,
				Frame: step.Frame,
			})
			if err != nil {
				return nil, err
			}
			picture := &image.Paletted{
				Pix:     drawn.Indices,
				Stride:  CanvasWidth,
				Rect:    image.Rect(0, 0, CanvasWidth, CanvasHeight),
				Palette: gifPalette(renderer.palette),
			}
			wait := step.Wait
			switch {
			case hold > 0 && len(animation.Image) >= 1:
				// The command came after a frame: hold that frame longer instead of showing a
				// duplicate.
				delays[len(delays)-1] += centiseconds(hold)
				hold = 0
			case len(animation.Image) == 0:
				wait += firstHold
			}
			animation.Image = append(animation.Image, picture)
			delays = append(delays, centiseconds(wait))
		}
	}
	if len(animation.Image) == 0 {
		return nil, ErrGIF
	}
	animation.Delay = delays
	animation.LoopCount = 0
	var out bytes.Buffer
	if err := gif.EncodeAll(&out, animation); err != nil {
		return nil, fault.Wrap(err, "animation.encode_gif", fault.Context{})
	}
	return out.Bytes(), nil
}

// pauseOf is the pause one command adds, in engine frames: a loop command holds for as long as its
// own section's table says, and the axe throw holds a fixed time.
func pauseOf(command uint32, mode, held int) int {
	switch command & 0xFF {
	case loopEndCommand:
		if mode < len(hitHolds) {
			return max(held, hitHolds[mode])
		}
		return held
	case 0x13:
		return max(held, axeHold)
	default:
		return held
	}
}

// centiseconds turns a hold in engine frames into the GIF's hundredths of a second.
func centiseconds(frames int) int {
	return int(math.Round(float64(frames) * 100 / FrameRate))
}

// gifPalette is the four palette groups as the GIF's color table, with the transparent index left
// black so a frame shows what the one before it drew there.
func gifPalette(palette []byte) color.Palette {
	entries := make(color.Palette, PaletteGroups*16)
	groupColors := make([]color.RGBA, PaletteGroups*16)
	for group := range PaletteGroups {
		colors := paletteColors(palette, group)
		copy(groupColors[group*16:], colors[:])
	}
	for index := range entries {
		entries[index] = groupColors[index]
	}
	return entries
}
