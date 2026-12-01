package maps

import (
	"image"
)

type PaletteDraft struct {
	source  *Palette
	section PaletteSection
	content []byte
}

func (d *PaletteDraft) Current(
	s *Editor,
) bool {
	return d != nil && d.source.Current(s)
}

func (d *PaletteDraft) Section() PaletteSection {
	return d.section
}

func (d *PaletteDraft) Image(section PaletteSection) (*image.Paletted, error) {
	return paletteChart(d.content, section)
}

// PalettePreview separates unreadable graphics or layouts from valid colors.
type PalettePreview struct {
	Map        Preview
	Tileset    Preview
	MapErr     error
	TilesetErr error
}

func (d *PaletteDraft) Preview(section PaletteSection) PalettePreview {
	return d.source.preview(d.content, section)
}
