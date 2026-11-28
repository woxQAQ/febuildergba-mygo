package patch

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/png"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// ErrImage marks a picture that does not fit the slot a definition names, or a
// slot whose current content is not the picture the definition describes.
var ErrImage = fault.Code{
	ID:   "game.invalid_patch_image",
	Kind: fault.InvalidData,
}

// paletteSize is one 4bpp palette row: sixteen BGR555 entries.
const paletteSize = 16 * 2

// CurrentImage decodes the picture the definition's slot holds now, so the
// operator can see what an import replaces. Only the parts this build writes are
// read: the picture, its palette, and the slot bounds.
func (e *Editor) CurrentImage(d *Definition) (result *image.RGBA, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.read_patch_image",
			fault.Context{Path: d.Path},
		)
	}()
	if d == nil || d.Install == nil || d.Install.Image == nil {
		return nil, ErrImage
	}
	spec := d.Install.Image
	snapshot := e.context.Capture()
	if err = e.context.Validate(snapshot.Data); err != nil {
		return nil, err
	}
	target, err := e.slotTarget(snapshot.Data, d, spec.Image)
	if err != nil {
		return nil, err
	}
	palette, err := e.paletteBytes(snapshot.Data, d, spec)
	if err != nil {
		return nil, err
	}
	tiles, err := partBytes(snapshot.Data, d, target, spec.Image.Compressed,
		spec.Width*spec.Height/2)
	if err != nil {
		return nil, err
	}
	decoded, err := e.renderPicture(snapshot.Data, d, spec, tiles, palette)
	if err != nil {
		return nil, err
	}
	return decoded, nil
}

// renderPicture draws the picture the slot holds. A slot with a tile map is
// drawn through it, which is the only way a shared or reordered tile blob shows
// what the game shows; a slot without one draws its tiles in reading order and
// therefore holds at most one palette row.
func (e *Editor) renderPicture(
	data []byte,
	d *Definition,
	spec *ImageInstall,
	tiles, palette []byte,
) (*image.RGBA, error) {
	fail := func(err error) (*image.RGBA, error) {
		return nil, fault.New(ErrImage, "game.read_patch_image", fault.Context{
			Path:  d.Path,
			Range: &fault.Range{Length: len(tiles), Size: len(data)},
		}, err)
	}
	if spec.TSA.Present() {
		if spec.TSA.Header {
			return nil, unsupportedPart(d, "header tsa")
		}
		mapAt, err := e.slotTarget(data, d, spec.TSA)
		if err != nil {
			return nil, err
		}
		entries, err := partBytes(data, d, mapAt, spec.TSA.Compressed,
			tileMapSize(spec))
		if err != nil {
			return nil, err
		}
		map_, err := tileMap(entries)
		if err != nil {
			return fail(err)
		}
		decoded, err := gba.Background4BPP(
			tiles,
			palette,
			map_,
			spec.Width/8,
			spec.Height/8,
		)
		if err != nil {
			return fail(err)
		}
		return decoded, nil
	}
	if spec.Palettes > 1 {
		// Palette banks only make sense through a tile map.
		return nil, unsupportedPart(d, "palettes")
	}
	decoded, err := gba.Tiles4BPP(tiles, palette, spec.Width, spec.Height)
	if err != nil {
		return fail(err)
	}
	return decoded, nil
}

// tileMapSize is the byte length of the tile map a definition declares.
func tileMapSize(
	spec *ImageInstall,
) int {
	return (spec.Width / 8) * (spec.Height / 8) * 2
}

// tileMap reads the words of a stored tile map.
func tileMap(entries []byte) ([]uint16, error) {
	if len(entries)%2 != 0 {
		return nil, gba.ErrGraphics
	}
	words := make([]uint16, len(entries)/2)
	for index := range words {
		words[index] = binary.LittleEndian.Uint16(entries[index*2:])
	}
	return words, nil
}

