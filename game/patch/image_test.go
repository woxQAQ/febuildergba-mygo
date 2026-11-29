package patch_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// The fixture's picture slot: a pointer site, the picture it names, and the
// palette row beside it.
const (
	imageSlot   = 0x400000
	paletteSlot = 0x400004
	pictureAt   = 0x401000
	paletteAt   = 0x402000
)

// The fixture picture's two colors; both survive the five-bit channels BGR555
// stores, so a decoded preview compares exactly.
var (
	red = color.NRGBA{
		R: 255,
		G: 0,
		B: 0,
		A: 255,
	}
	blue = color.NRGBA{
		R: 0,
		G: 0,
		B: 255,
		A: 255,
	}
)

// fixturePicture draws the picture the fixture stores: red above blue, so a
// decoded preview is not uniform.
func fixturePicture() image.Image {
	return blocks(red, blue)
}

// blocks draws a 16x16 picture with one color per half.
func blocks(top, bottom color.NRGBA) image.Image {
	canvas := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			value := top
			if y >= 8 {
				value = bottom
			}
			canvas.Set(x, y, value)
		}
	}
	return canvas
}

// pointerWord spells the ROM pointer a slot receives for an offset.
func pointerWord(offset int) uint32 {
	return uint32(0x08000000 + offset) // #nosec G115 -- ROM offsets.
}

