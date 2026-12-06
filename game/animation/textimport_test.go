package animation_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/animation"
)

// TestAnimationTextRoundTrip covers the text form end to end: a record exported as a script plus wide
// images imports into another record, and the picture comes back with the same palette groups.
func TestAnimationTextRoundTrip(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	before := session.Document.Snapshot()
	list, err := session.AnimationList(before.Data)
	if err != nil {
		t.Fatal(err)
	}
	record := list.Records[0]
	exported, err := animation.ExportText(before.Data, record, "lorm")
	if err != nil {
		t.Fatal(err)
	}
	images := make(map[string][]byte, len(exported.Frames))
	for _, frame := range exported.Frames {
		images[frame.Name] = frame.PNG
	}
	parsed, err := animation.ParseText(exported.Script)
	if err != nil {
		t.Fatal(err)
	}
	baseline := drawRecord(t, before.Data, record)
	plan, err := session.Animations.ImportText(1, animation.TextFile{
		Script: parsed,
		Images: images,
	})
	if err != nil {
		t.Fatal(err)
	}
	if changes := plan.PayloadChanges(); len(changes) != animation.PayloadCount {
		t.Fatalf("changes = %+v", changes)
	}
	if err := session.Animations.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot()
	if len(after.Data) <= len(before.Data) {
		t.Fatal("the import did not append its payloads")
	}
	moved, err := session.AnimationList(after.Data)
	if err != nil {
		t.Fatal(err)
	}
	got := drawRecord(t, after.Data, moved.Records[1])
	if !bytes.Equal(got.indices, baseline.indices) {
		t.Fatal("the imported record draws other palette indices")
	}
	if !bytes.Equal(got.image.Pix, baseline.image.Pix) {
		t.Fatal("the imported record draws other pixels")
	}
	if !session.Document.Undo() {
		t.Fatal("the import is not undoable")
	}
	if !bytes.Equal(before.Data, session.Document.Snapshot().Data) {
		t.Fatal("undo did not restore the image")
	}
}

// drawing is one rendered frame: the picture, and the palette indices behind it.
type drawing struct {
	image   *image.RGBA
	indices []uint8
}

func drawRecord(t *testing.T, data []byte, record animation.Record) drawing {
	t.Helper()
	renderer, err := animation.NewRenderer(data, record)
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := renderer.Draw(animation.View{})
	if err != nil {
		t.Fatal(err)
	}
	return drawing{
		image:   drawn.Image,
		indices: drawn.Indices,
	}
}

// TestAnimationTextImportRefusesWhatItCannotRebuild covers the boundaries: a script without the
// sections the format holds, an image that is not indexed, an image of another size, two images whose
// palettes disagree, and a frame that needs more cells than a sheet holds.
func TestAnimationTextImportRefusesWhatItCannotRebuild(t *testing.T) {
	palette := animationTestPalette()
	wide := indexedFrame(t, palette, func(x, y int) uint8 {
		if x/8 == 3 && y/8 == 4 {
			return 0x01
		}
		return 0
	})
	blocks := scriptWith(wide, 10)
	if _, err := animation.ImportText(blocks); err != nil {
		t.Fatalf("a plain script was refused: %v", err)
	}
	// Ten sections is what the format holds; nine is a script that lost one.
	if _, err := animation.ImportText(scriptWith(wide, 9)); !errors.Is(
		err,
		animation.ErrTextImport,
	) {
		t.Fatalf("nine sections = %v", err)
	}
	// A true-color image cannot say which palette group a pixel belonged to.
	trueColour := trueColourFrame(t, func(x, y int) color.RGBA {
		return color.RGBA{
			R: 0xF8,
			A: 0xFF,
		}
	})
	if _, err := animation.ImportText(scriptWith(trueColour, 10)); !errors.Is(
		err,
		animation.ErrTextImport,
	) {
		t.Fatalf("true color = %v", err)
	}
	short := indexedFrameSize(t, palette, 200, 100, func(x, y int) uint8 {
		return 0
	})
	if _, err := animation.ImportText(scriptWith(short, 10)); !errors.Is(
		err,
		animation.ErrTextImport,
	) {
		t.Fatalf("short image = %v", err)
	}
	// Two frames whose palettes disagree cannot share one animation palette.
	other := indexedFrame(t, animationTestPaletteInverted(), func(x, y int) uint8 {
		return 0
	})
	twoImages := scriptWith(wide, 10)
	twoImages.Images["other.png"] = other
	for index := range twoImages.Script.Blocks[1].Lines {
		if twoImages.Script.Blocks[1].Lines[index].Draws {
			twoImages.Script.Blocks[1].Lines[index].Image = "other.png"
			break
		}
	}
	if _, err := animation.ImportText(twoImages); !errors.Is(
		err,
		animation.ErrTextImport,
	) {
		t.Fatalf("disagreeing palettes = %v", err)
	}
	// A canvas whose every block is new needs more cells than a sheet holds.
	crowded := indexedFrame(t, palette, func(x, y int) uint8 {
		return uint8(x/8%2 + (y/8%2)<<1 + 1) // #nosec G115 -- a four-bit index.
	})
	if _, err := animation.ImportText(scriptWith(crowded, 10)); err == nil {
		t.Fatal("a frame past the sheet's cells was accepted")
	}
}

