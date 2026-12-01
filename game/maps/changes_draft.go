package maps

import (
	"bytes"
	"encoding/binary"
	"image"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// MapChangesDraft keeps table order, IDs, padding and independent payload
// ownership. Row snapshots and their tile slices are immutable after recording.
type ChangesDraft struct {
	base     *Draft
	original mapChangeTable
	rows     []mapChangeRecord
	history  []mapChangesHistory
	cursor   int
}

func (d *ChangesDraft) Current(
	s *Editor,
) bool {
	return d.base.Current(s)
}

func (d *ChangesDraft) Chapter() int {
	return d.base.Chapter()
}

func (d *ChangesDraft) Entries() []Change {
	return mapChangeInfos(d.rows)
}

func (d *ChangesDraft) Tileset() (Preview, error) {
	return d.base.Tileset()
}

func (d *ChangesDraft) Size() image.Point {
	return image.Pt(d.base.Width(), d.base.Height())
}

func (d *ChangesDraft) CanUndo() bool {
	return d.cursor > 0
}

func (d *ChangesDraft) CanRedo() bool {
	return d.cursor < len(d.history)
}

func (d *ChangesDraft) Modified() bool {
	return !equalMapChanges(d.rows, d.original.rows)
}

func (d *ChangesDraft) record(rows []mapChangeRecord) {
	if equalMapChanges(d.rows, rows) {
		return
	}
	d.history = append(
		d.history[:d.cursor],
		mapChangesHistory{
			before: d.rows,
			after:  rows,
		},
	)
	d.cursor++
	d.rows = rows
}

func (d *ChangesDraft) Undo() bool {
	if !d.CanUndo() {
		return false
	}
	d.cursor--
	d.rows = d.history[d.cursor].before
	return true
}

func (d *ChangesDraft) Redo() bool {
	if !d.CanRedo() {
		return false
	}
	d.rows = d.history[d.cursor].after
	d.cursor++
	return true
}

func (d *ChangesDraft) validID(id, except int) bool {
	if id < 0 || id > 127 {
		return false
	}
	for index, row := range d.rows {
		if index != except && int(row.header[0]) == id {
			return false
		}
	}
	return true
}

func (d *ChangesDraft) validBounds(bounds image.Rectangle) bool {
	return !bounds.Empty() && bounds.In(image.Rectangle{
		Max: d.Size(),
	})
}

func (d *ChangesDraft) FreeID() (int, error) {
	for id := range 128 {
		if d.validID(id, -1) {
			return id, nil
		}
	}
	return 0, edit.ErrValue
}

func (d *ChangesDraft) Add(id int, bounds image.Rectangle) error {
	if len(d.rows) >= maxMapChanges || !d.validID(id, -1) ||
		!d.validBounds(bounds) {
		return edit.ErrValue
	}
	row := mapChangeRecord{
		tiles: make([]byte, bounds.Dx()*bounds.Dy()*2),
	}
	setMapChangeHeader(&row, id, bounds)
	d.record(append(slices.Clone(d.rows), row))
	return nil
}

func (d *ChangesDraft) Copy(index, id int) error {
	if index < 0 || index >= len(d.rows) || len(d.rows) >= maxMapChanges ||
		!d.validID(id, -1) {
		return edit.ErrValue
	}
	row := d.rows[index]
	row.address = 0
	row.header[0] = byte(
		id,
	) // #nosec G115 -- validID bounds native IDs to 0–127.
	d.record(append(slices.Clone(d.rows), row))
	return nil
}

func (d *ChangesDraft) Delete(index int) error {
	if index < 0 || index >= len(d.rows) {
		return edit.ErrValue
	}
	d.record(slices.Delete(slices.Clone(d.rows), index, index+1))
	return nil
}

// Set moves the rectangle without moving its tiles. Size changes retain the
// top-left overlap and fill new cells with zero (keep the base map).
func (d *ChangesDraft) Set(index, id int, bounds image.Rectangle) error {
	if index < 0 || index >= len(d.rows) || !d.validBounds(bounds) {
		return edit.ErrValue
	}
	old := d.rows[index]
	if id != int(old.header[0]) && !d.validID(id, index) {
		return edit.ErrValue
	}
	rows := slices.Clone(d.rows)
	row := &rows[index]
	if bounds.Size() != old.info().Bounds.Size() {
		row.tiles = make([]byte, bounds.Dx()*bounds.Dy()*2)
		w, h := min(
			bounds.Dx(),
			int(old.header[3]),
		), min(
			bounds.Dy(),
			int(old.header[4]),
		)
		for y := range h {
			copy(
				row.tiles[y*bounds.Dx()*2:][:w*2],
				old.tiles[y*int(old.header[3])*2:][:w*2],
			)
		}
	}
	setMapChangeHeader(row, id, bounds)
	d.record(rows)
	return nil
}

func (d *ChangesDraft) Cell(index, x, y int) (uint16, bool) {
	if index < 0 || index >= len(d.rows) {
		return 0, false
	}
	row := d.rows[index]
	bounds := row.info().Bounds
	if !image.Pt(x, y).In(bounds) {
		return 0, false
	}
	return gba.Uint16(
		row.tiles,
		((y-bounds.Min.Y)*bounds.Dx()+x-bounds.Min.X)*2,
	), true
}

// Preview composes one selected record over the base, clipping only the view.
// Write planning separately rejects edited rectangles outside shared maps.
func (d *ChangesDraft) Preview(index int, applied bool) (Preview, error) {
	content := bytes.Clone(d.base.content)
	if applied && index >= 0 && index < len(d.rows) {
		row := d.rows[index]
		bounds := row.info().Bounds.Intersect(image.Rectangle{
			Max: d.Size(),
		})
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				tile, _ := d.Cell(index, x, y)
				if tile != 0 {
					binary.LittleEndian.PutUint16(
						content[2+(y*d.base.Width()+x)*2:],
						tile,
					)
				}
			}
		}
	}
	return d.base.resources.preview(content)
}