// pngBytes encodes a picture the way the operator's file arrives.
func pngBytes(t *testing.T, source image.Image) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// imageSession builds a fixture whose slot holds a picture, using the same
// encoders the install path does.
func imageSession(
	t *testing.T,
	protect func([]byte, romwrite.Owner, romwrite.Range) error,
) (*rom.Document, *patch.Editor) {
	t.Helper()
	fixture := testutil.NewMinimalFE8U()
	palette, err := gba.Palette4BPP(fixturePicture(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tiles, err := gba.EncodeTiles4BPP(
		gba.Quantise4BPP(fixturePicture()),
		palette,
	)
	if err != nil {
		t.Fatal(err)
	}
	fixture.WriteAt(pictureAt, tiles)
	fixture.WriteAt(paletteAt, palette)
	fixture.WritePointer(imageSlot, pictureAt)
	fixture.WritePointer(paletteSlot, paletteAt)
	path := filepath.Join(t.TempDir(), "fixture.gba")
	if err := fixture.Save(path); err != nil {
		t.Fatal(err)
	}
	document, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if protect == nil {
		protect = func([]byte, romwrite.Owner, romwrite.Range) error {
			return nil
		}
	}
	editor := patch.NewEditor(
		edit.New(document, func([]byte) bool {
			return true
		}),
		patch.Catalog{
			FS: fstest.MapFS{},
		},
		patch.Source{
			ProtectRange: protect,
		},
		testutil.TextVersions[0].Format(),
	)
	return document, editor
}

// imageDefinition builds an IMAGE definition over the fixture's slots.
func imageDefinition() *patch.Definition {
	return &patch.Definition{
		Path: "FE8U/test/PATCH_image.json",
		Dir:  "FE8U/test",
		Type: "IMAGE",
		Install: &patch.Install{
			Image: &patch.ImageInstall{
				Width:    16,
				Height:   16,
				Palettes: 1,
				Image: patch.ImageSlot{
					Pointer: "0x400000",
				},
				Palette: patch.ImageSlot{
					Pointer: "0x400004",
				},
			},
		},
	}
}

func TestImageInstallAppendsPictureAndRepoints(t *testing.T) {
	document, editor := imageSession(t, nil)
	before := document.Snapshot()
	plan, err := editor.PlanImageInstall(
		imageDefinition(),
		pngBytes(t, blocks(blue, red)),
	)
	if err != nil {
		t.Fatal(err)
	}
	moves := plan.Moves()
	if len(moves) != 4 {
		t.Fatalf("moves: %+v", moves)
	}
	tiles, slot, palette, paletteSlotMove := moves[0], moves[1], moves[2], moves[3]
	if !tiles.Appended || tiles.Size != 16*16/2 ||
		tiles.Address < len(before.Data) {
		t.Fatalf("picture move: %+v", tiles)
	}
	if slot.Address != imageSlot || slot.Size != 4 {
		t.Fatalf("slot move: %+v", slot)
	}
	got := binary.LittleEndian.Uint32(slot.After)
	if want := pointerWord(tiles.Address); got != want {
		t.Fatalf("slot word: %08X want %08X", got, want)
	}
	if !palette.Appended || palette.Size != 32 {
		t.Fatalf("palette move: %+v", palette)
	}
	if paletteSlotMove.Address != paletteSlot ||
		binary.LittleEndian.Uint32(paletteSlotMove.After) !=
			pointerWord(palette.Address) {
		t.Fatalf("palette slot move: %+v", paletteSlotMove)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	stored, ok := gba.Pointer(after.Data, imageSlot)
	if !ok || stored != tiles.Address {
		t.Fatalf("slot points at %X want %X", stored, tiles.Address)
	}
	// The picture decodes back from the slot the install left behind, and its
	// halves still name the colors that were imported.
	decoded, err := editor.CurrentImage(imageDefinition())
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != image.Rect(0, 0, 16, 16) {
		t.Fatalf("decoded bounds: %v", decoded.Bounds())
	}
	top := color.NRGBAModel.Convert(decoded.At(0, 0)).(color.NRGBA)
	bottom := color.NRGBAModel.Convert(decoded.At(0, 15)).(color.NRGBA)
	if top != blue || bottom != red {
		t.Fatalf("decoded colors: %v %v", top, bottom)
	}
	// The old picture is untouched, so references that still name it keep
	// working.
	if !bytes.Equal(
		after.Data[pictureAt:pictureAt+len(before.Data[pictureAt:pictureAt])],
		before.Data[pictureAt:pictureAt+len(before.Data[pictureAt:pictureAt])],
	) {
		t.Fatal("old picture changed")
	}
	if !document.Undo() ||
		!bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the slot and file length")
	}
}

func TestImageInstallKeepsPaletteAndRefusesOtherColors(t *testing.T) {
	document, editor := imageSession(t, nil)
	definition := imageDefinition()
	definition.Install.Image.KeepPalette = true
	before := document.Snapshot()
	plan, err := editor.PlanImageInstall(
		definition,
		pngBytes(t, fixturePicture()),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, move := range plan.Moves() {
		if move.Address == paletteSlot {
			t.Fatalf("kept palette was repointed: %+v", move)
		}
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	if !bytes.Equal(
		after.Data[paletteAt:paletteAt+32],
		before.Data[paletteAt:paletteAt+32],
	) {
		t.Fatal("kept palette changed")
	}
	// A color the retained palette does not hold cannot be stored.
	if _, err := editor.PlanImageInstall(
		definition,
		pngBytes(t, blocks(color.NRGBA{
			G: 255,
			A: 255,
		}, red)),
	); fault.CodeOf(err) != patch.ErrImage {
		t.Fatalf("unmatched color: %v", err)
	}
}

func TestImageInstallWritesFixedPaletteInPlace(t *testing.T) {
	document, editor := imageSession(
		t,
		claimingProtection("classes", paletteAt, paletteAt+32),
	)
	definition := imageDefinition()
	definition.Install.Image.Palette = patch.ImageSlot{
		Address: "0x402000",
	}
	plan, err := editor.PlanImageInstall(
		definition,
		pngBytes(t, blocks(red, blue)),
	)
	if err != nil {
		t.Fatalf("claimed palette was not planned: %v", err)
	}
	if conflicts := plan.Conflicts(); len(conflicts) != 1 ||
		conflicts[0].Resource != "classes" {
		t.Fatalf("conflicts: %+v", conflicts)
	}
	found := false
	for _, move := range plan.Moves() {
		if move.Address == paletteAt && !move.Appended && move.Size == 32 {
			found = true
		}
	}
	if !found {
		t.Fatalf("palette was not written in place: %+v", plan.Moves())
	}
	if err := editor.ApplyInstall(plan); fault.CodeOf(err) !=
		patch.ErrConflictsPending {
		t.Fatalf("unauthorized apply: %v", err)
	}
	if err := editor.ApplyAuthorizedInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	if bytes.Equal(after.Data[paletteAt:paletteAt+32], make([]byte, 32)) {
		t.Fatal("palette was not written")
	}
	if !document.Undo() {
		t.Fatal("no history")
	}
}

func TestImageInstallRefusesPartsItCannotWrite(t *testing.T) {
	_, editor := imageSession(t, nil)
	content := pngBytes(t, fixturePicture())
	for _, tc := range []struct {
		name   string
		mutate func(*patch.ImageInstall)
	}{
		// A header map covers two columns fewer than the picture, so a picture
		// narrower than three tiles cannot be stored that way.
		{"header tsa", func(spec *patch.ImageInstall) {
			spec.TSA = patch.ImageSlot{
				Pointer: "0x400008",
				Header:  true,
			}
		}},
		// Palette banks are only reachable through a tile map.
		{"palettes", func(spec *patch.ImageInstall) {
			spec.Palettes = 16
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			definition := imageDefinition()
			tc.mutate(definition.Install.Image)
			if _, err := editor.PlanImageInstall(
				definition,
				content,
			); fault.CodeOf(err) != patch.ErrUnsupportedInstall {
				t.Fatalf("unsupported part planned: %v", err)
			}
		})
	}
}

func TestImageInstallRefusesWrongGeometry(t *testing.T) {
	_, editor := imageSession(t, nil)
	small := image.NewRGBA(image.Rect(0, 0, 8, 8))
	if _, err := editor.PlanImageInstall(
		imageDefinition(),
		pngBytes(t, small),
	); fault.CodeOf(err) != patch.ErrImage {
		t.Fatalf("geometry: %v", err)
	}
	if _, err := editor.PlanImageInstall(
		imageDefinition(),
		[]byte("not a png"),
	); fault.CodeOf(err) != patch.ErrImage {
		t.Fatalf("content: %v", err)
	}
}

// TestImageInstallWritesItsTileMap covers a slot whose picture is shown through a
// tile map: the import writes the map its own tile order needs, so the picture
// reads back unchanged.
func TestImageInstallWritesItsTileMap(t *testing.T) {
	for _, compressed := range []bool{
		false,
		true,
	} {
		name := "plain"
		if compressed {
			name = "compressed"
		}
		t.Run(name, func(t *testing.T) {
			document, editor := imageSession(t, nil)
			definition := imageDefinition()
			definition.Install.Image.TSA = patch.ImageSlot{
				Pointer:    "0x400008",
				Compressed: compressed,
			}
			plan, err := editor.PlanImageInstall(
				definition,
				pngBytes(t, blocks(blue, red)),
			)
			if err != nil {
				t.Fatal(err)
			}
			moves := plan.Moves()
			if len(moves) != 6 {
				t.Fatalf("moves: %+v", moves)
			}
			entries := moves[4]
			if !entries.Appended {
				t.Fatalf("tile map move: %+v", entries)
			}
			// Four tiles for a 16x16 picture.
			if !compressed && entries.Size != 8 {
				t.Fatalf("tile map size: %+v", entries)
			}
			if compressed && moves[4].After[0] != 0x10 {
				t.Fatalf("tile map is not an LZ77 stream: %X", moves[4].After)
			}
			if err := editor.ApplyInstall(plan); err != nil {
				t.Fatal(err)
			}
			after := document.Snapshot()
			mapAt, ok := gba.Pointer(after.Data, 0x400008)
			if !ok || mapAt != entries.Address {
				t.Fatalf(
					"tile map slot points at %X want %X",
					mapAt,
					entries.Address,
				)
			}
			if !compressed {
				want := []byte{
					0,
					0,
					1,
					0,
					2,
					0,
					3,
					0,
				}
				if !bytes.Equal(after.Data[mapAt:mapAt+len(want)], want) {
					t.Fatalf(
						"tile map: %X want %X",
						after.Data[mapAt:mapAt+len(want)],
						want,
					)
				}
			}
			// Reading the slot back goes through the map, which the import wrote
			// for exactly this tile order.
			decoded, err := editor.CurrentImage(definition)
			if err != nil {
				t.Fatal(err)
			}
			top := color.NRGBAModel.Convert(decoded.At(0, 0)).(color.NRGBA)
			bottom := color.NRGBAModel.Convert(decoded.At(0, 15)).(color.NRGBA)
			if top != blue || bottom != red {
				t.Fatalf("decoded colors: %v %v", top, bottom)
			}
		})
	}
}

// A slot that no longer holds a pointer is reported rather than decoded as
// whatever the bytes happen to be.
func TestCurrentImageNeedsAPointerSlot(t *testing.T) {
	document, editor := imageSession(t, nil)
	if err := document.Apply(
		document.State().Revision,
		"test",
		[]rom.Change{
			{
				Offset: imageSlot,
				Data: []byte{
					0x12,
					0x34,
					0x56,
					0x78,
				},
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	if _, err := editor.CurrentImage(imageDefinition()); fault.CodeOf(err) !=
		patch.ErrImage {
		t.Fatalf("dangling slot: %v", err)
	}
}

// widePicture draws a picture of the given geometry from a small set of colors:
// each tile holds one color, so a palette-bank import has to spread them.
func widePicture(width, height int) image.Image {
	colors := []color.NRGBA{
		{
			R: 255,
			A: 255,
		},
		{
			G: 255,
			A: 255,
		},
		{
			B: 255,
			A: 255,
		},
		{
			R: 255,
			G: 255,
			A: 255,
		},
		{
			B: 255,
			G: 255,
			A: 255,
		},
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			canvas.Set(x, y, colors[(x/8*3+y/8)%len(colors)])
		}
	}
	return canvas
}

// sizedImageSession builds a fixture whose picture slot holds the given picture.
func sizedImageSession(
	t *testing.T,
	picture image.Image,
) (*rom.Document, *patch.Editor) {
	t.Helper()
	fixture := testutil.NewMinimalFE8U()
	palette, err := gba.Palette4BPP(picture, nil)
	if err != nil {
		t.Fatal(err)
	}
	tiles, err := gba.EncodeTiles4BPP(gba.Quantise4BPP(picture), palette)
	if err != nil {
		t.Fatal(err)
	}
	fixture.WriteAt(pictureAt, tiles)
	fixture.WriteAt(paletteAt, palette)
	fixture.WritePointer(imageSlot, pictureAt)
	fixture.WritePointer(paletteSlot, paletteAt)
	path := filepath.Join(t.TempDir(), "fixture.gba")
	if err := fixture.Save(path); err != nil {
		t.Fatal(err)
	}
	document, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	editor := patch.NewEditor(
		edit.New(document, func([]byte) bool {
			return true
		}),
		patch.Catalog{
			FS: fstest.MapFS{},
		},
		patch.Source{
			ProtectRange: func([]byte, romwrite.Owner, romwrite.Range) error {
				return nil
			},
		},
		testutil.TextVersions[0].Format(),
	)
	return document, editor
}

// TestImageInstallWritesHeaderTileMap covers a slot whose map is stored in the
// header form: the import writes the header, then the covered rows, and the slot
// reads the same picture back.
func TestImageInstallWritesHeaderTileMap(t *testing.T) {
	source := widePicture(256, 160)
	document, editor := sizedImageSession(t, source)
	definition := &patch.Definition{
		Path: "FE8J/test/PATCH_image.json",
		Dir:  "FE8J/test",
		Type: "IMAGE",
		Install: &patch.Install{
			Image: &patch.ImageInstall{
				Width:    256,
				Height:   160,
				Palettes: 1,
				Image: patch.ImageSlot{
					Pointer: "0x400000",
				},
				Palette: patch.ImageSlot{
					Pointer: "0x400004",
				},
				TSA: patch.ImageSlot{
					Pointer: "0x400008",
					Header:  true,
				},
			},
		},
	}
	plan, err := editor.PlanImageInstall(definition, pngBytes(t, source))
	if err != nil {
		t.Fatal(err)
	}
	var entries patch.InstallMove
	for _, move := range plan.Moves() {
		if move.Address == 0x400008 {
			continue
		}
		if move.Appended && move.Size == 2+(256/8-2)*(160/8)*2 {
			entries = move
		}
	}
	if entries.Size == 0 {
		t.Fatalf("header map not planned: %+v", plan.Moves())
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	// The two-byte header names the covered extent: columns minus the margin,
	// and every row.
	mapAt, ok := gba.Pointer(after.Data, 0x400008)
	if !ok || mapAt != entries.Address {
		t.Fatalf("map slot points at %X want %X", mapAt, entries.Address)
	}
	if got := after.Data[mapAt : mapAt+2]; got[0] != 256/8-2-1 ||
		got[1] != 160/8-1 {
		t.Fatalf("header: %v", got)
	}
	// The first stored row is the bottom one, one full grid row before it.
	stored := after.Data[mapAt+2:]
	if word := binary.LittleEndian.Uint16(
		stored[(160/8-1)*(256/8-2)*2:],
	); word != 0 {
		t.Fatalf("bottom row starts with tile %d", word&0x3FF)
	}
	// Reading the slot back draws the picture through the map the import wrote,
	// leaving only the margin columns to whatever the ROM held.
	decoded, err := editor.CurrentImage(definition)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != source.Bounds() {
		t.Fatalf("decoded bounds: %v", decoded.Bounds())
	}
	margin := (256/8 - 2) * 8
	for y := 0; y < 160; y += 8 {
		for x := 0; x < margin; x += 8 {
			got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			want := color.NRGBAModel.Convert(source.At(x, y)).(color.NRGBA)
			if got != want {
				t.Fatalf("tile at %d,%d: %v want %v", x, y, got, want)
			}
		}
	}
}

// TestImageInstallSpreadsPaletteBanks covers a slot with several palette rows: the
// import assigns each tile the bank its colors need and spells the bank into the
// map entry.
func TestImageInstallSpreadsPaletteBanks(t *testing.T) {
	// Sixteen colors in one picture need more than one bank.
	source := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			// Each tile keeps to its own set of eight colors, all of them
			// representable in the five-bit channels a palette stores.
			slot := (x / 8) * 8
			value := uint8(8 * (1 + (y % 8)))
			color := []color.NRGBA{
				{
					R: value,
					A: 255,
				},
				{
					G: value,
					A: 255,
				},
			}[x/8%2]
			color.R = color.R + uint8(slot)
			source.Set(x, y, color)
		}
	}
	document, editor := sizedImageSession(t, blocks(red, blue))
	definition := &patch.Definition{
		Path: "FE8U/test/PATCH_image.json",
		Dir:  "FE8U/test",
		Type: "IMAGE",
		Install: &patch.Install{
			Image: &patch.ImageInstall{
				Width:    32,
				Height:   16,
				Palettes: 16,
				Image: patch.ImageSlot{
					Pointer:    "0x400000",
					Compressed: true,
				},
				Palette: patch.ImageSlot{
					Pointer: "0x400004",
				},
				TSA: patch.ImageSlot{
					Pointer:    "0x400008",
					Compressed: true,
				},
			},
		},
	}
	plan, err := editor.PlanImageInstall(definition, pngBytes(t, source))
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	// The palette slot holds sixteen banks of sixteen colors.
	paletteAt, ok := gba.Pointer(after.Data, 0x400004)
	if !ok {
		t.Fatal("palette slot")
	}
	used := 0
	for bank := range 16 {
		for slot := 1; slot < 16; slot++ {
			if binary.LittleEndian.Uint16(
				after.Data[paletteAt+bank*32+slot*2:],
			) != 0 {
				used++
			}
		}
	}
	if used < 16 {
		t.Fatalf("palette banks hold %d colors", used)
	}
	// The map names the bank each tile uses.
	mapAt, ok := gba.Pointer(after.Data, 0x400008)
	if !ok {
		t.Fatal("map slot")
	}
	entries, err := gba.DecompressLZ77(after.Data[mapAt:], 8*2)
	if err != nil {
		t.Fatal(err)
	}
	banks := map[int]bool{}
	for index := range 4 {
		banks[int(binary.LittleEndian.Uint16(entries[index*2:])>>12)] = true
	}
	if len(banks) < 2 {
		t.Fatalf("tiles share one bank: %v", banks)
	}
	// The picture reads back through the banks the import assigned.
	decoded, err := editor.CurrentImage(definition)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 16; y += 8 {
		for x := 0; x < 32; x += 8 {
			got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			want := color.NRGBAModel.Convert(source.At(x, y)).(color.NRGBA)
			if got != want {
				t.Fatalf("tile at %d,%d: %v want %v", x, y, got, want)
			}
		}
	}
}

// TestImageInstallLeavesTheSecondFrameAlone keeps the second picture slot as the
// definition declares it: an import fills the main picture only.
func TestImageInstallLeavesTheSecondFrameAlone(t *testing.T) {
	document, editor := imageSession(t, nil)
	definition := imageDefinition()
	definition.Install.Image.Second = patch.ImageSlot{
		Pointer: "0x40000C",
	}
	before := document.Snapshot()
	plan, err := editor.PlanImageInstall(
		definition,
		pngBytes(t, blocks(blue, red)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	if !bytes.Equal(
		after.Data[0x40000C:0x400010],
		before.Data[0x40000C:0x400010],
	) {
		t.Fatal("second frame slot was written")
	}
}
