package maps

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// PaletteSize is the native ten-bank map palette: five normal and five fogged.
const (
	PaletteSize   = 10 * 16 * 2
	MaxPalettePNG = 1 << 20
)

// PaletteSection selects color slots without changing their native order.
type PaletteSection int

const (
	NormalPalette PaletteSection = iota
	FogPalette
	AllPalettes
)

func (section PaletteSection) colors() (start, count int, ok bool) {
	switch section {
	case NormalPalette:
		return 0, 80, true
	case FogPalette:
		return 80, 80, true
	case AllPalettes:
		return 0, 160, true
	default:
		return 0, 0, false
	}
}

var (
	ErrPalettePNG = fault.Code{
		ID:   "game.map_palette_png",
		Kind: fault.InvalidInput,
	}
	ErrPaletteSize = fault.Code{
		ID:   "game.map_palette_size",
		Kind: fault.InvalidInput,
	}
	ErrPalettePixels = fault.Code{
		ID:   "game.map_palette_pixels",
		Kind: fault.InvalidInput,
	}
	ErrPaletteColors = fault.Code{
		ID:   "game.map_palette_colors",
		Kind: fault.InvalidInput,
	}
)

// Palette is an immutable source for PNG work. Its optional map resources are
// independent from the palette contract, so a broken map cannot block colors.
type Palette struct {
	binding      edit.Stamp
	chapter      int
	pointer      int
	address      int
	original     []byte
	resources    mapResources
	resourcesErr error
	layoutErr    error
}

func (s *Editor) Palette(chapter int) (result *Palette, err error) {
	defer func() {
		err = fault.Wrap(err, "game.read_map_palette", fault.Context{
			Resource: PaletteField,
		})
	}()
	s.Refresh()
	if err := s.context.Validate(s.image.Data); err != nil {
		return nil, err
	}
	_, row, _, err := s.records.Resolve(records.Chapters, chapter, PaletteField)
	if err != nil {
		return nil, err
	}
	list, ok := gba.Pointer(s.image.Data, s.format.Palette)
	if !ok || list < 0xC0 || list%4 != 0 {
		return nil, ErrMap
	}
	site := list + int(s.image.Data[row.Address+6])*4
	address, ok := gba.Pointer(s.image.Data, site)
	if !ok || address < 0xC0 || address%2 != 0 ||
		!gba.Within(s.image.Data, address, PaletteSize) {
		return nil, ErrMap
	}
	p := &Palette{
		binding:  s.image.Stamp(),
		chapter:  chapter,
		pointer:  site,
		address:  address,
		original: bytes.Clone(s.image.Data[address : address+PaletteSize]),
	}
	p.resources, p.resourcesErr = s.format.tilesetResources(
		s.image.Data,
		row.Address,
	)
	p.resources.palette = p.original
	if p.resourcesErr == nil {
		p.resources.layout, p.layoutErr = mapCompressed(
			s.image.Data,
			s.format.Layout,
			s.image.Data[row.Address+8],
			LayoutField,
			maxMapBytes,
		)
		p.resources.layoutID = int(s.image.Data[row.Address+8])
	}
	return p, nil
}

func (p *Palette) Current(
	s *Editor,
) bool {
	return p != nil && p.binding.Current(s.context)
}

func mapPaletteColor(data []byte, index int) color.RGBA {
	word := binary.LittleEndian.Uint16(data[index*2:])
	expand := func(value uint16) uint8 {
		return uint8((value<<3 | value>>2) & 255)
	}
	return color.RGBA{
		R: expand(word & 31),
		G: expand(word >> 5 & 31),
		B: expand(word >> 10 & 31),
		A: 255,
	}
}

// paletteChart gives each native slot its own index, including duplicate colors
// and color zero. Every patch is 8x8; all background colors are opaque.
func paletteChart(
	data []byte,
	section PaletteSection,
) (*image.Paletted, error) {
	start, count, ok := section.colors()
	if !ok {
		return nil, edit.ErrValue
	}
	colors := make(color.Palette, count)
	for i := range colors {
		colors[i] = mapPaletteColor(data, start+i)
	}
	out := image.NewPaletted(image.Rect(0, 0, 128, count/16*8), colors)
	for y := range out.Bounds().Dy() {
		for x := range out.Bounds().Dx() {
			out.SetColorIndex(x, y, byte(y/8*16+x/8))
		}
	}
	return out, nil
}

