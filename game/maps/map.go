package maps

import (
	"image"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// Native base-map limits include the engine's row and cell buffers.
const (
	MaxMapWidth  = 60
	MaxMapHeight = 63
	MaxMapCells  = 1536
	maxMapBytes  = 2 + MaxMapCells*2

	LayoutField   = "map_id"
	GraphicsField = "map_object_id"
	ConfigField   = "map_tileset_id"
	PaletteField  = "map_palette_id"
)

var ErrMap = fault.Code{
	ID:   "game.invalid_map",
	Kind: fault.InvalidData,
}

type Cell struct {
	Tile    uint16
	Terrain byte
}

// MapPreview is the static base map, before units, animations or event changes.
// Tile stores the native map word; Terrain is its raw terrain ID.
type Preview struct {
	binding edit.Stamp
	Image   *image.RGBA
	Width   int
	Height  int
	Cells   []Cell
}

// Current checks the document and interpretation used by Editor.Read.
func (m Preview) Current(
	editor *Editor,
) bool {
	return m.binding.Current(editor.context)
}

func (m Preview) Cell(x, y int) (Cell, bool) {
	if x < 0 || y < 0 || x >= m.Width || y >= m.Height ||
		y*m.Width+x >= len(m.Cells) {
		return Cell{}, false
	}
	return m.Cells[y*m.Width+x], true
}

// ChapterMap follows the current chapter layout, including manual and relocated
// tables, and reads resources from the same snapshot as the chapter fields.
func (s *Editor) Read(id int) (preview Preview, err error) {
	s.Refresh()
	defer func() {
		preview.binding = s.image.Stamp()
	}()
	defer func() {
		err = fault.Wrap(
			err,
			"game.chapter_map",
			fault.Context{
				Table:    string(records.Chapters),
				RecordID: new(id),
			},
		)
	}()
	if s.context.Validate(s.image.Data) != nil {
		return Preview{}, edit.ErrVersion
	}
	_, row, _, err := s.records.Resolve(records.Chapters, id, LayoutField)
	if err != nil {
		return Preview{}, err
	}
	return s.format.read(s.image.Data, row.Address)
}

type Format struct {
	Graphics   int
	Palette    int
	Config     int
	Layout     int
	Animation  int
	Animation2 int
	Changes    int
}

// Resource kinds can have separate pointer lists after the legacy PLIST split.
// Resolve each kind through its own live pointer, without assuming a shared
// list.
func mapResource(data []byte, root int, id byte, label string) (int, error) {
	base, ok := gba.Pointer(data, root)
	if !ok {
		return 0, fault.New(
			ErrMap,
			"game.map_pointer",
			fault.Context{
				Resource:   label,
				ResourceID: new(int(id)),
				Range: &fault.Range{
					Offset: root,
					Length: 4,
					Size:   len(data),
				},
			},
			nil,
		)
	}
	at, ok := gba.Pointer(data, base+int(id)*4)
	if !ok {
		return 0, fault.New(
			ErrMap,
			"game.map_pointer",
			fault.Context{
				Resource:   label,
				ResourceID: new(int(id)),
				Range: &fault.Range{
					Offset: base + int(id)*4,
					Length: 4,
					Size:   len(data),
				},
			},
			nil,
		)
	}
	return at, nil
}

func mapCompressed(
	data []byte,
	root int,
	id byte,
	label string,
	limit int,
) ([]byte, error) {
	at, err := mapResource(data, root, id, label)
	if err != nil {
		return nil, err
	}
	decoded, err := gba.DecompressLZ77(data[at:], limit)
	if err != nil {
		return nil, fault.New(
			ErrMap,
			"game.decompress_map",
			fault.Context{
				Resource:   label,
				ResourceID: new(int(id)),
				Range: &fault.Range{
					Offset: at,
					Length: limit,
					Size:   len(data),
				},
			},
			err,
		)
	}
	return decoded, nil
}

type mapResources struct {
	graphics        []byte
	palette         []byte
	config          []byte
	layout          []byte
	graphicsPresent [1024]bool
	objectID        int
	configID        int
	layoutID        int
}

func (r mapResources) hasGraphic(index int) bool {
	return index >= 0 && index < len(r.graphicsPresent) &&
		r.graphicsPresent[index]
}

func (f Format) read(data []byte, address int) (Preview, error) {
	resources, err := f.resources(data, address)
	if err != nil {
		return Preview{}, err
	}
	return resources.preview(resources.layout)
}

func (f Format) resources(data []byte, address int) (mapResources, error) {
	resources, err := f.tilesetResources(data, address)
	if err != nil {
		return mapResources{}, err
	}
	resources.layout, err = mapCompressed(
		data,
		f.Layout,
		data[address+8],
		LayoutField,
		maxMapBytes,
	)
	resources.layoutID = int(data[address+8])
	return resources, err
}

func (f Format) tilesetResources(
	data []byte,
	address int,
) (mapResources, error) {
	if !gba.Within(data, address, 9) {
		return mapResources{}, edit.ErrLayout
	}
	graphics, present, err := combineMapGraphics(
		f.graphicsInputs(data, address),
		0,
		nil,
	)
	if err != nil {
		return mapResources{}, err
	}
	paletteAt, err := mapResource(
		data,
		f.Palette,
		data[address+6],
		"map_palette_id",
	)
	if err != nil {
		return mapResources{}, err
	}
	if paletteAt < 0xC0 || paletteAt%2 != 0 ||
		!gba.Within(data, paletteAt, PaletteSize) {
		return mapResources{}, fault.New(
			ErrMap,
			"game.map_palette",
			fault.Context{
				Resource:   "map_palette_id",
				ResourceID: new(int(data[address+6])),
				Range: &fault.Range{
					Offset: paletteAt,
					Length: PaletteSize,
					Size:   len(data),
				},
			},
			nil,
		)
	}
	config, err := mapCompressed(
		data,
		f.Config,
		data[address+7],
		ConfigField,
		0x2400,
	)
	if err != nil {
		return mapResources{}, err
	}
	return mapResources{
		graphics:        graphics,
		graphicsPresent: present,
		palette:         data[paletteAt : paletteAt+PaletteSize],
		config:          config,
		objectID:        int(data[address+4]),
		configID:        int(data[address+7]),
	}, nil
}

func (r mapResources) preview(layout []byte) (Preview, error) {
	if len(layout) < 2 {
		return Preview{}, fault.New(
			ErrMap,
			"game.map_dimensions",
			fault.Context{
				Resource:   LayoutField,
				ResourceID: new(r.layoutID),
			},
			nil,
		)
	}
	width, height := int(layout[0]), int(layout[1])
	if width < 1 || height < 1 || width > MaxMapWidth ||
		height > MaxMapHeight ||
		width*height > MaxMapCells ||
		len(layout) < 2+width*height*2 {
		return Preview{}, fault.New(
			ErrMap,
			"game.map_dimensions",
			fault.Context{
				Resource:   LayoutField,
				ResourceID: new(r.layoutID),
				Range: &fault.Range{
					Length: 2 + width*height*2,
					Size:   len(layout),
				},
			},
			nil,
		)
	}
	result := Preview{
		Width:  width,
		Height: height,
		Cells:  make([]Cell, width*height),
	}
	tiles := make([]uint16, width*height*4)
	for i := range result.Cells {
		tile := gba.Uint16(layout, 2+i*2)
		at, terrain := int(tile)*2, 0x2000+int(tile>>2)
		if at+8 > min(len(r.config), 0x2000) || terrain >= len(r.config) {
			return Preview{}, fault.New(
				ErrMap,
				"game.map_tileset",
				fault.Context{
					Resource:   "map_tileset_id",
					ResourceID: new(r.configID),
					Range: &fault.Range{
						Offset: at,
						Length: 8,
						Size:   len(r.config),
					},
				},
				nil,
			)
		}
		result.Cells[i] = Cell{
			Tile:    tile,
			Terrain: r.config[terrain],
		}
		for part := range 4 {
			x, y := (i%width)*2+part%2, (i/width)*2+part/2
			word := gba.Uint16(r.config, at+part*2)
			if int(word>>12)*32+32 > len(r.palette) {
				return Preview{}, fault.New(
					ErrMap,
					"game.map_palette",
					fault.Context{
						Resource: PaletteField,
					},
					nil,
				)
			}
			if !r.hasGraphic(int(word & 0x3FF)) {
				return Preview{}, fault.New(
					ErrMap,
					"game.map_graphics",
					fault.Context{
						Resource:   GraphicsField,
						ResourceID: new(r.objectID),
					},
					nil,
				)
			}
			tiles[y*width*2+x] = word
		}
	}
	var err error
	result.Image, err = gba.Background4BPP(
		r.graphics,
		r.palette,
		tiles,
		width*2,
		height*2,
	)
	if err != nil {
		return Preview{}, fault.New(
			ErrMap,
			"game.render_map",
			fault.Context{
				Resource:   GraphicsField,
				ResourceID: new(r.objectID),
			},
			err,
		)
	}
	return result, nil
}
