package animation_test

import (
	"bytes"
	"image/gif"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/animation"
)

// TestAnimationGIFEncodesEverySection covers the export: one frame per drawn record across all
// sections, the first held longer, and the delays in hundredths of a second.
func TestAnimationGIFEncodesEverySection(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	record := list.Records[0]
	encoded, err := animation.ExportGIF(data, record)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	// The fixture draws two frames in mode 0 and one in mode 2, which the export composes with the
	// body beside it.
	if len(decoded.Image) != 3 {
		t.Fatalf("frames = %d", len(decoded.Image))
	}
	// The first frame also holds the pinned editor's opening pause: thirty engine frames, which is
	// fifty hundredths of a second.
	if decoded.Delay[0] != 50 {
		t.Fatalf("first delay = %d, want 50", decoded.Delay[0])
	}
	if decoded.LoopCount != 0 {
		t.Fatalf("loop count = %d, want an endless loop", decoded.LoopCount)
	}
	palette := decoded.Image[0].Palette
	if len(palette) != animation.PaletteGroups*16 {
		t.Fatalf("palette = %d colors", len(palette))
	}
	// The drawn pixel survives the round trip: the body's first pixel is palette group one, color
	// one, which is red in the fixture.
	if index := decoded.Image[0].ColorIndexAt(0, 0); index != 0x11 {
		t.Fatalf("origin index = %#02x", index)
	}
	// The palette group's colors are the animation's own.
	red, green, blue, _ := palette[0x11].RGBA()
	if red>>11 != 0x1F || green>>11 != 0 || blue>>11 != 0 {
		t.Fatalf("origin color = %v", palette[0x11])
	}
}