func (p *Palette) Image(section PaletteSection) (*image.Paletted, error) {
	return paletteChart(p.original, section)
}

func (p *Palette) PNG(section PaletteSection) ([]byte, error) {
	chart, err := p.Image(section)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	if err := png.Encode(&output, chart); err != nil {
		return nil, fault.New(
			ErrPalettePNG,
			"game.encode_map_palette",
			fault.Context{},
			err,
		)
	}
	return output.Bytes(), nil
}

// PaletteDraft replaces only the chosen slots. The opposite tone, unused color
// bits and every source byte outside the 320-byte native palette remain intact.

func (p *Palette) ImportPNG(
	section PaletteSection,
	content []byte,
) (*PaletteDraft, error) {
	start, count, ok := section.colors()
	if !ok {
		return nil, edit.ErrValue
	}
	if len(content) == 0 || len(content) > MaxPalettePNG {
		return nil, ErrPaletteSize
	}
	config, err := png.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return nil, fault.New(
			ErrPalettePNG,
			"game.decode_map_palette",
			fault.Context{},
			err,
		)
	}
	if config.Width != 128 || config.Height != count/16*8 {
		return nil, ErrPaletteSize
	}
	decoded, err := png.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, fault.New(
			ErrPalettePNG,
			"game.decode_map_palette",
			fault.Context{},
			err,
		)
	}
	chart, ok := decoded.(*image.Paletted)
	if !ok {
		return nil, ErrPalettePNG
	}
	for y := range config.Height {
		for x := range config.Width {
			if chart.ColorIndexAt(x, y) != byte(y/8*16+x/8) {
				return nil, ErrPalettePixels
			}
		}
	}
	if len(chart.Palette) < count {
		return nil, ErrPaletteColors
	}
	result, err := replacePaletteColors(
		p.original,
		start,
		chart.Palette[:count],
	)
	if err != nil {
		return nil, err
	}
	return &PaletteDraft{
		source:  p,
		section: section,
		content: result,
	}, nil
}

// replacePaletteColors preserves the native halfword's unused high bit.
func replacePaletteColors(
	original []byte,
	start int,
	colors color.Palette,
) ([]byte, error) {
	if start < 0 || start+len(colors) > len(original)/2 {
		return nil, edit.ErrValue
	}
	result := bytes.Clone(original)
	for index, value := range colors {
		pixel := color.NRGBAModel.Convert(value).(color.NRGBA)
		if pixel.A != 255 {
			return nil, ErrPaletteColors
		}
		quantize := func(value uint8) uint16 {
			return (uint16(value)*31 + 127) / 255
		}
		word := quantize(pixel.R) | quantize(pixel.G)<<5 | quantize(pixel.B)<<10
		at := (start + index) * 2
		word |= binary.LittleEndian.Uint16(result[at:]) & 0x8000
		binary.LittleEndian.PutUint16(result[at:], word)
	}
	return result, nil
}

func paletteChanges(before, after []byte) []PaletteChange {
	var changes []PaletteChange
	for index := range len(before) / 2 {
		original, replacement := mapPaletteColor(
			before,
			index,
		), mapPaletteColor(
			after,
			index,
		)
		if original != replacement {
			changes = append(
				changes,
				PaletteChange{
					Index:  index,
					Before: original,
					After:  replacement,
				},
			)
		}
	}
	return changes
}

func (p *Palette) preview(data []byte, section PaletteSection) PalettePreview {
	if section != NormalPalette && section != FogPalette {
		return PalettePreview{
			MapErr:     edit.ErrValue,
			TilesetErr: edit.ErrValue,
		}
	}
	if p.resourcesErr != nil {
		return PalettePreview{
			MapErr:     p.resourcesErr,
			TilesetErr: p.resourcesErr,
		}
	}
	resources := p.resources
	resources.palette = data
	if section == FogPalette {
		resources.palette = data[160:PaletteSize]
	}
	result := PalettePreview{
		MapErr: p.layoutErr,
	}
	result.Tileset, result.TilesetErr = resources.tileset()
	if result.MapErr == nil {
		result.Map, result.MapErr = resources.preview(resources.layout)
	}
	return result
}

func (p *Palette) Preview(section PaletteSection) PalettePreview {
	return p.preview(p.original, section)
}

type PalettePlan struct {
	commit  *edit.Commit
	plan    romwrite.WritePlan
	source  int
	pointer int
	changes []PaletteChange
	uses    []Use
}
