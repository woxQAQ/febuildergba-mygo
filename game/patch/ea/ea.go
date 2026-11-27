// Package ea compiles the Event Assembler subset that patch definitions use into
// ROM writes. The pinned editor shells out to an external assembler and only
// reads back the changed blocks; assembling in process lets an install be
// previewed, reviewed and undone like every other write.
//
// Only what the vendored patch tree actually needs is implemented: data
// directives, labels, the preprocessor, the event codes a definition writes and
// the extension macros it calls. The extension library the pinned editor loaded
// from its assembler directory is not in the tree, so prelude.event carries the
// expansions this package stands in for. ARM and Thumb instruction assembly is
// not part of this package.
package ea

import (
	"maps"
	"strconv"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// ErrSyntax marks a source the compiler cannot read.
var ErrSyntax = fault.Code{
	ID:   "game.ea_syntax",
	Kind: fault.InvalidInput,
}

// ErrUnsupported marks a directive or statement this build does not implement.
var ErrUnsupported = fault.Code{
	ID:   "game.unsupported_ea",
	Kind: fault.Unsupported,
}

// ErrMissing marks a file the source references but the tree does not carry.
var ErrMissing = fault.Code{
	ID:   "game.missing_ea_source",
	Kind: fault.NotFound,
}

// Pos is one location in a source, kept for diagnostics.
type Pos struct {
	File string
	Line int
}

// Options carries what the pinned wrapper defined before including the payload:
// the free-area bases and the ROM-derived table pointers. A zero base leaves the
// macro undefined, so a source that mentions it fails instead of writing at 0.
type Options struct {
	// Origin is the address the payload assembles from, the point the pinned
	// wrapper places before including it. Zero leaves the origin unset, so a
	// payload has to ORG for itself.
	Origin      int
	FreeArea    int
	ProgramArea int
	DataArea    int
	// Defines adds further prelude macros, spelled as their replacement text.
	Defines map[string]string
	// Language selects the event code table; empty means data directives only.
	Language Language
}

// Write is one contiguous byte run placed at a file offset.
type Write struct {
	Offset int
	Data   []byte
}

// Program is one assembled payload. Writes stay in source order, so a later
// write may cover an earlier one as it does on the assembler's output.
type Program struct {
	Writes []Write
	// Symbols maps every label to the offset it was assembled at.
	Symbols map[string]int
	// Extent is one past the highest offset the payload touches.
	Extent int
}

// hex renders a number the way definitions spell one.
func hex(value int) string {
	return "0x" + strconv.FormatInt(int64(value), 16)
}

// prelude renders the macros the pinned wrapper supplied, so a definition that
// tests for them takes the same branches it does in the pinned editor.
func (o Options) prelude() map[string]string {
	defines := make(map[string]string, len(o.Defines)+3)
	maps.Copy(defines, o.Defines)
	if o.FreeArea != 0 {
		defines["FreeSpace"] = hex(o.FreeArea)
	}
	if o.ProgramArea != 0 {
		defines["FEBUILDER_EXTRA_ORG"] = hex(o.ProgramArea)
	}
	if o.DataArea != 0 {
		defines["FEBUILDER_DATA_ORG"] = hex(o.DataArea)
	}
	return defines
}