// scriptWith builds a text-form animation of n sections that all draw one image.
func scriptWith(image []byte, n int) animation.TextFile {
	script := &animation.Script{}
	images := map[string][]byte{
		"frame.png": image,
	}
	for block := range n {
		section := animation.ScriptBlock{
			Mode:    block,
			Partner: -1,
		}
		section.Lines = []animation.ScriptLine{
			{
				Draws: true,
				Wait:  6,
				Image: "frame.png",
			},
			{
				Draws: true,
				Wait:  6,
				Image: "frame.png",
			},
		}
		script.Blocks = append(script.Blocks, section)
	}
	return animation.TextFile{
		Script: script,
		Images: images,
	}
}

// animationTestPalette is four groups of sixteen colors: group zero reds, group one greens.
func animationTestPalette() color.Palette {
	entries := make(color.Palette, 64)
	for index := range entries {
		entries[index] = color.RGBA{
			A: 0xFF,
		}
	}
	for slot := range 16 {
		entries[slot] = color.RGBA{
			R: uint8(slot * 8),
			A: 0xFF,
		}
		entries[16+slot] = color.RGBA{
			G: uint8(slot * 8),
			A: 0xFF,
		}
	}
	return entries
}

// animationTestPaletteInverted is the same size with the group colors exchanged.
func animationTestPaletteInverted() color.Palette {
	entries := animationTestPalette()
	for slot := range 16 {
		entries[slot], entries[16+slot] = entries[16+slot], entries[slot]
	}
	return entries
}

// indexedFrame writes one 488×160 indexed image the importer accepts, with the pixels fn decides.
func indexedFrame(t *testing.T, palette color.Palette, fn func(x, y int) uint8) []byte {
	t.Helper()
	return indexedFrameSize(t, palette, animation.WideWidth, animation.CanvasHeight, fn)
}

// indexedFrameSize is indexedFrame at any size.
func indexedFrameSize(
	t *testing.T,
	palette color.Palette,
	width, height int,
	fn func(x, y int) uint8,
) []byte {
	t.Helper()
	picture := image.NewPaletted(image.Rect(0, 0, width, height), palette)
	for y := range height {
		for x := range width {
			picture.SetColorIndex(x, y, fn(x, y))
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// trueColourFrame writes one image without a palette.
func trueColourFrame(t *testing.T, fn func(x, y int) color.RGBA) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, animation.WideWidth, animation.CanvasHeight))
	for y := range animation.CanvasHeight {
		for x := range animation.WideWidth {
			picture.SetRGBA(x, y, fn(x, y))
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
