// Package terrain edits native class movement costs and terrain bonuses.
package terrain

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

var ErrTable = fault.Code{
	ID:   "game.invalid_terrain",
	Kind: fault.InvalidData,
}

type Kind string

const (
	Normal     Kind = "move_normal"
	Rain       Kind = "move_rain"
	Snow       Kind = "move_snow"
	Avoid      Kind = "terrain_avoid"
	Defense    Kind = "terrain_defense"
	Resistance Kind = "terrain_resistance"

	// Global tables shared by all classes. Ballista is absent in FE6.
	Recovery       Kind = "terrain_recovery"
	StatusRecovery Kind = "terrain_status_recovery"
	InfoDisplay    Kind = "terrain_info_display"
	Ballista       Kind = "terrain_ballista"
)

func (k Kind) Movement() bool {
	return k == Normal || k == Rain || k == Snow || k == InfoDisplay ||
		k == Ballista
}

type Column struct {
	Kind   Kind
	Offset int
}

// GlobalSite is the pointer site of one version-wide terrain table; site 0
// marks a table the version does not offer.
type GlobalSite struct {
	Kind Kind
	Site int
}

type Format struct {
	count   int
	columns []Column
	globals []GlobalSite
}

// FE6Layout is the FE6 class table's terrain columns and shared tables.
func FE6Layout(globals ...GlobalSite) Format {
	return Format{
		51,
		[]Column{
			{Normal, 52},
			{Avoid, 56},
			{Defense, 60},
			{Resistance, 64},
		},
		globals,
	}
}

// FE7Layout is the terrain layout shared by FE7 and FE8.
func FE7Layout(globals ...GlobalSite) Format {
	return Format{
		65,
		[]Column{
			{Normal, 56},
			{Rain, 60},
			{Snow, 64},
			{Avoid, 68},
			{Defense, 72},
			{Resistance, 76},
		},
		globals,
	}
}

func (f Format) Count() int        { return f.count }
func (f Format) Columns() []Column { return slices.Clone(f.columns) }

// Globals returns the offered shared tables in declaration order.
func (f Format) Globals() []GlobalSite {
	return slices.Clone(f.globals)
}

// Class describes the current record layout, including manual table
// locations. Host names the containing record, so the session can tell an
// owner's own pointer from damage.
type Class struct {
	ID, Address, Length int
	Name                string
	Host                romwrite.Owner
}

type Reference struct {
	Class            Class
	Kind             Kind
	Pointer, Address int
}

type Table struct {
	Reference

	Values []int
	Empty  bool
	Err    error
}

func (f Format) Read(data []byte, class Class) []Table {
	result := make([]Table, len(f.columns))
	for i, column := range f.columns {
		table := &result[i]
		table.Reference = Reference{
			Class:   class,
			Kind:    column.Kind,
			Pointer: class.Address + column.Offset,
		}
		site := table.Pointer
		switch {
		case class.Address < 0xC0 || column.Offset+4 > class.Length || site%4 != 0 || !gba.Within(data, site, 4):
			table.Err = ErrTable
		case gba.Uint32(data, site) == 0:
			table.Empty = true
		default:
			address, valid := gba.Pointer(data, site)
			table.Address = address
			if !valid || address < 0xC0 || !gba.Within(data, address, f.count) {
				table.Err = ErrTable
				break
			}
			table.Values = make([]int, f.count)
			for id := range table.Values {
				table.Values[id] = int(
					int8(data[address+id]),
				) // #nosec G115 -- native signed-byte interpretation.
			}
		}
		if table.Err != nil {
			table.Err = fault.Wrap(table.Err, "terrain.read", fault.Context{
				Resource: "terrain",
				RecordID: &class.ID,
				Field:    string(column.Kind),
			})
		}
	}
	return result
}

