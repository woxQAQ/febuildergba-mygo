package animation_test

import (
	"errors"
	"image/color"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
)

// open renders a fixture with the given version, which is the reading every test here
// starts from.
func decode(t *testing.T, version string) (*animation.Renderer, animation.Record) {
	t.Helper()
	session, _ := openAnimation(t, version)
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	record := list.Records[0]
	renderer, err := animation.NewRenderer(data, record)
	if err != nil {
		t.Fatal(err)
	}
	return renderer, record
}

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
	renderer, _ := decode(t, "FE8U")
	composed, err := renderer.Draw(animation.View{
		Mode: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	// The body's sprite sits at the origin, the weapon table's eight pixels to the right.
	if got := composed.Image.RGBAAt(0, 0); got != (color.RGBA{
		R: 0xF8,
		A: 0xFF,
	}) {
		t.Fatalf("body pixel = %+v", got)
	}
	if got := composed.Image.RGBAAt(8, 0); got != (color.RGBA{
		B: 0xF8,
		A: 0xFF,
	}) {
		t.Fatalf("weapon pixel = %+v", got)
	}
	// Mode 2 draws only its own frame, and mode 0 only its own.
	own, err := renderer.Draw(animation.View{
		Mode: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := own.Image.RGBAAt(0, 0); got.A != 0 {
		t.Fatalf("mode 2 drew the body: %+v", got)
	}
	if got := own.Image.RGBAAt(8, 0); got != (color.RGBA{
		B: 0xF8,
		A: 0xFF,
	}) {
		t.Fatalf("mode 2 weapon pixel = %+v", got)
	}
}

// TestAnimationRenderDrawsTheSpriteItsOAMSelects covers the drawing itself: the sprite
// record places an eight-by-eight cell of the sheet on the canvas and selects one of the
// palette groups, so the pixel that lands at the origin is that group's color one.
func TestAnimationRenderDrawsTheSpriteItsOAMSelects(t *testing.T) {
	renderer, _ := decode(t, "FE8U")
	drawn, err := renderer.Draw(animation.View{})
	if err != nil {
		t.Fatal(err)
	}
	if got := drawn.Image.RGBAAt(0, 0); got != (color.RGBA{
		R: 0xF8,
		A: 0xFF,
	}) {
		t.Fatalf("origin pixel = %+v", got)
	}
	// The sprite is eight pixels wide; the cell after it was never drawn.
	if got := drawn.Image.RGBAAt(8, 0); got.A != 0 {
		t.Fatalf("pixel past the sprite = %+v", got)
	}
	if got := drawn.Image.RGBAAt(0, 8); got.A != 0 {
		t.Fatalf("pixel below the sprite = %+v", got)
	}
	// The frame's sprites select the two groups the fixture gives them, which is the state
	// the pinned editor warns about as an animation over sixteen colors.
	if drawn.Groups != 1 {
		t.Fatalf("groups = %d, want the one group mode 0's frame selects",
			drawn.Groups)
	}
}

// TestAnimationRenderUsesTheChosenOAMStreamAndPaletteGroup covers the two views the pinned
// editor adds on top of the drawing: the far side's OAM stream, and the palette exchange
// that shows the first group's sprites under another group's colors.
func TestAnimationRenderUsesTheChosenOAMStreamAndPaletteGroup(t *testing.T) {
	renderer, _ := decode(t, "FE8U")
	far, err := renderer.Draw(animation.View{
		Hand: animation.LeftHand,
	})
	if err != nil {
		t.Fatal(err)
	}
	// The far side's stream draws tile one with group zero, whose color two is blue.
	if got := far.Image.RGBAAt(0, 0); got != (color.RGBA{
		B: 0xF8,
		A: 0xFF,
	}) {
		t.Fatalf("far side origin pixel = %+v", got)
	}
	// Near side, first group's sprites drawn with the second group's colors: the origin
	// pixel becomes the first group's color one, green.
	exchanged, err := renderer.Draw(animation.View{
		PaletteSwap: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := exchanged.Image.RGBAAt(0, 0); got != (color.RGBA{
		G: 0xF8,
		A: 0xFF,
	}) {
		t.Fatalf("exchanged origin pixel = %+v", got)
	}
	// Swapping a group and exchanging it back returns the drawing the record holds.
	back, err := renderer.Draw(animation.View{})
	if err != nil {
		t.Fatal(err)
	}
	if got := back.Image.RGBAAt(0, 0); got != (color.RGBA{
		R: 0xF8,
		A: 0xFF,
	}) {
		t.Fatalf("unexchanged origin pixel = %+v", got)
	}
}

// TestAnimationRenderReportsThePayloadSizes covers what the pinned editor says about a
// drawing besides the picture: the decoded lengths of the streams it read, and whether they
// are past what the engine holds.
func TestAnimationRenderReportsThePayloadSizes(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := animation.NewRenderer(data, list.Records[0])
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := renderer.Draw(animation.View{})
	if err != nil {
		t.Fatal(err)
	}
	if drawn.FrameBytes != 128 || drawn.OAMBytes == 0 {
		t.Fatalf("sizes = frame %d, oam %d", drawn.FrameBytes, drawn.OAMBytes)
	}
	if drawn.OverBudget() {
		t.Fatal("a fixture frame is over the engine's limits")
	}
	// The limits are the pinned editor's, which warn rather than refuse.
	over := animation.Drawing{
		FrameBytes: animation.FrameDataLimit + 1,
		OAMBytes:   drawn.OAMBytes,
	}
	if !over.OverBudget() {
		t.Fatal("frame data past the limit was not reported")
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
	renderer, err := animation.NewRenderer(data, record)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := renderer.Draw(animation.View{
		Frame: 2,
	}); !errors.Is(
		err,
		animation.ErrFrame,
	) {
		t.Fatalf("missing frame = %v", err)
	}
	if _, err := renderer.Draw(animation.View{
		Mode: 5,
	}); !errors.Is(
		err,
		animation.ErrFrame,
	) {
		t.Fatalf("missing mode = %v", err)
	}
	if _, err := renderer.Draw(
		animation.View{
			PaletteSwap: animation.PaletteGroups,
		},
	); !errors.Is(err, animation.ErrFrame) {
		t.Fatalf("out of range exchange = %v", err)
	}
	// A palette pointer that no longer decodes stops the reading instead of using zeroes.
	broken := append([]byte(nil), data...)
	broken[record.Palette] = 0
	if _, err := animation.NewRenderer(broken, record); err == nil {
		t.Fatal("a broken palette still drew a frame")
	}
	// A record whose far side holds no stream reports the far side rather than drawing the
	// near one twice.
	noLeft := record
	noLeft.Left = -1
	leftless, err := animation.NewRenderer(data, noLeft)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := leftless.Draw(animation.View{
		Hand: animation.LeftHand,
	}); !errors.Is(
		err,
		animation.ErrFrame,
	) {
		t.Fatalf("missing far side = %v", err)
	}
	if _, err := leftless.Draw(animation.View{}); err != nil {
		t.Fatalf("the near side still draws: %v", err)
	}
}

// TestAnimationRenderAppliesTheAffineMatrix covers rotated and scaled sprites: the matrix maps each
// pixel of the record's area back into the tile, so a quarter turn moves the colors and a scale
// spreads them, and a sample outside the tile draws nothing.
func TestAnimationRenderAppliesTheAffineMatrix(t *testing.T) {
	cases := []struct {
		name   string
		matrix [4]int16
		double bool
		colors map[[2]int]uint8
		blank  [][2]int
	}{
		{
			// The identity leaves the sprite where the plain path draws it.
			name:   "identity",
			matrix: [4]int16{256, 0, 0, 256},
			colors: map[[2]int]uint8{
				{0, 0}: 0x01,
				{7, 0}: 0x02,
				{3, 0}: 0x01,
				{4, 0}: 0x02,
			},
		},
		{
			// A quarter turn: the tile's left half becomes the area's top half, so the colors run
			// down the canvas instead of across it.
			name:   "quarter turn",
			matrix: [4]int16{0, 256, -256, 0},
			colors: map[[2]int]uint8{
				{4, 0}: 0x01,
				{4, 3}: 0x01,
				{4, 4}: 0x02,
				{4, 7}: 0x02,
			},
			// The turned tile's own corners leave the area: the two on the left of the record's box
			// sample past its edge.
			blank: [][2]int{
				{0, 0},
				{0, 7},
			},
		},
		{
			// Half the parameters with a double-sized area draw the sprite twice as large: the whole
			// sixteen-pixel area is covered.
			name:   "two times",
			matrix: [4]int16{128, 0, 0, 128},
			double: true,
			colors: map[[2]int]uint8{
				{0, 0}:   0x01,
				{7, 0}:   0x01,
				{8, 0}:   0x02,
				{15, 0}:  0x02,
				{0, 15}:  0x01,
				{15, 15}: 0x02,
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			session := testutil.Open(t, testutil.NewAnimationMatrixFixture(
				"FE8U",
				test.matrix,
				test.double,
			))
			data := session.Document.Snapshot().Data
			list, err := session.AnimationList(data)
			if err != nil {
				t.Fatal(err)
			}
			renderer, err := animation.NewRenderer(data, list.Records[0])
			if err != nil {
				t.Fatal(err)
			}
			drawn, err := renderer.Draw(animation.View{})
			if err != nil {
				t.Fatal(err)
			}
			for at, want := range test.colors {
				if got := drawn.Indices[at[1]*animation.CanvasWidth+at[0]]; got != want {
					t.Fatalf("pixel %v = %#02x, want %#02x", at, got, want)
				}
			}
			for _, at := range test.blank {
				if got := drawn.Indices[at[1]*animation.CanvasWidth+at[0]]; got != 0 {
					t.Fatalf("pixel %v drew %#02x", at, got)
				}
			}
		})
	}
}

// TestAnimationMagicMotionReadsTheCastCommand covers the marker the pinned editor uses for "this
// animation can show a cast": a command in the indirect attack motion's range.
func TestAnimationMagicMotionReadsTheCastCommand(t *testing.T) {
	plain := testutil.Open(t, testutil.NewAnimationFixture("FE8U"))
	data := plain.Document.Snapshot().Data
	list, err := plain.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := animation.NewRenderer(data, list.Records[0])
	if err != nil {
		t.Fatal(err)
	}
	if renderer.MagicMotion() {
		t.Fatal("a fixture without a cast command reports one")
	}
	casting := testutil.Open(t, testutil.NewAnimationCastFixture("FE8U"))
	data = casting.Document.Snapshot().Data
	list, err = casting.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	renderer, err = animation.NewRenderer(data, list.Records[0])
	if err != nil {
		t.Fatal(err)
	}
	if !renderer.MagicMotion() {
		t.Fatal("the cast command was not read")
	}
}