// tileMapEntries is the tile map a freshly imported picture needs: its tiles in
// reading order, in the first palette bank.
func tileMapEntries(spec *ImageInstall) []byte {
	tiles := spec.Width / 8 * (spec.Height / 8)
	entries := make([]byte, tiles*2)
	for index := range tiles {
		binary.LittleEndian.PutUint16(
			entries[index*2:],
			uint16(index),
		) // #nosec G115 -- 10-bit tile index.
	}
	return entries
}

// PlanImageInstall encodes an imported PNG into the definition's slots. The
// picture and the parts the definition does not keep are appended and pointed at,
// so bytes another reference shares stay as they are; a palette the definition
// stores at a fixed address is written there and reviewed like any other
// in-place write.
func (e *Editor) PlanImageInstall(
	d *Definition,
	content []byte,
) (result *InstallPlan, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_patch_install",
			fault.Context{Path: d.Path},
		)
	}()
	if d == nil || d.Install == nil || d.Install.Image == nil {
		return nil, ErrImage
	}
	spec := d.Install.Image
	// The legacy page is a picture editor; the parts it cannot write yet are
	// refused rather than approximated, because a wrong tile map or second frame
	// shows as a corrupted picture.
	switch {
	case spec.TSA.Header:
		return nil, unsupportedPart(d, "header tsa")
	case spec.Second.Present():
		return nil, unsupportedPart(d, "second")
	case spec.Palettes > 1:
		return nil, unsupportedPart(d, "palettes")
	}
	snapshot := e.context.Capture()
	if err = e.context.Validate(snapshot.Data); err != nil {
		return nil, err
	}
	source, err := decodePNG(content)
	if err != nil {
		return nil, err
	}
	if bounds := source.Bounds(); bounds.Dx() != spec.Width ||
		bounds.Dy() != spec.Height {
		return nil, fault.New(
			ErrImage,
			"game.plan_patch_install",
			fault.Context{
				Path:  d.Path,
				Field: "width/height",
			},
			nil,
		)
	}
	palette, tiles, err := e.encodePicture(snapshot.Data, d, source)
	if err != nil {
		return nil, err
	}
	conflicts := &conflictRecorder{check: e.source.ProtectRange}
	protection := romwrite.Protection{}
	if conflicts.check != nil {
		protection.Range = conflicts.protection
	}
	plan := &imagePlan{
		editor:     e,
		definition: d,
		snapshot:   snapshot.Data,
		builder:    romwrite.NewOverwritingBuilder(snapshot.Data, protection),
		owner:      romwrite.Owner{Resource: "patch", ID: -1},
	}
	if moves, err := plan.appendPart(tiles, spec.Image); err != nil {
		return nil, err
	} else {
		plan.moves = append(plan.moves, moves...)
	}
	if !spec.KeepPalette {
		conflicts.operation = 1
		moves, err := plan.writePalette(d, spec, palette)
		if err != nil {
			return nil, err
		}
		plan.moves = append(plan.moves, moves...)
	}
	if spec.TSA.Present() && !spec.KeepTSA {
		conflicts.operation = 2
		entries := tileMapEntries(spec)
		if spec.TSA.Compressed {
			if entries, err = gba.CompressLZ77(entries); err != nil {
				return nil, fault.New(
					ErrImage,
					"game.encode_patch_image",
					fault.Context{
						Path:  d.Path,
						Field: "tsa",
					},
					err,
				)
			}
		}
		moves, err := plan.appendPart(entries, spec.TSA)
		if err != nil {
			return nil, err
		}
		plan.moves = append(plan.moves, moves...)
	}
	install := &InstallPlan{
		commit: edit.NewCommit(
			snapshot.Stamp(),
			"patch.install",
			plan.builder.Plan().Edit,
		),
	}
	install.moves = plan.moves
	install.conflicts = conflicts.conflicts
	install.picture = renderPNG(source)
	return install, nil
}

// imagePlan accumulates the writes of one picture import. The snapshot it reads
// is the one the plan started from, so every slot resolves the same way.
type imagePlan struct {
	editor     *Editor
	definition *Definition
	snapshot   []byte
	builder    *romwrite.Builder
	owner      romwrite.Owner
	moves      []InstallMove
}