// Claims declares each class's column pointers (hosted by the class record)
// and their payloads. Slot is the column index, so two columns or two classes
// aliasing one position conflict instead of silently sharing it.
func (f Format) Claims(data []byte, classes []Class) []romwrite.Claim {
	var result []romwrite.Claim
	for _, class := range classes {
		for slot, table := range f.Read(data, class) {
			owner := romwrite.Owner{
				Resource: "terrain",
				ID:       class.ID,
				Slot:     slot,
			}
			if table.Pointer >= 0xC0 && gba.Within(data, table.Pointer, 4) &&
				table.Pointer+4 <= class.Address+class.Length {
				result = append(
					result,
					romwrite.Claim{
						Start: table.Pointer,
						End:   table.Pointer + 4,
						Owner: owner,
						Host:  class.Host,
						Site:  true,
					},
				)
			}
			if table.Address >= 0xC0 && table.Address < len(data) {
				result = append(
					result,
					romwrite.Claim{
						Start: table.Address,
						End:   min(table.Address+f.count, len(data)),
						Owner: owner,
					},
				)
			}
		}
	}
	return result
}

// GlobalTable is one version-wide terrain table read from its pointer site.
type GlobalTable struct {
	Kind             Kind
	Pointer, Address int
	Values           []int
	Empty            bool
	Err              error
}

// ReadGlobal decodes one shared table by its declared site.
func (f Format) ReadGlobal(data []byte, site GlobalSite) GlobalTable {
	table := GlobalTable{Kind: site.Kind, Pointer: site.Site}
	switch {
	case site.Site < 0xC0 || site.Site%4 != 0 || !gba.Within(data, site.Site, 4):
		table.Err = ErrTable
	case gba.Uint32(data, site.Site) == 0:
		table.Empty = true
	default:
		address, valid := gba.Pointer(data, site.Site)
		table.Address = address
		if !valid || address < 0xC0 || !gba.Within(data, address, f.count) {
			table.Err = ErrTable
			break
		}
		table.Values = make([]int, f.count)
		for id := range table.Values {
			table.Values[id] = int(
				int8(data[address+id]),
			) // #nosec G115 -- native signed-byte interpretation.
		}
	}
	if table.Err != nil {
		table.Err = fault.Wrap(table.Err, "terrain.read_global", fault.Context{
			Resource: "terrain",
			Field:    string(site.Kind),
		})
	}
	return table
}

// GlobalClaims declares each shared table's pointer site and payload. Sites
// are standalone literal words, so they have no host record.
func (f Format) GlobalClaims(data []byte) []romwrite.Claim {
	var result []romwrite.Claim
	for slot, site := range f.globals {
		table := f.ReadGlobal(data, site)
		owner := romwrite.Owner{Resource: "terrain", ID: -1, Slot: slot}
		if table.Pointer >= 0xC0 && gba.Within(data, table.Pointer, 4) {
			result = append(
				result,
				romwrite.Claim{
					Start: table.Pointer,
					End:   table.Pointer + 4,
					Owner: owner,
					Site:  true,
				},
			)
		}
		if table.Address >= 0xC0 && table.Address < len(data) {
			result = append(
				result,
				romwrite.Claim{
					Start: table.Address,
					End:   min(table.Address+f.count, len(data)),
					Owner: owner,
				},
			)
		}
	}
	return result
}

// NameKey uses native terrain identities; unknown IDs remain visible by number.
// These labels do not claim to decode a modified ROM's terrain name table.
func (f Format) NameKey(id int) string {
	if id < 0 || id >= f.count {
		return "terrain_unknown"
	}
	return "terrain_" + terrainNames[id]
}

var terrainNames = [...]string{
	"unknown",
	"plains",
	"road",
	"village",
	"village_closed",
	"house",
	"armory",
	"vendor",
	"arena",
	"unknown",
	"fort",
	"castle_gate",
	"forest",
	"thicket",
	"sand",
	"desert",
	"river",
	"mountain",
	"peak",
	"bridge",
	"drawbridge",
	"sea",
	"lake",
	"floor",
	"magic_floor",
	"fence",
	"wall",
	"damaged_wall",
	"rubble",
	"pillar",
	"door",
	"throne",
	"empty_chest",
	"chest",
	"roof",
	"gate",
	"church",
	"ruins",
	"cliff",
	"ballista",
	"long_ballista",
	"killer_ballista",
	"ship",
	"shipwreck",
	"unknown",
	"stairs",
	"unknown",
	"glacier",
	"arena",
	"valley",
	"fence",
	"snag",
	"snag_bridge",
	"sky",
	"deeps",
	"village_ruins",
	"inn",
	"barrel",
	"bone",
	"dark",
	"water",
	"gunnels",
	"deck",
	"brace",
	"mast",
}
