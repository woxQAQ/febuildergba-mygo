package maps

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// TilesetChange and the plan's use list are immutable preview values.
type TilesetChange struct {
	Index  int
	Before TileDefinition
	After  TileDefinition
}

type TilesetPlan struct {
	commit  *edit.Commit
	plan    romwrite.WritePlan
	source  int
	pointer int
	changes []TilesetChange
	uses    []Use
}

func (p *TilesetPlan) Current(
	s *Editor,
) bool {
	return p != nil && p.commit.Current(s.context)
}

func (p *TilesetPlan) Source() int {
	return p.source
}

func (p *TilesetPlan) Pointer() int {
	return p.pointer
}

func (p *TilesetPlan) Destination() int {
	return p.plan.Destination.Start
}

func (p *TilesetPlan) Length() int {
	return p.plan.Destination.End - p.plan.Destination.Start
}

func (p *TilesetPlan) Changes() []TilesetChange {
	return slices.Clone(p.changes)
}

func (p *TilesetPlan) Uses() []Use {
	return slices.Clone(p.uses)
}

func (s *Editor) PlanTileset(
	draft *TilesetDraft,
) (result *TilesetPlan, err error) {
	defer func() {
		err = fault.Wrap(err, "game.plan_map_tileset", fault.Context{
			Resource: ConfigField,
		})
	}()
	s.Refresh()
	if draft == nil {
		return nil, rom.ErrStale
	}
	if err := draft.binding.Check(s.context); err != nil {
		return nil, err
	}
	if !draft.Modified() {
		return nil, edit.ErrValue
	}
	var changes []TilesetChange
	for index := range draft.Count() {
		before, after := tileDefinition(
			draft.resources.config,
			index,
		), tileDefinition(
			draft.content,
			index,
		)
		if before != after {
			changes = append(
				changes,
				TilesetChange{
					Index:  index,
					Before: before,
					After:  after,
				},
			)
		}
	}
	uses, err := s.mapResourceUses(
		s.format,
		ConfigField,
		draft.pointer,
		draft.address,
	)
	if err != nil {
		return nil, err
	}
	found := false
	for _, use := range uses {
		if !use.Updated {
			continue
		}
		found = found || use.Chapter == draft.chapter
		_, row, _, err := s.records.Resolve(
			records.Chapters,
			use.Chapter,
			ConfigField,
		)
		if err != nil {
			return nil, err
		}
		resources, err := s.format.tilesetResources(s.image.Data, row.Address)
		if err != nil {
			return nil, err
		}
		for _, change := range changes {
			for part, value := range change.After.Parts {
				if value != change.Before.Parts[part] &&
					!resources.hasGraphic(value.Tile) {
					return nil, fault.New(
						ErrTilesetReference,
						"game.shared_map_tileset",
						fault.Context{
							Table:      string(records.Chapters),
							RecordID:   new(use.Chapter),
							Resource:   ConfigField,
							ResourceID: new(change.Index),
						},
						nil,
					)
				}
			}
		}
	}
	if !found {
		return nil, rom.ErrStale
	}
	compressed, err := gba.CompressLZ77(draft.content)
	if err != nil {
		return nil, err
	}
	builder := romwrite.NewBuilder(s.image.Data, romwrite.Protection{
		Pointer: func(_ []byte, _ romwrite.Owner, site int) error {
			return s.mapWriteSite(s.format, site, ConfigField)
		},
	})
	if _, err := builder.Replace(
		compressed,
		romwrite.PointerSite{
			Owner:        resourceOwner(ConfigField, draft.pointer),
			Address:      draft.pointer,
			ExpectedWord: gba.Uint32(s.image.Data, draft.pointer),
		},
	); err != nil {
		return nil, err
	}
	plan := builder.Plan()
	return &TilesetPlan{
		commit: edit.NewCommit(
			draft.binding,
			ConfigField,
			plan.Edit,
		),
		plan:    plan,
		source:  draft.address,
		pointer: draft.pointer,
		changes: changes,
		uses:    uses,
	}, nil
}

func (s *Editor) ApplyTileset(plan *TilesetPlan) (err error) {
	defer func() {
		err = fault.Wrap(err, "game.apply_map_tileset", fault.Context{
			Resource: ConfigField,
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
