package worldmap

import (
	"image"
)

// BackgroundDraft holds an imported image without changing the document. Bank
// selection is explicit in indexed PNGs: indices 0..15, 16..31, 32..47, 48..63.
// True-color images cannot retain that selection or duplicate palette entries.
type BackgroundDraft struct {
	source *Background
	after  backgroundData
	image  *image.RGBA
}

func (d *BackgroundDraft) Current(
	e *Editor,
) bool {
	return d != nil && d.source.Current(e)
}

// Image returns a copy so preview consumers cannot alter a later write.
func (d *BackgroundDraft) Image() *image.RGBA {
	out := image.NewRGBA(d.image.Bounds())
	copy(out.Pix, d.image.Pix)
	return out
}
