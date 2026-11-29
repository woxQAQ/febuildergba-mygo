package references_test

import (
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/references"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// writePointer writes a code pointer at at.
func writePointer(data []byte, at, target int) {
	value := uint32(0x08000000 + target) // #nosec G115 -- fixed literal target
	for i := range 4 {
		data[at+i] = byte(value >> (i * 8) & 0xFF)
	}
}

// image builds a small image: a table root at 0x100 pointing at the table at
// 0x200, one row holding a pointer to a payload at 0x300, and a lone word at
// 0x180 that also resolves into the payload. Bytes no claim covers stand for
// unknown data.
func image() []byte {
	data := make([]byte, 0x400)
	pointer := func(at, target int) {
		value := uint32(
			0x08000000 + target,
		) // #nosec G115 -- fixed literal target
		for i := range 4 {
			data[at+i] = byte(value >> (i * 8) & 0xFF)
		}
	}
	pointer(0x100, 0x200)
	pointer(0x204, 0x300)
	writePointer(data, 0x180, 0x300)
	for i := range 0x20 {
		data[0x300+i] = byte(0xA0 + i) // #nosec G115 -- fixed payload
	}
	return data
}

func graph() (*references.Graph, []byte) {
	data := image()
	nodes := []references.Node{
		{
			Start: 0x200,
			End:   0x208,
			Owner: romwrite.Owner{
				Resource: "items",
			},
		},
		{
			Start: 0x300,
			End:   0x320,
			Owner: romwrite.Owner{
				Resource: "text",
			},
		},
	}
	sites := []references.Site{
		{
			Address: 0x100,
			Owner: romwrite.Owner{
				Resource: "items",
			},
			Pointer: true,
		},
		{
			Address: 0x204,
			Owner: romwrite.Owner{
				Resource: "text",
			},
			Host: romwrite.Owner{
				Resource: "items",
				ID:       1,
			},
			Field:   "name",
			Pointer: true,
		},
	}
	return references.New(data, nodes, sites), data
}

// TestUsesNamesTheDeclaredPlacesInARegion covers the reverse query: a pointer
// site whose word resolves inside the region is a use, with the record that
// hosts it and the field it sits in.
func TestUsesNamesTheDeclaredPlacesInARegion(t *testing.T) {
	g, _ := graph()
	uses := g.Uses(romwrite.Range{
		Start: 0x300,
		End:   0x320,
	})
	if len(uses) != 1 {
		t.Fatalf("uses: %+v", uses)
	}
	use := uses[0]
	if use.Address != 0x204 || use.Target != 0x300 {
		t.Fatalf("use: %+v", use)
	}
	if use.Host != (romwrite.Owner{
		Resource: "items",
		ID:       1,
	}) ||
		use.Field != "name" {
		t.Fatalf("host: %+v", use)
	}
	// A region nothing names has no uses, and one named by a table root reports
	// that root.
	if got := g.Uses(romwrite.Range{
		Start: 0x3C0,
		End:   0x3C8,
	}); len(got) != 0 {
		t.Fatalf("unrelated region: %+v", got)
	}
	roots := g.Uses(romwrite.Range{
		Start: 0x200,
		End:   0x208,
	})
	if len(roots) != 1 || roots[0].Address != 0x100 {
		t.Fatalf("table root: %+v", roots)
	}
}

// TestCandidatesKeepWordsThatOnlyLookLikePointers covers the second answer: the
// lone word resolving into the payload is reported as a candidate, never as a
// use, and a declared site is already counted as a use.
func TestCandidatesKeepWordsThatOnlyLookLikePointers(t *testing.T) {
	g, _ := graph()
	region := romwrite.Range{
		Start: 0x300,
		End:   0x320,
	}
	candidates := g.Candidates(region)
	if len(candidates) != 1 || candidates[0] != 0x180 {
		t.Fatalf("candidates: %v", candidates)
	}
	for _, use := range g.Uses(region) {
		if use.Address == 0x180 {
			t.Fatal("a candidate was reported as a use")
		}
	}
	// A region holding no pointer-shaped word has no candidates, and the payload
	// words themselves are not candidates for the payload.
	if got := g.Candidates(
		romwrite.Range{
			Start: 0x380,
			End:   0x390,
		},
	); len(
		got,
	) != 0 {
		t.Fatalf("unrelated region: %v", got)
	}
}

// TestProblemsReportWhatTheImageDoesNotSupport covers the declarations the image
// does not support: a word that is neither a pointer nor zero, a pointer reaching
// bytes no declared region covers, and a site beyond the image. Two declared
// regions sharing bytes is deliberately not a problem.
func TestProblemsReportWhatTheImageDoesNotSupport(t *testing.T) {
	data := image()
	// A word that is not a code pointer, one beyond the image, and one reaching
	// uncovered bytes.
	for i := range 4 {
		data[0x104+i] = 0xFF
	}
	// A pointer past the end of the image, and one inside it that reaches bytes
	// no declared region covers.
	data[0x108], data[0x109], data[0x10A], data[0x10B] = 0xFF, 0xFF, 0xFF, 0x09
	target := uint32(0x08000000 + 0x380) // #nosec G115 -- fixed literal target
	for i := range 4 {
		data[0x10C+i] = byte(target >> (i * 8) & 0xFF)
	}
	nodes := []references.Node{
		{
			Start: 0x200,
			End:   0x340,
			Owner: romwrite.Owner{
				Resource: "items",
			},
		},
	}
	sites := []references.Site{
		{
			Address: 0x100,
			Owner: romwrite.Owner{
				Resource: "items",
			},
			Pointer: true,
		},
		{
			Address: 0x104,
			Owner: romwrite.Owner{
				Resource: "items",
			},
			Pointer: true,
		},
		{
			Address: 0x108,
			Owner: romwrite.Owner{
				Resource: "items",
			},
			Pointer: true,
		},
		{
			Address: 0x10C,
			Owner: romwrite.Owner{
				Resource: "items",
			},
			Pointer: true,
		},
		{
			Address: 0x500,
			Owner: romwrite.Owner{
				Resource: "items",
			},
			Pointer: true,
		},
	}
	g := references.New(data, nodes, sites)
	kinds := make(map[references.ProblemKind]int)
	for _, problem := range g.Problems() {
		kinds[problem.Kind]++
		if problem.Kind == references.UnclaimedTarget &&
			problem.Target != 0x380 {
			t.Fatalf("unclaimed target: %+v", problem)
		}
	}
	want := map[references.ProblemKind]int{
		references.NotAPointer:      2,
		references.UnclaimedTarget:  1,
		references.SiteOutsideImage: 1,
	}
	for kind, count := range want {
		if kinds[kind] != count {
			t.Fatalf(
				"%s: %d, want %d (all: %v)",
				kind,
				kinds[kind],
				count,
				kinds,
			)
		}
	}
}

// TestNodeNamesWhatAPointerReaches covers the lookup a report uses to say where a
// pointer lands, including the case where nothing is declared there.
func TestNodeNamesWhatAPointerReaches(t *testing.T) {
	g, _ := graph()
	if node, ok := g.Node(0x300); !ok || node.Owner.Resource != "text" {
		t.Fatalf("node: %+v %v", node, ok)
	}
	if _, ok := g.Node(0x310); ok {
		t.Fatal("a region is named only by its start")
	}
}

// TestPointerOutsideTheImageIsNotAUse covers the boundary: a declared site whose
// word is not a code pointer names nothing, so no region lists it.
func TestPointerOutsideTheImageIsNotAUse(t *testing.T) {
	data := make([]byte, 0x100)
	if _, ok := gba.Pointer(data, 0); ok {
		t.Fatal("zero word resolved as a pointer")
	}
	g := references.New(data, nil, []references.Site{
		{
			Address: 0,
			Owner: romwrite.Owner{
				Resource: "items",
			},
			Pointer: true,
		},
	})
	if uses := g.Uses(romwrite.Range{
		Start: 0,
		End:   0x100,
	}); len(uses) != 0 {
		t.Fatalf("uses: %+v", uses)
	}
}

// TestUsesIncludeCodeReferences covers the second source of references: a
// PC-relative load names its payload without owning a position, so it appears in
// the reverse answer and carries the instruction that reads it.
func TestUsesIncludeCodeReferences(t *testing.T) {
	data := make([]byte, 0x400)
	// A literal pool word at 0x180 pointing at the payload, read by a load at
	// 0x100: the pool is ((0x100+4)&~3) + words*4.
	writePointer(data, 0x180, 0x300)
	instruction := uint16(
		0x4800,
	) | uint16(
		(0x180-0x104)/4,
	) // #nosec G115 -- immediate field
	data[0x100] = byte(instruction & 0xFF)
	data[0x101] = byte(instruction >> 8)
	graph := references.New(data, nil, nil, references.Reference{
		Address:  0x180,
		Consumer: 0x100,
	})
	uses := graph.Uses(romwrite.Range{
		Start: 0x300,
		End:   0x320,
	})
	if len(uses) != 1 {
		t.Fatalf("uses: %+v", uses)
	}
	if uses[0].Address != 0x180 || uses[0].Consumer != 0x100 ||
		uses[0].Target != 0x300 {
		t.Fatalf("use: %+v", uses[0])
	}
	// A reference is already evidence, so it is not offered as a candidate word.
	candidates := graph.Candidates(romwrite.Range{
		Start: 0x300,
		End:   0x320,
	})
	if len(candidates) != 0 {
		t.Fatalf("candidates: %v", candidates)
	}
}
