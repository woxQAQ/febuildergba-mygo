package maps

import (
	"bytes"
	"image/color"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func (s *Editor) paletteUses(p *Palette) ([]Use, error) {
	uses, err := s.mapResourceUses(s.format, PaletteField, p.pointer, p.address)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(
		uses,
		func(use Use) bool {
			return use.Updated && use.Chapter == p.chapter
		},
	) {
		return nil, rom.ErrStale
	}
	return uses, nil
}

type PaletteChange struct {
	Index  int
	Before color.RGBA
	After  color.RGBA
}

func (p *PalettePlan) Current(
	s *Editor,
) bool {
	return p != nil && p.commit.Current(s.context)
}

func (p *PalettePlan) Source() int {
	return p.source
}

func (p *PalettePlan) Pointer() int {
	return p.pointer
}

func (p *PalettePlan) Destination() int {
	return p.plan.Destination.Start
}

func (p *PalettePlan) Length() int {
	return p.plan.Destination.End - p.plan.Destination.Start
}

func (p *PalettePlan) Changes() []PaletteChange {
	return slices.Clone(p.changes)
}

func (p *PalettePlan) Uses() []Use {
	return slices.Clone(p.uses)
}

func (s *Editor) PlanPalette(
	draft *PaletteDraft,
) (result *PalettePlan, err error) {
	defer func() {
		err = fault.Wrap(err, "game.plan_map_palette", fault.Context{
			Resource: PaletteField,
		})
	}()
	s.Refresh()
	if draft == nil || draft.source == nil {
		return nil, rom.ErrStale
	}
	if err := draft.source.binding.Check(s.context); err != nil {
		return nil, err
	}
	if bytes.Equal(draft.source.original, draft.content) {
		return nil, edit.ErrValue
	}
	uses, err := s.paletteUses(draft.source)
	if err != nil {
		return nil, err
	}
	changes := paletteChanges(draft.source.original, draft.content)
	builder := romwrite.NewBuilder(
		s.image.Data,
		romwrite.Protection{
			Pointer: func(_ []byte, _ romwrite.Owner, site int) error {
				return s.mapWriteSite(s.format, site, PaletteField)
			},
		},
	)
	if _, err := builder.Replace(
		draft.content,
		romwrite.PointerSite{
			Owner:        resourceOwner(PaletteField, draft.source.pointer),
			Address:      draft.source.pointer,
			ExpectedWord: gba.Uint32(s.image.Data, draft.source.pointer),
		},
	); err != nil {
		return nil, err
	}
	plan := builder.Plan()
	return &PalettePlan{
		commit:  edit.NewCommit(draft.source.binding, PaletteField, plan.Edit),
		plan:    plan,
		source:  draft.source.address,
		pointer: draft.source.pointer,
		changes: changes,
		uses:    uses,
	}, nil
}

func (s *Editor) ApplyPalette(plan *PalettePlan) (err error) {
	defer func() {
		err = fault.Wrap(err, "game.apply_map_palette", fault.Context{
			Resource: PaletteField,
		})
	}()
	if plan == nil {
		return rom.ErrStale
	}
	if err := plan.commit.Apply(s.context); err != nil {
		return err
	}
	s.Refresh()
	return nil
}
