package maps

import (
	"bytes"
	"encoding/binary"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// TilesetDraft edits the existing configuration without editing map layouts,
// graphics or palettes. A damaged base map only affects its optional preview.
type TilesetDraft struct {
	binding   edit.Stamp
	chapter   int
	pointer   int
	address   int
	resources mapResources
	content   []byte
	layoutErr error
}

func (s *Editor) NewTilesetDraft(chapter int) (*TilesetDraft, error) {
	s.Refresh()
	if err := s.context.Validate(s.image.Data); err != nil {
		return nil, err
	}
	_, row, _, err := s.records.Resolve(records.Chapters, chapter, ConfigField)
	if err != nil {
		return nil, err
	}
	resources, err := s.format.tilesetResources(s.image.Data, row.Address)
	if err != nil {
		return nil, err
	}
	if len(resources.config) <= tilesetTerrainOffset {
		return nil, ErrMap
	}
	list, ok := gba.Pointer(s.image.Data, s.format.Config)
	if !ok || list < 0xC0 || list%4 != 0 {
		return nil, ErrMap
	}
	site := list + resources.configID*4
	address, ok := gba.Pointer(s.image.Data, site)
	if !ok || address < 0xC0 || address%4 != 0 {
		return nil, ErrMap
	}
	resources.palette = bytes.Clone(resources.palette)
	resources.layout, err = mapCompressed(
		s.image.Data,
		s.format.Layout,
		s.image.Data[row.Address+8],
		LayoutField,
		maxMapBytes,
	)
	return &TilesetDraft{
		binding:   s.image.Stamp(),
		chapter:   chapter,
		pointer:   site,
		address:   address,
		resources: resources,
		content:   bytes.Clone(resources.config),
		layoutErr: err,
	}, nil
}

func (d *TilesetDraft) ConfigSize() int {
	return len(d.content)
}

func (d *TilesetDraft) Config() *TilesetConfig {
	source := *d
	source.content = bytes.Clone(d.content)
	return &TilesetConfig{
		source: source,
	}
}

func (d *TilesetDraft) Current(
	s *Editor,
) bool {
	return d != nil && d.binding.Current(s.context)
}

func (d *TilesetDraft) Modified() bool {
	return !bytes.Equal(d.content, d.resources.config)
}

func (d *TilesetDraft) Count() int {
	return min(1024, len(d.content)-tilesetTerrainOffset)
}

func (d *TilesetDraft) GraphicsCount() int {
	return len(d.resources.graphics) / 32
}

// The native display adds five banks when drawing fogged cells.
func (d *TilesetDraft) PaletteCount() int {
	return 5
}

func (d *TilesetDraft) Definition(index int) (TileDefinition, error) {
	if index < 0 || index >= d.Count() {
		return TileDefinition{}, edit.ErrValue
	}
	return tileDefinition(d.content, index), nil
}

func (d *TilesetDraft) SetPart(index, part int, value TilePart) error {
	if index < 0 || index >= d.Count() || part < 0 || part >= 4 ||
		value.Tile < 0 || value.Tile > 1023 || value.Palette < 0 || value.Palette > 15 {
		return edit.ErrValue
	}
	at := index*8 + part*2
	word := value.word()
	original := readTilePart(gba.Uint16(d.resources.config, at))
	if value.Palette != original.Palette && value.Palette >= d.PaletteCount() {
		return edit.ErrValue
	}
	// Existing invalid words can be restored; changing another field never
	// normalizes unused definitions. New parts must have readable graphics.
	if word != gba.Uint16(d.resources.config, at) &&
		!d.resources.hasGraphic(value.Tile) {
		return edit.ErrValue
	}
	binary.LittleEndian.PutUint16(d.content[at:], word)
	return nil
}

func (d *TilesetDraft) SetTerrain(index, terrain int) error {
	if index < 0 || index >= d.Count() || terrain < 0 || terrain > 255 {
		return edit.ErrValue
	}
	d.content[tilesetTerrainOffset+index] = byte(terrain)
	return nil
}

func (d *TilesetDraft) Tileset() (Preview, error) {
	resources := d.resources
	resources.config = d.content
	return resources.tileset()
}

func (d *TilesetDraft) Preview() (Preview, error) {
	if d.layoutErr != nil {
		return Preview{}, d.layoutErr
	}
	resources := d.resources
	resources.config = d.content
	return resources.preview(resources.layout)
}
