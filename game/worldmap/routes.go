package worldmap

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

const (
	RouteResource = "worldmap.routes"
	RouteCount    = 32
	RouteSize     = 12
	// The native mover reserves sixteen coordinate words, including both nodes.
	MaxMovementPoints = 6
	MovementEnd       = 4096
)

var (
	ErrRoutes = fault.Code{
		ID:   "game.invalid_worldmap_routes",
		Kind: fault.InvalidData,
	}
	ErrMovement = fault.Code{
		ID:   "game.invalid_worldmap_movement",
		Kind: fault.InvalidData,
	}
	ErrConnections = fault.Code{
		ID:   "game.worldmap_connections",
		Kind: fault.InvalidInput,
	}
)

// MovementPoint is an intermediate pixel position at a fraction of total travel
// time. Progress 0 and 4096 belong to the route's nodes, not stored points.
type MovementPoint struct {
	Progress int
	X        int
	Y        int
}

type Route struct {
	ID          int
	Address     int
	Nodes       [2]int
	Road        int
	Movement    int
	MovementErr error
	points      []MovementPoint
	terminator  [8]byte
}

func (r Route) Owner() romwrite.Owner {
	return romwrite.Owner{
		Resource: RouteResource,
		ID:       r.ID,
	}
}

func (r Route) Points() []MovementPoint {
	return slices.Clone(r.points)
}

func (f Format) Routes(data []byte) ([]Route, error) {
	if f.RoutePointer == 0 {
		return nil, nil
	}
	at, valid := gba.Pointer(data, f.RoutePointer)
	if !valid || at < 0xC0 || at%4 != 0 ||
		!gba.Within(data, at, RouteCount*RouteSize) {
		return nil, fault.Wrap(
			ErrRoutes,
			"worldmap.read_routes",
			fault.Context{
				Range: &fault.Range{
					Offset: f.RoutePointer,
					Length: 4,
					Size:   len(data),
				},
			},
		)
	}
	routes := make([]Route, RouteCount)
	for i := range routes {
		address := at + i*RouteSize
		r := Route{
			ID:      i,
			Address: address,
			Nodes: [2]int{
				int(int8( // #nosec G115 -- Native signed-byte node ID.
					data[address+4],
				)),
				int(int8( // #nosec G115 -- Native signed-byte node ID.
					data[address+5],
				)),
			},
		}
		r.Road, _ = gba.Pointer(data, address)
		if gba.Uint32(data, address+8) != 0 {
			var valid bool
			r.Movement, valid = gba.Pointer(data, address+8)
			if !valid || r.Movement < 0xC0 || r.Movement%4 != 0 {
				r.MovementErr = ErrMovement
			} else {
				r.points, r.terminator, r.MovementErr = readMovement(
					data,
					r.Movement,
				)
			}
		}
		routes[i] = r
	}
	return routes, nil
}

func readMovement(data []byte, at int) ([]MovementPoint, [8]byte, error) {
	var points []MovementPoint
	for i := 0; i <= MaxMovementPoints; i++ {
		pos := at + i*8
		if !gba.Within(data, pos, 8) {
			break
		}
		progress := int(
			int32(gba.Uint32(data, pos)),
		) // #nosec G115 -- Negative native words terminate movement.
		if progress < 0 {
			return points, [8]byte(data[pos : pos+8]), nil
		}
		points = append(
			points,
			MovementPoint{
				progress,
				int(int16( // #nosec G115 -- Native signed-halfword coordinate.
					gba.Uint16(data, pos+4),
				)),
				int(int16( // #nosec G115 -- Native signed-halfword coordinate.
					gba.Uint16(data, pos+6),
				)),
			},
		)
	}
	return nil, [8]byte{}, ErrMovement
}

func (f Format) routeClaims(data []byte) []romwrite.Claim {
	if f.RoutePointer < 0xC0 || !gba.Within(data, f.RoutePointer, 4) {
		return nil
	}
	claims := []romwrite.Claim{
		{
			Start: f.RoutePointer,
			End:   f.RoutePointer + 4,
			Owner: romwrite.Owner{
				Resource: RouteResource,
				ID:       -1,
			},
			Site: true,
		},
	}
	routes, _ := f.Routes(data)
	for _, r := range routes {
		claims = append(
			claims,
			romwrite.Claim{
				Start: r.Address,
				End:   r.Address + RouteSize,
				Owner: r.Owner(),
			},
		)
		for _, payload := range []struct {
			site     int
			at       int
			length   int
			resource string
		}{
			{r.Address, r.Road, 0, "worldmap.roads"},
			{r.Address + 8, r.Movement, 0, "worldmap.movement"},
		} {
			owner := romwrite.Owner{
				Resource: payload.resource,
				ID:       r.ID,
			}
			claims = append(
				claims,
				romwrite.Claim{
					Start: payload.site,
					End:   payload.site + 4,
					Owner: owner,
					Host:  r.Owner(),
					Site:  true,
				},
			)
			if payload.site == r.Address {
				_, payload.length, _ = readRoad(data, payload.at)
			} else if r.MovementErr == nil && r.Movement != 0 {
				payload.length = (len(r.points) + 1) * 8
			}
			// Even a malformed resource has a confirmed first header. It must
			// not become writable merely because the rest cannot be decoded.
			aligned := payload.at%4 == 0 ||
				payload.site == r.Address && payload.at%2 == 0
			if payload.length == 0 && payload.at >= 0xC0 && aligned &&
				gba.Within(data, payload.at, 4) {
				payload.length = 4
			}
			if payload.at >= 0xC0 && payload.length > 0 &&
				gba.Within(data, payload.at, payload.length) {
				claims = append(
					claims,
					romwrite.Claim{
						Start: payload.at,
						End:   payload.at + payload.length,
						Owner: owner,
					},
				)
			}
		}
	}
	return claims
}

func (e *Editor) RoutesAvailable() bool {
	return e.format.RoutePointer != 0
}

func (e *Editor) Routes() ([]Route, error) {
	if !e.routeStamp.Current(e.context) {
		image := e.context.Capture()
		e.routeStamp = image.Stamp()
		e.routes, e.routeErr = nil, e.context.Validate(image.Data)
		if e.routeErr == nil {
			e.routes, e.routeErr = e.format.Routes(image.Data)
		}
	}
	return slices.Clone(e.routes), e.routeErr
}

func validateConnections(routes []Route, id int, nodes [2]int) error {
	if nodes[0] < 0 || nodes[0] >= NodeCount || nodes[1] < 0 ||
		nodes[1] >= NodeCount ||
		nodes[0] == nodes[1] {
		return ErrConnections
	}
	var counts [NodeCount]int
	for _, r := range routes {
		if r.ID == id {
			r.Nodes = nodes
		} else if r.Nodes == nodes || r.Nodes == [2]int{
			nodes[1],
			nodes[0],
		} {
			return ErrConnections
		}
		for _, n := range r.Nodes {
			if n >= 0 && n < NodeCount {
				counts[n]++
			}
		}
	}
	for _, n := range nodes {
		// Node zero's native consumer writes one additional connection slot.
		limit := 7
		if n == 0 {
			limit = 6
		}
		if counts[n] > limit {
			return ErrConnections
		}
	}
	return nil
}
