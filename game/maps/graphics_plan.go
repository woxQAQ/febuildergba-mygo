package maps

import (
	"bytes"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// GraphicsUse keeps the loading role distinct from the entry's identity.
// Updated is true for both roles sharing the selected concrete PLIST entry.
type GraphicsUse struct {
	Chapter    int
	ResourceID int
	Pointer    int
	Slot       GraphicsSlot
	Updated    bool
}

type GraphicsPlan struct {
	commit         *edit.Commit
	plan           romwrite.WritePlan
	source         int
	pointer        int
	changed        []int
	uses           []GraphicsUse
	paletteChanges []PaletteChange
	paletteUses    []Use
	options        GraphicsImport
}

func (p *GraphicsPlan) Current(
	s *Editor,
) bool {
	return p != nil && p.commit.Current(s.context)
}

func (p *GraphicsPlan) Source() int {
	return p.source
}

func (p *GraphicsPlan) Pointer() int {
	return p.pointer
}

func (p *GraphicsPlan) Destination() int {
	return p.plan.Destination.Start
}

func (p *GraphicsPlan) Length() int {
	return p.plan.Destination.End - p.plan.Destination.Start
}

func (p *GraphicsPlan) ChangedTiles() []int {
	return slices.Clone(p.changed)
}

func (p *GraphicsPlan) Uses() []GraphicsUse {
	return slices.Clone(p.uses)
}

func (p *GraphicsPlan) PaletteChanges() []PaletteChange {
	return slices.Clone(p.paletteChanges)
}

func (p *GraphicsPlan) PaletteUses() []Use {
	return slices.Clone(p.paletteUses)
}

func (p *GraphicsPlan) ImportOptions() GraphicsImport {
	return p.options
}

func (s *Editor) graphicsUses(g *Graphics) ([]GraphicsUse, error) {
	chapters := s.records.Table(records.Chapters)
	if chapters == nil || chapters.Err != nil {
		return nil, edit.ErrLayout
	}
	list, ok := gba.Pointer(s.image.Data, s.format.Graphics)
	if !ok {
		return nil, ErrMap
	}
	var uses []GraphicsUse
	found := false
	for _, row := range chapters.Rows {
		for slot, consumer := range graphicsConsumers {
			id, err := s.records.Value(records.Chapters, row.ID, consumer.field)
			if err != nil {
				return nil, err
			}
			if consumer.optional && id == 0 {
				continue
			}
			site := list + int(id)*4
			address, valid := gba.Pointer(s.image.Data, site)
			if !valid || address != g.input.address {
				continue
			}
			updated := site == g.input.pointer
			uses = append(
				uses,
				GraphicsUse{
					Chapter:    row.ID,
					ResourceID: int(id),
					Pointer:    site,
					Slot:       GraphicsSlot(slot),
					Updated:    updated,
				},
			)
			if !updated {
				continue
			}
			if len(g.input.data) > consumer.limit {
				return nil, ErrGraphicsReference
			}
			if row.ID == g.chapter && GraphicsSlot(slot) == g.slot {
				found = true
			}
		}
	}
	if !found {
		return nil, rom.ErrStale
	}
	return uses, nil
}

func (s *Editor) PlanGraphics(
	draft *GraphicsDraft,
) (result *GraphicsPlan, err error) {
	defer func() {
		err = fault.Wrap(err, "game.plan_map_graphics", fault.Context{
			Resource: GraphicsField,
		})
	}()
	s.Refresh()
	if draft == nil || draft.source == nil {
		return nil, rom.ErrStale
	}
	g := draft.source
	if err := g.binding.Check(s.context); err != nil {
		return nil, err
	}
	pixelsChanged := !bytes.Equal(g.input.data, draft.content)
	colorsChanged := !bytes.Equal(g.palette, draft.palette)
	if !pixelsChanged && !colorsChanged {
		return nil, edit.ErrValue
	}
	var uses []GraphicsUse
	if pixelsChanged {
		uses, err = s.graphicsUses(g)
		if err != nil {
			return nil, err
		}
	}
	var paletteUses []Use
	var changes []PaletteChange
	if colorsChanged {
		paletteUses, err = s.paletteUses(g.paletteSource)
		if err != nil {
			return nil, err
		}
		changes = paletteChanges(g.palette, draft.palette)
	}
	var changed []int
	for tile := range g.Count() {
		if !bytes.Equal(
			g.input.data[tile*32:(tile+1)*32],
			draft.content[tile*32:(tile+1)*32],
		) {
			changed = append(changed, tile)
		}
	}
	builder := romwrite.NewBuilder(
		s.image.Data,
		romwrite.Protection{
			Pointer: func(_ []byte, owner romwrite.Owner, site int) error {
				field := GraphicsField
				if owner == resourceOwner(PaletteField, site) {
					field = PaletteField
				}
				return s.mapWriteSite(s.format, site, field)
			},
		},
	)
	if pixelsChanged {
		if _, err := builder.Replace(
			draft.encoded,
			romwrite.PointerSite{
				Owner:        resourceOwner(GraphicsField, g.input.pointer),
				Address:      g.input.pointer,
				ExpectedWord: gba.Uint32(s.image.Data, g.input.pointer),
			},
		); err != nil {
			return nil, err
		}
	}
	if colorsChanged {
		p := g.paletteSource
		if _, err := builder.Replace(draft.palette, romwrite.PointerSite{
			Owner:        resourceOwner(PaletteField, p.pointer),
			Address:      p.pointer,
			ExpectedWord: gba.Uint32(s.image.Data, p.pointer),
		}); err != nil {
			return nil, err
		}
	}
	plan := builder.Plan()
	return &GraphicsPlan{
		commit:         edit.NewCommit(g.binding, GraphicsField, plan.Edit),
		plan:           plan,
		source:         g.input.address,
		pointer:        g.input.pointer,
		changed:        changed,
		uses:           uses,
		paletteChanges: changes,
		paletteUses:    paletteUses,
		options:        draft.options,
	}, nil
}

func (s *Editor) ApplyGraphics(plan *GraphicsPlan) (err error) {
	defer func() {
		err = fault.Wrap(err, "game.apply_map_graphics", fault.Context{
			Resource: GraphicsField,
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
