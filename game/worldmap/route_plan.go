package worldmap

import (
	"encoding/binary"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

type RoutePlan struct {
	commit      *edit.Commit
	before      Route
	after       Route
	appended    romwrite.Range
	shared      []int
	roadShared  []int
	roadChanges []RoadChange
}

func (p *RoutePlan) Current(
	e *Editor,
) bool {
	return p != nil && p.commit.Current(e.context)
}

func (p *RoutePlan) Before() Route {
	return p.before
}

func (p *RoutePlan) After() Route {
	return p.after
}

func (p *RoutePlan) Appended() romwrite.Range {
	return p.appended
}

// Shared lists known route IDs still using the old movement pointer.
func (p *RoutePlan) Shared() []int {
	return slices.Clone(p.shared)
}

func (p *RoutePlan) RoadShared() []int {
	return slices.Clone(p.roadShared)
}

func (p *RoutePlan) RoadChanges() []RoadChange {
	return slices.Clone(p.roadChanges)
}

func (e *Editor) PlanRoute(d *RouteDraft) (plan *RoutePlan, err error) {
	defer func() {
		err = fault.Wrap(err, "worldmap.plan_route", fault.Context{
			Resource: RouteResource,
		})
	}()
	if d == nil {
		return nil, rom.ErrStale
	}
	if err = d.stamp.Check(e.context); err != nil {
		return nil, err
	}
	if !d.Modified() || e.source.ProtectRange == nil {
		return nil, edit.ErrValue
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	r := d.original
	if err = e.source.ProtectRange(
		image.Data,
		r.Owner(),
		romwrite.Range{
			Start: r.Address,
			End:   r.Address + RouteSize,
		},
	); err != nil {
		return nil, fault.New(
			ErrReference,
			"worldmap.protect_route",
			fault.Context{
				Resource: RouteResource,
				RecordID: new(r.ID),
			},
			err,
		)
	}
	routes, err := e.format.Routes(image.Data)
	if err != nil {
		return nil, err
	}
	if d.nodes != r.Nodes {
		if _, err = e.format.Nodes(image.Data); err != nil {
			return nil, err
		}
		if err = validateConnections(routes, r.ID, d.nodes); err != nil {
			return nil, err
		}
	}
	plan = &RoutePlan{
		before: r,
		after:  d.Route(),
	}
	builder := romwrite.NewBuilder(image.Data, romwrite.Protection{
		Pointer: e.source.ProtectPointer,
		Range:   e.source.ProtectRange,
	})
	if d.road != nil && d.road.Modified() {
		plan.roadChanges = d.road.changes()
		for _, other := range routes {
			if other.ID != r.ID && other.Road == r.Road {
				plan.roadShared = append(plan.roadShared, other.ID)
			}
		}
		plan.after.Road, err = builder.Replace(
			d.road.encode(),
			romwrite.PointerSite{
				Owner: romwrite.Owner{
					Resource: "worldmap.roads",
					ID:       r.ID,
				},
				Address:      r.Address,
				ExpectedWord: gba.Uint32(image.Data, r.Address),
			},
		)
		if err != nil {
			return nil, err
		}
	}
	if !slices.Equal(d.points, r.points) {
		previous := 0
		for _, point := range d.points {
			if point.Progress <= previous {
				return nil, ErrMovement
			}
			previous = point.Progress
		}
		for _, other := range routes {
			if r.Movement != 0 && other.ID != r.ID &&
				other.Movement == r.Movement {
				plan.shared = append(plan.shared, other.ID)
			}
		}
		pointer := romwrite.PointerSite{
			Owner: romwrite.Owner{
				Resource: "worldmap.movement",
				ID:       r.ID,
			},
			Address:      r.Address + 8,
			ExpectedWord: gba.Uint32(image.Data, r.Address+8),
		}
		if len(d.points) == 0 {
			if err = builder.ClearPointer(pointer); err != nil {
				return nil, err
			}
			plan.after.Movement = 0
		} else {
			var payload []byte
			for _, p := range d.points {
				payload = binary.LittleEndian.AppendUint32(
					payload,
					uint32( // #nosec G115 -- SetPoints bounds progress to 1..4095.
						p.Progress,
					),
				)
				payload = binary.LittleEndian.AppendUint16(
					payload,
					uint16(p.X&0xFFFF),
				)
				payload = binary.LittleEndian.AppendUint16(
					payload,
					uint16(p.Y&0xFFFF),
				)
			}
			end := r.terminator
			if r.Movement == 0 {
				end = [8]byte{
					0xFF,
					0xFF,
					0xFF,
					0xFF,
					0,
					0,
					0,
					0,
				}
			}
			payload = append(payload, end[:]...)
			plan.after.Movement, err = builder.Replace(payload, pointer)
			if err != nil {
				return nil, err
			}
		}
	}
	if d.nodes != r.Nodes {
		if err = builder.Patch(
			r.Owner(),
			r.Address+4,
			[]byte{
				byte( // #nosec G115 -- validateConnections bounds native node IDs.
					d.nodes[0],
				),
				byte( // #nosec G115 -- validateConnections bounds native node IDs.
					d.nodes[1],
				),
			},
		); err != nil {
			return nil, err
		}
	}
	allocation := builder.Plan()
	plan.appended = allocation.Destination
	plan.commit = edit.NewCommit(d.stamp, RouteResource, allocation.Edit)
	return plan, nil
}

func (e *Editor) ApplyRoute(plan *RoutePlan) error {
	if plan == nil {
		return rom.ErrStale
	}
	return fault.Wrap(
		plan.commit.Apply(e.context),
		"worldmap.apply_route",
		fault.Context{
			Resource: RouteResource,
		},
	)
}
