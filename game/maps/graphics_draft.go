package maps

import (
	"image"
)

type GraphicsDraft struct {
	source  *Graphics
	content []byte
	encoded []byte
	palette []byte
	options GraphicsImport
}

func (d *GraphicsDraft) Current(
	s *Editor,
) bool {
	return d != nil && d.source.Current(s)
}

func (d *GraphicsDraft) Image(bank int) (*image.Paletted, error) {
	return d.source.image(d.content, d.palette, bank)
}

// GraphicsPreview reports map and definition failures independently of the
// selected stream, which can remain valid and editable.
type GraphicsPreview struct {
	Map        Preview
	Tileset    Preview
	MapErr     error
	TilesetErr error
}

func (d *GraphicsDraft) Preview(tone PaletteSection) GraphicsPreview {
	return d.source.preview(d.content, d.palette, tone)
}
