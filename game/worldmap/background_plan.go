package worldmap

import (
	"bytes"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

type BackgroundPlan struct {
	commit   *edit.Commit
	appended romwrite.Range
}

func (p *BackgroundPlan) Current(
	e *Editor,
) bool {
	return p != nil && p.commit.Current(e.context)
}

func (p *BackgroundPlan) Appended() romwrite.Range {
	return p.appended
}

func (e *Editor) PlanBackground(
	d *BackgroundDraft,
) (plan *BackgroundPlan, err error) {
	defer func() {
		err = fault.Wrap(err, "worldmap.plan_background", fault.Context{})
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
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	builder := romwrite.NewBuilder(image.Data, romwrite.Protection{
		Pointer: func(data []byte, owner romwrite.Owner, site int) error {
			if err := e.source.ProtectPointer(data, owner, site); err != nil {
				return fault.New(
					ErrReference,
					"worldmap.protect_background",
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
		{e.format.Scene.Image, d.source.original.pixels, d.after.pixels, false},
		{e.format.Scene.paletteSite(d.source.tone), d.source.original.palette, d.after.palette, false},
		{e.format.Scene.PaletteMap, d.source.original.banks, d.after.banks, true},
	} {
		if bytes.Equal(part.before, part.after) {
			continue
		}
		sites := []int{
			part.site,
		}
		if part.site == e.format.Scene.paletteSite(d.source.tone) {
			sites = d.source.paletteSites
		}
		pointers := make([]romwrite.PointerSite, len(sites))
		for i, site := range sites {
			pointers[i] = romwrite.PointerSite{
				Owner: romwrite.Owner{
					Resource: "worldmap.scene",
					ID:       site,
				},
				Address:      site,
				ExpectedWord: gba.Uint32(image.Data, site),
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
	return &BackgroundPlan{
		commit: edit.NewCommit(
			d.source.stamp,
			"worldmap.background",
			allocation.Edit,
		),
		appended: allocation.Destination,
	}, nil
}

func (e *Editor) ApplyBackground(plan *BackgroundPlan) error {
	if plan == nil {
		return rom.ErrStale
	}
	return fault.Wrap(
		plan.commit.Apply(e.context),
		"worldmap.apply_background",
		fault.Context{},
	)
}
