package worldmap

import (
	"bytes"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

type RoadTilesetPlan struct {
	commit   *edit.Commit
	appended romwrite.Range
}

func (p *RoadTilesetPlan) Current(
	e *Editor,
) bool {
	return p != nil && p.commit.Current(e.context)
}

func (p *RoadTilesetPlan) Appended() romwrite.Range {
	return p.appended
}

func (e *Editor) PlanRoadTileset(
	d *RoadTilesetDraft,
) (plan *RoadTilesetPlan, err error) {
	defer func() {
		err = fault.Wrap(err, "worldmap.plan_road_tileset", fault.Context{})
	}()
	if d == nil {
		return nil, rom.ErrStale
	}
	if err = d.source.stamp.Check(e.context); err != nil {
		return nil, err
	}
	if e.source.ProtectPointer == nil || d.source.format != e.format.Scene {
		return nil, edit.ErrLayout
	}
	snapshot := e.context.Capture()
	if err = e.context.Validate(snapshot.Data); err != nil {
		return nil, err
	}
	builder := romwrite.NewBuilder(snapshot.Data, romwrite.Protection{
		Pointer: func(data []byte, owner romwrite.Owner, site int) error {
			if err := e.source.ProtectPointer(data, owner, site); err != nil {
				return fault.New(
					ErrReference,
					"worldmap.protect_road_tileset",
					fault.Context{},
					err,
				)
			}
			return nil
		},
	})
	for _, part := range []struct {
		site       int
		before     []byte
		after      []byte
		compressed bool
	}{
		{e.format.Scene.RoadTiles, d.source.original.pixels, d.after.pixels, true},
		{e.format.Scene.RoadPalette, d.source.original.palette, d.after.palette, false},
	} {
		if bytes.Equal(part.before, part.after) {
			continue
		}
		sites := []int{
			part.site,
		}
		if part.site == e.format.Scene.RoadTiles {
			sites = d.source.tileSites
		}
		pointers := make([]romwrite.PointerSite, len(sites))
		for i, site := range sites {
			pointers[i] = romwrite.PointerSite{
				Owner: romwrite.Owner{
					Resource: "worldmap.scene",
					ID:       site,
				},
				Address:      site,
				ExpectedWord: gba.Uint32(snapshot.Data, site),
			}
		}
		payload := part.after
		if part.compressed {
			payload, err = gba.CompressLZ77(payload)
			if err != nil {
				return nil, err
			}
		}
		if _, err = builder.Replace(payload, pointers...); err != nil {
			return nil, err
		}
	}
	allocation := builder.Plan()
	return &RoadTilesetPlan{
		commit: edit.NewCommit(
			d.source.stamp,
			"worldmap.road_tileset",
			allocation.Edit,
		),
		appended: allocation.Destination,
	}, nil
}

func (e *Editor) ApplyRoadTileset(plan *RoadTilesetPlan) error {
	if plan == nil {
		return rom.ErrStale
	}
	return fault.Wrap(
		plan.commit.Apply(e.context),
		"worldmap.apply_road_tileset",
		fault.Context{},
	)
}