// appendPart stores one encoded part past the end of the image and repoints its
// slot, keeping any picture the old address still serves.
func (s *imagePlan) appendPart(
	data []byte,
	slot ImageSlot,
) ([]InstallMove, error) {
	address, err := s.builder.Append(data)
	if err != nil {
		return nil, err
	}
	moves := []InstallMove{{
		Address:  address,
		After:    slices.Clone(data),
		Size:     len(data),
		Appended: true,
	}}
	site, err := s.slotAddress(slot)
	if err != nil {
		return nil, err
	}
	word := binary.LittleEndian.AppendUint32(nil, pointerWord(address))
	if err := s.write(site, word); err != nil {
		return nil, err
	}
	return append(moves, InstallMove{
		Address: site,
		Before:  s.before(site, len(word)),
		After:   word,
		Size:    len(word),
	}), nil
}

// writePalette stores the palette rows the picture uses: at the fixed address a
// definition names, or appended behind its pointer slot.
func (s *imagePlan) writePalette(
	d *Definition,
	spec *ImageInstall,
	palette []byte,
) ([]InstallMove, error) {
	if spec.Palette.Address != "" {
		site, err := s.slotAddress(spec.Palette)
		if err != nil {
			return nil, err
		}
		move := InstallMove{
			Address: site,
			Before:  s.before(site, len(palette)),
			After:   slices.Clone(palette),
			Size:    len(palette),
		}
		if err := s.write(site, palette); err != nil {
			return nil, err
		}
		return []InstallMove{move}, nil
	}
	return s.appendPart(palette, spec.Palette)
}

// write places bytes at an offset through the plan's protections.
func (s *imagePlan) write(offset int, content []byte) error {
	return s.builder.Patch(s.owner, offset, content)
}

// before copies the bytes a write replaces, so the preview can show them.
func (s *imagePlan) before(offset, length int) []byte {
	if !gba.Within(s.snapshot, offset, length) {
		return nil
	}
	return slices.Clone(s.snapshot[offset : offset+length])
}

// slotAddress resolves the offset a slot names, whether it holds a pointer or is
// the address the part occupies.
func (s *imagePlan) slotAddress(slot ImageSlot) (int, error) {
	expr := slot.Pointer
	if expr == "" {
		expr = slot.Address
	}
	return s.editor.catalog.resolve(s.snapshot, s.definition, expr)
}

// encodePicture returns the palette rows and the 4bpp tiles the imported picture
// encodes to. A definition that keeps the ROM's palette quantises nothing: the
// picture has to name colors the retained palette already holds, which is what
// the encoder verifies.
func (e *Editor) encodePicture(
	data []byte,
	d *Definition,
	source image.Image,
) (palette, tiles []byte, err error) {
	if d.Install.Image.KeepPalette {
		if palette, err = e.paletteBytes(data, d, d.Install.Image); err != nil {
			return nil, nil, err
		}
	} else {
		if palette, err = gba.Palette4BPP(source, nil); err != nil {
			return nil, nil, fault.New(
				ErrImage,
				"game.encode_patch_image",
				fault.Context{Path: d.Path, Field: "palette"},
				err,
			)
		}
		source = gba.Quantise4BPP(source)
	}
	if tiles, err = gba.EncodeTiles4BPP(source, palette); err != nil {
		return nil, nil, fault.New(
			ErrImage,
			"game.encode_patch_image",
			fault.Context{Path: d.Path, Field: "image"},
			err,
		)
	}
	if d.Install.Image.Image.Compressed {
		inside := tiles
		if tiles, err = gba.CompressLZ77(inside); err != nil {
			return nil, nil, fault.New(
				ErrImage,
				"game.encode_patch_image",
				fault.Context{Path: d.Path, Field: "image"},
				err,
			)
		}
	}
	return palette, tiles, nil
}

// paletteBytes reads the palette rows the definition's slot holds now.
func (e *Editor) paletteBytes(
	data []byte,
	d *Definition,
	spec *ImageInstall,
) ([]byte, error) {
	offset, err := e.slotTarget(data, d, spec.Palette)
	if err != nil {
		return nil, err
	}
	return partBytes(
		data,
		d,
		offset,
		spec.Palette.Compressed,
		paletteSize*spec.Palettes,
	)
}

