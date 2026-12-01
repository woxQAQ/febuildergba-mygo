package terrain

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
)

// GlobalDraft edits one version-wide terrain table independently of class
// records. It binds the document, revision and table it was read from.
type GlobalDraft struct {
	binding  edit.Stamp
	slot     int
	table    GlobalTable
	values   []int
	original []int
}

func (e *Editor) NewGlobalDraft(kind Kind) (result *GlobalDraft, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"terrain.global_draft",
			fault.Context{
				Resource: "terrain",
				Field:    string(kind),
			},
		)
	}()
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	if e.format.count == 0 {
		return nil, edit.ErrLayout
	}
	for slot, site := range e.format.globals {
		if site.Kind != kind {
			continue
		}
		table := e.format.ReadGlobal(image.Data, site)
		return &GlobalDraft{
			binding:  image.Stamp(),
			slot:     slot,
			table:    table,
			values:   slices.Clone(table.Values),
			original: slices.Clone(table.Values),
		}, table.Err
	}
	return nil, edit.ErrField
}

func (d *GlobalDraft) Current(e *Editor) bool {
	return d != nil && d.binding.Current(e.context)
}

func (d *GlobalDraft) Kind() Kind {
	return d.table.Kind
}

func (d *GlobalDraft) Empty() bool {
	return d.table.Empty
}

func (d *GlobalDraft) Values() []int {
	return slices.Clone(d.values)
}

func (d *GlobalDraft) Modified() bool {
	return !slices.Equal(d.values, d.original)
}

func (d *GlobalDraft) Set(id, value int) error {
	if value < -128 || value > 127 {
		return edit.ErrValue
	}
	if d.table.Err != nil {
		return d.table.Err
	}
	if d.table.Empty {
		return ErrTable
	}
	if id < 0 || id >= len(d.values) {
		return edit.ErrValue
	}
	d.values[id] = value
	return nil
}
