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
	byMode := make(map[int][]animation.Frame, len(sections))
	for _, section := range sections {
		byMode[section.Index] = section.Frames
	}
	// Mode 0 addresses its own range, mode 2 addresses the one beside it, and modes 1 and 3
	// count frames over the whole stream because their pairs live in two ranges.
	if len(byMode[0]) != 2 || len(byMode[2]) != 1 {
		t.Fatalf("own ranges = %v", byMode)
	}
	if len(byMode[1]) != 4 || len(byMode[3]) != 4 {
		t.Fatalf("paired modes = %v", byMode)
	}
	first := byMode[0][0]
	fixture := testutil.NewAnimationFixture("FE8U")
	if first.At != 4 ||
		first.Graphics != 0x08000000+fixture.GetPosition("animation_sheet") {
		t.Fatalf("first frame = %+v", first)
	}
	if byMode[0][1].At != 20 {
		t.Fatalf("second frame = %+v", byMode[0][1])
	}
	if byMode[2][0].At != 68 || byMode[2][0].OAM != 24 {
		t.Fatalf("paired frame = %+v", byMode[2][0])
	}
}

// TestAnimationRenderComposesAModeWithItsWeaponTable covers the pairing: modes 1 and 3 draw
// their own image over the same-numbered frame of the next mode, so a body and its weapon
// both show. A mode that addresses its own range draws only that.
func TestAnimationRenderComposesAModeWithItsWeaponTable(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	record := list.Records[0]
	composed, err := animation.Render(data, record, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The body's sprite sits at the origin, the weapon table's eight pixels to the right.
	if got := composed.RGBAAt(0, 0); got != (color.RGBA{R: 0xF8, A: 0xFF}) {
		t.Fatalf("body pixel = %+v", got)
	}
	if got := composed.RGBAAt(8, 0); got != (color.RGBA{B: 0xF8, A: 0xFF}) {
		t.Fatalf("weapon pixel = %+v", got)
	}
	// Mode 2 draws only its own frame, and mode 0 only its own.
	own, err := animation.Render(data, record, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := own.RGBAAt(0, 0); got.A != 0 {
		t.Fatalf("mode 2 drew the body: %+v", got)
	}
	if got := own.RGBAAt(8, 0); got != (color.RGBA{B: 0xF8, A: 0xFF}) {
		t.Fatalf("mode 2 weapon pixel = %+v", got)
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
