package support

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

type BonusChange struct {
	Index     int
	Affinity  uint8
	Effective bool
	Before    [6]uint8
	After     [6]uint8
	Units     []Unit
}

type BonusPlan struct {
	commit      *edit.Commit
	pointer     int
	before      int
	destination int
	changes     []BonusChange
	usesErr     error
}

func (p *BonusPlan) Current(
	e *Editor,
) bool {
	return p != nil && p.commit.Current(e.context)
}

func (p *BonusPlan) Pointer() int {
	return p.pointer
}

func (p *BonusPlan) Before() int {
	return p.before
}

func (p *BonusPlan) Destination() int {
	return p.destination
}

func (p *BonusPlan) Size() int {
	return p.commit.Size()
}

func (p *BonusPlan) UsesError() error {
	return p.usesErr
}

func (p *BonusPlan) Changes() []BonusChange {
	result := slices.Clone(p.changes)
	for index := range result {
		result[index].Units = slices.Clone(result[index].Units)
	}
	return result
}

func (e *Editor) PlanBonuses(d *BonusDraft) (result *BonusPlan, err error) {
	defer func() {
		err = fault.Wrap(err, "support.plan_bonuses", fault.Context{
			Resource: bonusResource,
		})
	}()
	if d == nil {
		return nil, rom.ErrStale
	}
	if err = d.binding.Check(e.context); err != nil {
		return nil, err
	}
	if !d.Modified() || e.source.ProtectPointer == nil {
		return nil, edit.ErrValue
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	site := e.format.BonusPointer
	builder := romwrite.NewBuilder(
		image.Data,
		romwrite.Protection{
			Pointer: e.source.ProtectPointer,
		},
	)
	destination, err := builder.Replace(d.raw, romwrite.PointerSite{
		Owner: romwrite.Owner{
			Resource: bonusResource,
		},
		Address: site,
		ExpectedWord: uint32( // #nosec G115 -- The bonus address was read from a valid GBA ROM pointer.
			0x08000000 + d.address,
		),
	})
	if err != nil {
		return nil, err
	}
	result = &BonusPlan{
		commit: edit.NewCommit(
			d.binding,
			bonusResource,
			builder.Plan().Edit,
		),
		pointer:     site,
		before:      d.address,
		destination: destination,
	}
	units, usesErr := e.source.Units(image.Data)
	result.usesErr = usesErr
	for _, row := range d.Rows() {
		before := [6]uint8(
			d.original[row.Index*bonusStride+1 : row.Index*bonusStride+7],
		)
		if before == row.Values {
			continue
		}
		change := BonusChange{
			Index:     row.Index,
			Affinity:  row.Affinity,
			Effective: row.Effective,
			Before:    before,
			After:     row.Values,
		}
		if row.Effective {
			for _, unit := range units {
				if unit.Affinity == row.Affinity {
					change.Units = append(change.Units, unit)
				}
			}
		}
		result.changes = append(result.changes, change)
	}
	return result, nil
}

func (e *Editor) ApplyBonuses(plan *BonusPlan) error {
	if plan == nil {
		return rom.ErrStale
	}
	return fault.Wrap(
		plan.commit.Apply(e.context),
		"support.apply_bonuses",
		fault.Context{
			Resource: bonusResource,
		},
	)
}
