package terrain

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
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

// GlobalMove describes one appended shared table and its updated site.
type GlobalMove struct {
	Kind        Kind
	Pointer     int
	Destination int
	Changes     []Change
	// Shared lists known class tables that overlap the old payload and
	// retain their old data.
	Shared []Reference
}

type GlobalPlan struct {
	commit *edit.Commit
	move   GlobalMove
}

func (p *GlobalPlan) Current(e *Editor) bool {
	return p != nil && p.commit.Current(e.context)
}

func (p *GlobalPlan) Size() int {
	return p.commit.Size()
}

func (p *GlobalPlan) Move() GlobalMove {
	move := p.move
	move.Changes = slices.Clone(move.Changes)
	move.Shared = slices.Clone(move.Shared)
	return move
}

// PlanGlobal appends the modified shared table and updates its site. Known
// class tables overlapping the old payload keep their old bytes.
func (e *Editor) PlanGlobal(d *GlobalDraft) (result *GlobalPlan, err error) {
	defer func() {
		err = fault.Wrap(err, "terrain.plan_global", fault.Context{
			Resource: "terrain",
			Field:    string(d.table.Kind),
		})
	}()
	if d == nil {
		return nil, rom.ErrStale
	}
	if err = d.binding.Check(e.context); err != nil {
		return nil, err
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	if !d.Modified() || e.source.ProtectPointer == nil {
		return nil, edit.ErrValue
	}
	if d.table.Empty || d.table.Err != nil {
		return nil, ErrTable
	}
	if e.source.Classes == nil {
		return nil, edit.ErrLayout
	}
	classes, err := e.source.Classes(image.Data)
	if err != nil {
		return nil, err
	}
	move := GlobalMove{
		Kind:    d.table.Kind,
		Pointer: d.table.Pointer,
	}
	for _, class := range classes {
		for _, column := range e.format.Read(image.Data, class) {
			if column.Err == nil && !column.Empty &&
				column.Address < d.table.Address+e.format.count &&
				d.table.Address < column.Address+e.format.count {
				move.Shared = append(move.Shared, column.Reference)
			}
		}
	}
	payload := make([]byte, len(d.values))
	for id, value := range d.values {
		payload[id] = byte(value & 0xFF)
		if value != d.original[id] {
			move.Changes = append(
				move.Changes,
				Change{id, d.original[id], value},
			)
		}
	}
	builder := romwrite.NewBuilder(
		image.Data,
		romwrite.Protection{
			Pointer: e.source.ProtectPointer,
		},
	)
	destination, err := builder.Replace(payload, romwrite.PointerSite{
		Owner: romwrite.Owner{
			Resource: "terrain",
			ID:       -1,
			Slot:     d.slot,
		},
		Address: d.table.Pointer,
		ExpectedWord: uint32( // #nosec G115 -- the address was read from a valid GBA ROM pointer.
			0x08000000 + d.table.Address,
		),
	})
	if err != nil {
		return nil, err
	}
	move.Destination = destination
	return &GlobalPlan{
		commit: edit.NewCommit(
			d.binding,
			"Edit shared terrain table",
			builder.Plan().Edit,
		),
		move: move,
	}, nil
}

func (e *Editor) ApplyGlobal(plan *GlobalPlan) error {
	if plan == nil {
		return rom.ErrStale
	}
	return plan.commit.Apply(e.context)
}
