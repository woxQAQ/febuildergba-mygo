package maps

import (
	"bytes"
	"image"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

const (
	ChangesField  = "map_changes_id"
	maxMapChanges = 256
)

var (
	ErrMapChanges = fault.Code{
		ID:   "game.invalid_map_changes",
		Kind: fault.InvalidData,
	}
	ErrMapChangeReference = fault.Code{
		ID:   "game.map_change_reference",
		Kind: fault.Conflict,
	}
)

// MapChange identifies a table record; ID is the native event ID, not its index.
// A zero tile in its payload preserves the current map cell.
type Change struct {
	ID      int
	Address int
	Bounds  image.Rectangle
}

type mapChangeRecord struct {
	header        [12]byte
	address       int
	tiles         []byte
	originalTiles []byte
}

func (r mapChangeRecord) info() Change {
	x, y := int(r.header[1]), int(r.header[2])
	return Change{
		ID:      int(r.header[0]),
		Address: r.address,
		Bounds:  image.Rect(x, y, x+int(r.header[3]), y+int(r.header[4])),
	}
}

type mapChangeTable struct {
	pointer    int
	address    int
	rows       []mapChangeRecord
	terminator []byte
}

// readMapChanges follows the change-specific PLIST, including a valid ID zero.
// The signed terminal ID is sufficient even when the last record is short.
func readMapChanges(data []byte, root int, id int64) (mapChangeTable, error) {
	list, ok := gba.Pointer(data, root)
	if !ok || list < 0xC0 || list%4 != 0 || id < 0 || id > 255 ||
		!gba.Within(data, list+int(id)*4, 4) {
		return mapChangeTable{}, ErrMapChanges
	}
	result := mapChangeTable{
		pointer: list + int(id)*4,
	}
	if gba.Uint32(data, result.pointer) == 0 {
		result.terminator = make([]byte, 12)
		result.terminator[0] = 0xFF
		return result, nil
	}
	result.address, ok = gba.Pointer(data, result.pointer)
	if !ok || result.address < 0xC0 || result.address%4 != 0 {
		return mapChangeTable{}, ErrMapChanges
	}
	for index := 0; index <= maxMapChanges; index++ {
		at := result.address + index*12
		if !gba.Within(data, at, 1) {
			return mapChangeTable{}, ErrMapChanges
		}
		if data[at] >= 0x80 {
			result.terminator = bytes.Clone(data[at:min(at+12, len(data))])
			return result, nil
		}
		if index == maxMapChanges || !gba.Within(data, at, 12) {
			return mapChangeTable{}, ErrMapChanges
		}
		row := mapChangeRecord{
			address: at,
		}
		copy(row.header[:], data[at:at+12])
		area := int(row.header[3]) * int(row.header[4])
		if area > MaxMapCells {
			return mapChangeTable{}, ErrMapChanges
		}
		if area != 0 {
			payload, valid := gba.Pointer(data, at+8)
			if !valid || payload < 0xC0 || payload%2 != 0 ||
				!gba.Within(data, payload, area*2) {
				return mapChangeTable{}, ErrMapChanges
			}
			row.tiles = bytes.Clone(data[payload : payload+area*2])
			row.originalTiles = row.tiles
		}
		result.rows = append(result.rows, row)
	}
	return mapChangeTable{}, ErrMapChanges
}

func (s *Editor) mapChanges(chapter int) (mapChangeTable, error) {
	format := s.format
	if s.context.Validate(s.image.Data) != nil {
		return mapChangeTable{}, edit.ErrVersion
	}
	id, err := s.records.Value(records.Chapters, chapter, ChangesField)
	if err != nil {
		return mapChangeTable{}, err
	}
	return readMapChanges(s.image.Data, format.Changes, id)
}

func (s *Editor) Changes(chapter int) ([]Change, error) {
	s.Refresh()
	table, err := s.mapChanges(chapter)
	if err != nil {
		return nil, err
	}
	return mapChangeInfos(table.rows), nil
}

func mapChangeInfos(rows []mapChangeRecord) []Change {
	result := make([]Change, len(rows))
	for index, row := range rows {
		result[index] = row.info()
	}
	return result
}

// Native ID lookup chooses the first matching record. Coordinate lookup returns
// the ID of the last covering rectangle, then uses that same ID lookup.
func mapChangeIndex(rows []mapChangeRecord, id int) int {
	return slices.IndexFunc(
		rows,
		func(row mapChangeRecord) bool {
			return int(row.header[0]) == id
		},
	)
}

func mapChangeAt(rows []mapChangeRecord, point image.Point) int {
	id := -1
	for _, row := range rows {
		if point.In(row.info().Bounds) {
			id = int(row.header[0])
		}
	}
	return id
}

type mapChangesHistory struct {
	before []mapChangeRecord
	after  []mapChangeRecord
}

func (s *Editor) NewChangesDraft(chapter int) (*ChangesDraft, error) {
	base, err := s.NewDraft(chapter)
	if err != nil {
		return nil, err
	}
	table, err := s.mapChanges(chapter)
	if err != nil {
		return nil, err
	}
	return &ChangesDraft{
		base:     base,
		original: table,
		rows:     slices.Clone(table.rows),
	}, nil
}

func equalMapChanges(a, b []mapChangeRecord) bool {
	return slices.EqualFunc(a, b, func(x, y mapChangeRecord) bool {
		return x.header == y.header && bytes.Equal(x.tiles, y.tiles)
	})
}

func setMapChangeHeader(row *mapChangeRecord, id int, bounds image.Rectangle) {
	// Values are bounded by validID and the native base-map dimensions.
	row.header[0], row.header[1], row.header[2] = byte(
		id,
	), byte(
		bounds.Min.X,
	), byte(
		bounds.Min.Y,
	) // #nosec G115 -- validID bounds the ID to 0..127; validBounds confines coordinates to the native map.
	row.header[3], row.header[4] = byte(
		bounds.Dx(),
	), byte(
		bounds.Dy(),
	) // #nosec G115 -- validBounds confines dimensions to the native base-map size.
}
