package maps

import (
	"bytes"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

const tilesetTerrainOffset = 0x2000

var (
	ErrTilesetReference = fault.Code{
		ID:   "game.map_tileset_reference",
		Kind: fault.Conflict,
	}
	ErrTilesetConfigSize = fault.Code{
		ID:   "game.map_tileset_config_size",
		Kind: fault.InvalidInput,
	}
	ErrTilesetConfigData = fault.Code{
		ID:   "game.map_tileset_config_data",
		Kind: fault.InvalidInput,
	}
)

// TilePart describes one 8x8 background tile in a 16x16 map definition.
// The native halfword uses ten tile bits, two flips and four palette bits.
type TilePart struct {
	Tile    int
	Palette int
	FlipX   bool
	FlipY   bool
}

func readTilePart(word uint16) TilePart {
	return TilePart{
		Tile:    int(word & 0x3FF),
		Palette: int(word >> 12),
		FlipX:   word&0x400 != 0,
		FlipY:   word&0x800 != 0,
	}
}

func (p TilePart) word() uint16 {
	word := uint16(p.Tile&0x3FF) | uint16(p.Palette&15)<<12
	if p.FlipX {
		word |= 0x400
	}
	if p.FlipY {
		word |= 0x800
	}
	return word
}

// TileDefinition stores parts in row order: top left, top right, bottom left,
// bottom right. Terrain is a raw byte ID, independent of class movement tables.
type TileDefinition struct {
	Parts   [4]TilePart
	Terrain int
}

// TilesetConfig is an immutable .mapchip_config file snapshot. Its private
// draft shares only immutable source resources; file workers never read the
// live editing draft or document.
type TilesetConfig struct {
	source TilesetDraft
}

func (f *TilesetConfig) Current(
	s *Editor,
) bool {
	return f != nil && f.source.Current(s)
}

func (f *TilesetConfig) Size() int {
	return len(f.source.content)
}

// Bytes exports the complete uncompressed stream, including unchanged words
// whose terrain entries are absent from a short native configuration.
func (f *TilesetConfig) Bytes() []byte {
	return bytes.Clone(f.source.content)
}

// Import replaces existing definitions in a detached draft. The native count
// stays fixed, and bytes outside the known definitions must match the ROM.
// Validation compares with the ROM source, so unchanged custom words survive.
func (f *TilesetConfig) Import(
	content []byte,
) (result *TilesetDraft, err error) {
	defer func() {
		err = fault.Wrap(err, "game.import_map_tileset_config", fault.Context{
			Resource: ConfigField,
		})
	}()
	if len(content) != f.Size() {
		return nil, fault.New(
			ErrTilesetConfigSize,
			"game.map_tileset_config_size",
			fault.Context{
				Range: &fault.Range{
					Length: len(content),
					Size:   f.Size(),
				},
			},
			nil,
		)
	}
	draft := f.source
	draft.content = bytes.Clone(draft.resources.config)
	known := draft.Count() * 8
	if !bytes.Equal(
		content[known:tilesetTerrainOffset],
		draft.content[known:tilesetTerrainOffset],
	) {
		return nil, fault.New(
			ErrTilesetConfigData,
			"game.map_tileset_config_unknown",
			fault.Context{
				Range: &fault.Range{
					Offset: known,
					Length: tilesetTerrainOffset - known,
					Size:   len(content),
				},
			},
			nil,
		)
	}
	for index := range draft.Count() {
		definition := tileDefinition(content, index)
		for part, value := range definition.Parts {
			if err := draft.SetPart(index, part, value); err != nil {
				return nil, fault.New(
					ErrTilesetConfigData,
					"game.map_tileset_config_part",
					fault.Context{
						ResourceID: new(index),
						Range: &fault.Range{
							Offset: index*8 + part*2,
							Length: 2,
							Size:   len(content),
						},
					},
					err,
				)
			}
		}
		draft.content[tilesetTerrainOffset+index] = content[tilesetTerrainOffset+index]
	}
	return &draft, nil
}

func tileDefinition(config []byte, index int) TileDefinition {
	definition := TileDefinition{
		Terrain: int(config[tilesetTerrainOffset+index]),
	}
	for part := range definition.Parts {
		definition.Parts[part] = readTilePart(
			gba.Uint16(config, index*8+part*2),
		)
	}
	return definition
}