func (d *ChangesDraft) Stroke(
	index int,
	samples []image.Point,
	tile uint16,
) error {
	if len(samples) == 0 {
		return edit.ErrValue
	}
	for _, point := range samples {
		if _, ok := d.Cell(index, point.X, point.Y); !ok {
			return edit.ErrValue
		}
	}
	return d.paint(index, mapStrokePoints(samples), tile)
}

func (d *ChangesDraft) Fill(
	index int,
	bounds image.Rectangle,
	tile uint16,
) error {
	if index < 0 || index >= len(d.rows) || bounds.Empty() ||
		!bounds.In(d.rows[index].info().Bounds) {
		return edit.ErrValue
	}
	points := make([]image.Point, 0, bounds.Dx()*bounds.Dy())
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			points = append(points, image.Pt(x, y))
		}
	}
	return d.paint(index, points, tile)
}

func (d *ChangesDraft) paint(
	index int,
	points []image.Point,
	tile uint16,
) error {
	if tile != 0 {
		if _, _, ok := d.base.resources.tile(tile); !ok {
			return edit.ErrValue
		}
	}
	rows := slices.Clone(d.rows)
	row := &rows[index]
	row.tiles = bytes.Clone(row.tiles)
	bounds := row.info().Bounds
	for _, point := range points {
		at := ((point.Y-bounds.Min.Y)*bounds.Dx() + point.X - bounds.Min.X) * 2
		binary.LittleEndian.PutUint16(row.tiles[at:], tile)
	}
	d.record(rows)
	return nil
}

// snapshot freezes row slices before a plan or reference inspection uses them.
func (d *ChangesDraft) snapshot() *ChangesDraft {
	result := *d
	result.rows = slices.Clone(d.rows)
	for index := range result.rows {
		result.rows[index].tiles = bytes.Clone(result.rows[index].tiles)
	}
	base := *d.base
	result.base = &base
	return &result
}