// slotTarget resolves a slot to the offset of the bytes it names: the pointer a
// pointer slot holds, or the fixed address itself.
func (e *Editor) slotTarget(
	data []byte,
	d *Definition,
	slot ImageSlot,
) (int, error) {
	site, err := e.catalog.resolve(data, d, slotExpression(slot))
	if err != nil {
		return 0, err
	}
	if slot.Pointer == "" {
		return site, nil
	}
	target, ok := gba.Pointer(data, site)
	if !ok {
		return 0, fault.New(ErrImage, "game.read_patch_image", fault.Context{
			Path:  d.Path,
			Field: slot.Pointer,
			Range: &fault.Range{Offset: site, Length: 4, Size: len(data)},
		}, nil)
	}
	return target, nil
}

// partBytes reads one encoded part, decompressing the LZ77 stream a compressed
// slot holds. length bounds the decoded size; a compressed part may be shorter.
func partBytes(
	data []byte,
	d *Definition,
	offset int,
	compressed bool,
	length int,
) ([]byte, error) {
	if !compressed {
		if !gba.Within(data, offset, length) {
			return nil, fault.New(
				ErrImage,
				"game.read_patch_image",
				fault.Context{
					Path: d.Path,
					Range: &fault.Range{
						Offset: offset,
						Length: length,
						Size:   len(data),
					},
				},
				nil,
			)
		}
		return slices.Clone(data[offset : offset+length]), nil
	}
	if offset < 0 || offset >= len(data) {
		return nil, fault.New(ErrImage, "game.read_patch_image", fault.Context{
			Path: d.Path,
			Range: &fault.Range{
				Offset: offset,
				Length: length,
				Size:   len(data),
			},
		}, nil)
	}
	// The stream carries its own length; a definition may declare a smaller
	// geometry than the stream holds, which the pinned editor renders cropped.
	if !gba.Within(data, offset, 4) {
		return nil, fault.New(ErrImage, "game.read_patch_image", fault.Context{
			Path:  d.Path,
			Range: &fault.Range{Offset: offset, Length: 4, Size: len(data)},
		}, nil)
	}
	size := int(
		data[offset+1],
	) | int(
		data[offset+2],
	)<<8 | int(
		data[offset+3],
	)<<16
	if size < length {
		return nil, fault.New(ErrImage, "game.read_patch_image", fault.Context{
			Path: d.Path,
			Range: &fault.Range{
				Offset: offset,
				Length: length,
				Size:   len(data),
			},
		}, nil)
	}
	decoded, err := gba.DecompressLZ77(data[offset:], size)
	if err != nil {
		return nil, fault.New(ErrImage, "game.read_patch_image", fault.Context{
			Path: d.Path,
			Range: &fault.Range{
				Offset: offset,
				Length: length,
				Size:   len(data),
			},
		}, err)
	}
	return decoded[:length], nil
}

// slotExpression names the offset a slot is resolved from.
func slotExpression(slot ImageSlot) string {
	if slot.Pointer != "" {
		return slot.Pointer
	}
	return slot.Address
}

// renderPNG keeps the imported picture in the form the preview renders.
func renderPNG(source image.Image) *image.RGBA {
	canvas := image.NewRGBA(
		image.Rect(0, 0, source.Bounds().Dx(), source.Bounds().Dy()),
	)
	draw.Draw(canvas, canvas.Bounds(), source, source.Bounds().Min, draw.Src)
	return canvas
}

// decodePNG decodes an imported picture.
func decodePNG(content []byte) (image.Image, error) {
	decoded, err := png.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, fault.New(
			ErrImage,
			"game.decode_patch_image",
			fault.Context{},
			err,
		)
	}
	return decoded, nil
}

// unsupportedPart names a picture part this build does not write yet.
func unsupportedPart(d *Definition, field string) error {
	return fault.New(
		ErrUnsupportedInstall,
		"game.plan_patch_install",
		fault.Context{Path: d.Path, Field: field},
		nil,
	)
}
