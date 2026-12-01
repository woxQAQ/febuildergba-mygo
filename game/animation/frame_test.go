package animation_test

import (
	"errors"
	"image/color"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
)

// TestAnimationSectionsSplitTheFrameData covers the mode table: each mode addresses a
// range of the decoded frame data, and the frames inside it are the 0x86 records in that
// range.
func TestAnimationSectionsSplitTheFrameData(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	sections, err := list.Records[0].Sections(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sections) != 2 {
		t.Fatalf("sections = %+v", sections)
	}
	if sections[0].Index != 0 || len(sections[0].Frames) != 2 {
		t.Fatalf("mode 0 = %+v", sections[0])
	}
	if sections[1].Index != 1 || len(sections[1].Frames) != 1 {
		t.Fatalf("mode 1 = %+v", sections[1])
	}
	first := sections[0].Frames[0]
	fixture := testutil.NewAnimationFixture("FE8U")
	if first.At != 4 ||
		first.Graphics != 0x08000000+fixture.GetPosition("animation_sheet") {
		t.Fatalf("first frame = %+v", first)
	}
	if sections[0].Frames[1].At != 20 {
		t.Fatalf("second frame = %+v", sections[0].Frames[1])
	}
}

// TestAnimationRenderDrawsTheSpriteItsOAMSelects covers the drawing itself: the sprite
// record places an eight-by-eight cell of the sheet on the canvas and selects one of the
// palette groups, so the pixel that lands at the origin is that group's color one.
func TestAnimationRenderDrawsTheSpriteItsOAMSelects(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	image, err := animation.Render(data, list.Records[0], 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := image.RGBAAt(0, 0); got != (color.RGBA{R: 0xF8, A: 0xFF}) {
		t.Fatalf("origin pixel = %+v", got)
	}
	// The sprite is eight pixels wide; the cell after it was never drawn.
	if got := image.RGBAAt(8, 0); got.A != 0 {
		t.Fatalf("pixel past the sprite = %+v", got)
	}
	if got := image.RGBAAt(0, 8); got.A != 0 {
		t.Fatalf("pixel below the sprite = %+v", got)
	}
	if got := image.RGBAAt(0, 0); got == (color.RGBA{}) {
		t.Fatal("the drawn pixel is transparent")
	}
}

// TestAnimationRenderRefusesWhatItCannotDraw covers the boundaries: a mode or frame the
// row does not hold, and a payload that does not decode, are reported rather than drawn as
// an empty canvas that looks like a real frame.
func TestAnimationRenderRefusesWhatItCannotDraw(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	record := list.Records[0]
	if _, err := animation.Render(data, record, 0, 2); !errors.Is(
		err,
		animation.ErrFrame,
	) {
		t.Fatalf("missing frame = %v", err)
	}
	if _, err := animation.Render(data, record, 5, 0); !errors.Is(
		err,
		animation.ErrFrame,
	) {
		t.Fatalf("missing mode = %v", err)
	}
	// A palette pointer that no longer decodes stops the draw instead of using zeroes.
	broken := append([]byte(nil), data...)
	broken[record.Palette] = 0
	if _, err := animation.Render(broken, record, 0, 0); err == nil {
		t.Fatal("a broken palette still drew a frame")
	}
}
