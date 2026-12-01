package worldmap

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
)

// RouteDraft owns the endpoints, movement and road layout of one native route.
type RouteDraft struct {
	stamp    edit.Stamp
	original Route
	nodes    [2]int
	points   []MovementPoint
	road     *RoadDraft
	roadErr  error
}

func (e *Editor) NewRouteDraft(id int) (*RouteDraft, error) {
	routes, err := e.Routes()
	if err != nil {
		return nil, err
	}
	if id < 0 || id >= len(routes) {
		return nil, edit.ErrValue
	}
	r := routes[id]
	road, roadErr := newRoadDraft(
		e.context.Capture().Data,
		e.format.Scene,
		r.Road,
	)
	return &RouteDraft{
		stamp:    e.routeStamp,
		original: r,
		nodes:    r.Nodes,
		points:   r.Points(),
		road:     road,
		roadErr:  roadErr,
	}, nil
}

func (d *RouteDraft) Current(
	e *Editor,
) bool {
	return d != nil && d.stamp.Current(e.context)
}

func (d *RouteDraft) Road() (*RoadDraft, error) {
	return d.road, d.roadErr
}

func (d *RouteDraft) Modified() bool {
	return d.nodes != d.original.Nodes ||
		!slices.Equal(
			d.points,
			d.original.points,
		) || d.road != nil && d.road.Modified()
}

func (d *RouteDraft) Route() Route {
	r := d.original
	r.Nodes = d.nodes
	r.points = slices.Clone(d.points)
	return r
}

func (d *RouteDraft) SetNode(endpoint, id int) error {
	if endpoint < 0 || endpoint > 1 || id < 0 || id >= NodeCount {
		return edit.ErrValue
	}
	d.nodes[endpoint] = id
	return nil
}

// SetPoints retains structurally valid input; order and progress are validated
// at planning so a point can be reordered before its time is corrected.
func (d *RouteDraft) SetPoints(points []MovementPoint) error {
	if d.original.MovementErr != nil {
		return d.original.MovementErr
	}
	if len(points) > MaxMovementPoints {
		return edit.ErrValue
	}
	for _, p := range points {
		if p.Progress < 1 || p.Progress >= MovementEnd || p.X < -32768 ||
			p.X > 32767 ||
			p.Y < -32768 ||
			p.Y > 32767 {
			return edit.ErrValue
		}
	}
	d.points = slices.Clone(points)
	return nil
}
