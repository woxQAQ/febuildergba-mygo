package game

import (
	"github.com/woxQAQ/febuildergba-mygo/game/graphics"
	"github.com/woxQAQ/febuildergba-mygo/game/references"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// codeScanStart skips the ROM header, which is not Thumb code and holds the
// cartridge entry point the parser reads separately.
const codeScanStart = 0xC0

// ReferenceGraph collects the places every domain declares and resolves the
// pointers they hold against data, so a report can name what reaches a region.
// The session claims already distinguish a pointer site from a payload extent;
// this adapter only translates them, which keeps one declaration per resource
// rather than a second, drifting list.
func (s *Session) ReferenceGraph(data []byte) *references.Graph {
	claims := s.claims(data)
	nodes := make([]references.Node, 0, len(claims))
	sites := make([]references.Site, 0, len(claims))
	for _, claim := range claims {
		if claim.Site {
			sites = append(sites, references.Site{
				Address: claim.Start,
				Owner:   claim.Owner,
				Host:    claim.Host,
				Pointer: true,
			})
			continue
		}
		nodes = append(
			nodes,
			references.Node{
				Range: claim.Range,
				Owner: claim.Owner,
			},
		)
	}
	return references.New(data, nodes, sites, codeReferences(data)...)
}

// codeReferences turns PC-relative loads into references. The pinned reference
// search starts here, because code names most payloads through the literal pool
// rather than through a declared table.
//
// Only a word that resolves inside the image becomes a reference. The scan reads
// every halfword, so data that happens to look like a load, and constants that
// happen to sit in the cartridge window, both appear among the literals; requiring
// the word to name bytes inside the image keeps those out without guessing which
// halfwords are code.
func codeReferences(data []byte) []references.Reference {
	literals := gba.Literals(data, codeScanStart, len(data))
	refs := make([]references.Reference, 0, len(literals))
	for _, literal := range literals {
		if _, ok := gba.Pointer(data, literal.Pool); !ok {
			continue
		}
		refs = append(refs, references.Reference{
			Address:  literal.Pool,
			Consumer: literal.Instruction,
		})
	}
	return refs
}

// ReferenceReport answers who declares and who names the bytes in region. It is
// the reverse direction of the per-domain navigation: the edit that moves a
// payload has to know every place that would follow it.
func (s *Session) ReferenceReport(
	data []byte,
	region romwrite.Range,
) references.Report {
	return s.ReferenceGraph(data).Report(region)
}

// imageReferences protects confirmed resources against an asset write. The
// claimed ranges exclude the asset's own root pointer: the item-icon pointer
// is the write target itself.
func (s *Session) imageReferences(
	data []byte,
	ref graphics.Ref,
) graphics.References {
	g := s.format
	result := s.Records.ImageReferences(data, ref)
	for _, claim := range s.claims(data) {
		if ref.Kind == graphics.ItemIcon && claim.Site &&
			claim.Owner == (romwrite.Owner{
				Resource: "itemicon",
			}) &&
			claim.Range == (romwrite.Range{
				Start: g.icons.Pointer,
				End:   g.icons.Pointer + 4,
			}) {
			continue
		}
		result.Ranges = append(result.Ranges, claim.Range)
	}
	result.Sites = append(
		result.Sites,
		g.text.Pointer,
		g.text.RootPointer,
		g.text.TreePointer,
		g.portraits.Pointer,
		g.icons.Palette,
	)
	if ref.Kind != graphics.ItemIcon {
		result.Sites = append(result.Sites, g.icons.Pointer)
	}
	return result
}
