package worldmap

import (
	"image"

	"github.com/woxQAQ/febuildergba-mygo/rom"
)

type RoadTilesetDraft struct {
	source *RoadTileset
	after  roadTilesData
	tiles  []*image.RGBA
	image  *image.RGBA
}

func (d *RoadTilesetDraft) Current(
	e *Editor,
) bool {
	return d != nil && d.source.Current(e)
}

func (d *RoadTilesetDraft) Image() *image.RGBA {
	out := image.NewRGBA(d.image.Bounds())
	copy(out.Pix, d.image.Pix)
	return out
}

func (d *RoadTilesetDraft) Brush(
	cell RoadCell,
) (*image.RGBA, error) {
	return roadBrush(d.tiles, cell)
}

// Preview renders the current route draft, including its pending road edits,
// against the replacement graphics without changing either draft.
func (d *RoadTilesetDraft) Preview(route *RouteDraft) (*image.RGBA, error) {
	if route == nil || route.stamp != d.source.stamp {
		return nil, rom.ErrStale
	}
	road, err := route.Road()
	if err != nil {
		return nil, err
	}
	return roadImage(road.cells, d.tiles), nil
}
