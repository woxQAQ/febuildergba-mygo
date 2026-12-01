package support

import (
	"bytes"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
)

// BonusDraft owns the entire affinity table. Relationship and talk tables are
// independent inputs and are not required to read or edit its six values.
type BonusDraft struct {
	binding  edit.Stamp
	address  int
	original []byte
	raw      []byte
}

func (e *Editor) NewBonusDraft() (*BonusDraft, error) {
	image := e.context.Capture()
	if err := e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	table := e.format.bonuses(image.Data)
	if table.err != nil {
		return nil, fault.Wrap(table.err, "support.read_bonuses", fault.Context{
			Resource: bonusResource,
			Range: &fault.Range{
				Offset: e.format.BonusPointer,
				Length: 4,
				Size:   len(image.Data),
			},
		})
	}
	return &BonusDraft{
		binding:  image.Stamp(),
		address:  table.address,
		original: table.raw,
		raw:      bytes.Clone(table.raw),
	}, nil
}

func (d *BonusDraft) Current(
	e *Editor,
) bool {
	return d != nil && d.binding.Current(e.context)
}

func (d *BonusDraft) Modified() bool {
	return !bytes.Equal(d.original, d.raw)
}

func (d *BonusDraft) Address() int {
	return d.address
}

func (d *BonusDraft) Raw() []byte {
	return bytes.Clone(d.raw)
}

func (d *BonusDraft) Rows() []AffinityBonuses {
	rows := make([]AffinityBonuses, len(d.raw)/bonusStride-1)
	seen := [256]bool{}
	for index := range rows {
		at := index * bonusStride
		id := d.raw[at]
		rows[index] = AffinityBonuses{
			Index:     index,
			Address:   d.address + at,
			Affinity:  id,
			Effective: !seen[id],
			Values:    [6]uint8(d.raw[at+1 : at+7]),
		}
		seen[id] = true
	}
	return rows
}

func (d *BonusDraft) Set(index int, kind BonusKind, value int) error {
	if index < 0 || index >= len(d.raw)/bonusStride-1 || kind > DodgeBonus ||
		value < 0 ||
		value > 255 {
		return edit.ErrValue
	}
	d.raw[index*bonusStride+1+int(kind)] = byte(value)
	return nil
}
