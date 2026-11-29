// Package references answers which confirmed places in an image name a byte
// region, and whether anything else could. It resolves the code pointers callers
// declare and compares them with the regions those callers own; what a resource
// means, and what a report says, stay with the owning domain and the interface.
//
// Two answers are kept apart on purpose. A use is a declared place whose word
// resolves into the region: a record field, a table root or a script argument the
// owning domain already understands. A candidate is any other 4-byte word that
// happens to resolve there. A use can be navigated to; a candidate is only
// evidence that bytes must not be reused, and the documents require reuse to rest
// on more than a pointer-shaped word.
package references

import (
	"slices"
	"sort"

	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// Node is a confirmed byte region a place can name.
type Node struct {
	romwrite.Range

	// Owner is the resource that declares the region, as the claim spells it.
	Owner romwrite.Owner
}

// Site is one place that names bytes. A pointer site holds a 4-byte code pointer,
// which New resolves against the image; a site whose word is not a code pointer
// names nothing.
type Site struct {
	// Address is the site's offset in the image.
	Address int
	// Owner is the resource that declares the site. Host is the record holding
	// it, and is zero for a site that stands on its own.
	Owner romwrite.Owner
	Host  romwrite.Owner
	// Field names the part of the owner the site sits in, empty when the whole
	// resource is the site.
	Field string
	// Pointer marks the site as a 4-byte code pointer.
	Pointer bool
}

// Reference is a place that names bytes without owning them. A code literal that
// loads a pointer has no writable position and belongs to no resource, so it can
// be reported but never claimed.
type Reference struct {
	// Address is the word that holds the pointer: the literal pool. Consumer is
	// the instruction that reads it, zero outside code.
	Address  int
	Consumer int
}

// Use is a place that names bytes inside a queried region.
type Use struct {
	Site

	// Target is the offset the place resolves to, and Consumer the instruction
	// that reads it when the place is a code literal.
	Target   int
	Consumer int
}

// ProblemKind groups the inconsistencies a graph can report.
type ProblemKind string

const (
	// NotAPointer marks a declared pointer site whose word is neither a code
	// pointer nor zero, so the declaration and the image disagree.
	NotAPointer ProblemKind = "not_a_pointer"
	// UnsetSite marks a declared pointer site holding zero. A cleared pointer is
	// how the pinned editor records "not installed", so this is reported rather
	// than treated as damage.
	UnsetSite ProblemKind = "unset_site"
	// UnclaimedTarget marks a pointer site that reaches bytes no declared region
	// covers, so the referent's extent is unknown.
	UnclaimedTarget ProblemKind = "unclaimed_target"
	// SiteOutsideImage marks a declared site the image does not hold.
	SiteOutsideImage ProblemKind = "site_outside_image"
)

// Problem is one inconsistency between the declared places and the image.
type Problem struct {
	Kind ProblemKind
	// Site is the place the problem concerns, zero for a reference or region
	// problem.
	Site Site
	// Range is the declared region the problem concerns.
	Range romwrite.Range
	// Target is the offset a pointer resolves to, zero for a region problem.
	Target int
}

// Graph is one image's declared places and their resolved targets.
type Graph struct {
	data    []byte
	nodes   []Node
	sites   []Site
	targets []int
	refs    []Reference
	// refTargets is parallel to refs, holding -1 for a word that names nothing.
	refTargets []int
	// byStart maps a region's first offset to its node index.
	byStart map[int]int
	// targetsIndex caches Targets, which walks the image once.
	targetsIndex []int
}

// New resolves the declared sites against the image. A site whose word is not a
// code pointer keeps target -1, so it is declared but names nothing; callers that
// need the distinction read [Problem].
func New(data []byte, nodes []Node, sites []Site, refs ...Reference) *Graph {
	sorted := slices.Clone(nodes)
	slices.SortFunc(sorted, func(a, b Node) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		return a.End - b.End
	})
	g := &Graph{
		data:       data,
		nodes:      sorted,
		sites:      slices.Clone(sites),
		targets:    make([]int, len(sites)),
		refs:       slices.Clone(refs),
		refTargets: make([]int, len(refs)),
		byStart:    make(map[int]int, len(nodes)),
	}
	for index, node := range g.nodes {
		if _, seen := g.byStart[node.Start]; !seen {
			g.byStart[node.Start] = index
		}
	}
	for index, site := range g.sites {
		g.targets[index] = -1
		if !site.Pointer {
			continue
		}
		if target, ok := gba.Pointer(data, site.Address); ok {
			g.targets[index] = target
		}
	}
	for index, ref := range g.refs {
		g.refTargets[index] = -1
		if target, ok := gba.Pointer(data, ref.Address); ok {
			g.refTargets[index] = target
		}
	}
	return g
}

// Report is everything the graph can say about one region: the declared regions
// that share bytes with it, the places that name bytes inside it, and the words
// that only look like they do.
type Report struct {
	Region     romwrite.Range
	Covered    []Node
	Uses       []Use
	Candidates []int
}

// Report answers a single region. The three lists stay separate because they
// carry different authority: a covered region is a confirmed resource, a use is a
// declared reference, and a candidate is unconfirmed evidence.
func (g *Graph) Report(region romwrite.Range) Report {
	report := Report{
		Region:     region,
		Uses:       g.Uses(region),
		Candidates: g.Candidates(region),
	}
	for _, node := range g.nodes {
		if node.Start < region.End && region.Start < node.End {
			report.Covered = append(report.Covered, node)
		}
	}
	return report
}

// Targets returns every offset a 4-aligned word in the image resolves to, in
// ascending order, including the declared sites. This is the conservative side of
// the graph: the set mixes real references with data that only looks like a
// pointer, which is what reuse has to respect.
func (g *Graph) Targets() []int {
	if g.targetsIndex != nil {
		return g.targetsIndex
	}
	seen := make(map[int]bool)
	for at := 0; at+4 <= len(g.data); at += 4 {
		if target, ok := gba.Pointer(g.data, at); ok {
			seen[target] = true
		}
	}
	targets := make([]int, 0, len(seen))
	for target := range seen {
		targets = append(targets, target)
	}
	slices.Sort(targets)
	g.targetsIndex = targets
	return targets
}

// Reaches reports whether a word in the image resolves into region.
func (g *Graph) Reaches(region romwrite.Range) bool {
	targets := g.Targets()
	at := sort.SearchInts(targets, region.Start)
	return at < len(targets) && targets[at] < region.End
}

// Covers reports whether a declared region holds offset. A script operand names a
// payload's start, but a resource may also be named from inside, so a report asks
// about coverage rather than only about node starts.
func (g *Graph) Covers(offset int) bool {
	return g.covered(offset)
}

// Node returns the declared region starting at target.
func (g *Graph) Node(target int) (Node, bool) {
	index, ok := g.byStart[target]
	if !ok {
		return Node{}, false
	}
	return g.nodes[index], true
}

// Uses lists the declared places that name bytes inside region, ordered by site
// address. Two declarations of one site collapse, because a report shows the
// place once.
func (g *Graph) Uses(region romwrite.Range) []Use {
	var uses []Use
	seen := make(map[Site]bool)
	for index, site := range g.sites {
		target := g.targets[index]
		if target < 0 || target < region.Start || target >= region.End {
			continue
		}
		if seen[site] {
			continue
		}
		seen[site] = true
		uses = append(uses, Use{
			Site:   site,
			Target: target,
		})
	}
	for index, ref := range g.refs {
		target := g.refTargets[index]
		if target < 0 || target < region.Start || target >= region.End {
			continue
		}
		uses = append(uses, Use{
			Address:  ref.Address,
			Target:   target,
			Consumer: ref.Consumer,
		})
	}
	slices.SortFunc(uses, func(a, b Use) int {
		if a.Address != b.Address {
			return a.Address - b.Address
		}
		return a.Target - b.Target
	})
	return uses
}

// Candidates lists 4-aligned words outside the declared sites that resolve into
// region. They are not uses: the word may be data that only looks like a
// pointer, which is why reuse needs evidence beyond this list.
func (g *Graph) Candidates(region romwrite.Range) []int {
	declared := make(map[int]bool, len(g.sites)+len(g.refs))
	for _, site := range g.sites {
		declared[site.Address] = true
	}
	for _, ref := range g.refs {
		declared[ref.Address] = true
	}
	var found []int
	for at := 0; at+4 <= len(g.data); at += 4 {
		if declared[at] {
			continue
		}
		target, ok := gba.Pointer(g.data, at)
		if !ok || target < region.Start || target >= region.End {
			continue
		}
		found = append(found, at)
	}
	return found
}

// Problems reports the declarations the image does not support. Declared regions
// overlapping each other is not among them: a payload, the rows inside it and a
// shared asset are all legitimately covered more than once, so overlap alone says
// nothing.
func (g *Graph) Problems() []Problem {
	var problems []Problem
	for index, site := range g.sites {
		if !gba.Within(g.data, site.Address, 4) {
			problems = append(problems, Problem{
				Kind: SiteOutsideImage,
				Site: site,
				Range: romwrite.Range{
					Start: site.Address,
					End:   site.Address + 4,
				},
			})
			continue
		}
		if !site.Pointer {
			continue
		}
		if gba.Uint32(g.data, site.Address) == 0 {
			problems = append(problems, Problem{
				Kind: UnsetSite,
				Site: site,
			})
			continue
		}
		target := g.targets[index]
		if target < 0 {
			problems = append(problems, Problem{
				Kind: NotAPointer,
				Site: site,
			})
			continue
		}
		if !g.covered(target) {
			problems = append(
				problems,
				Problem{
					Kind:   UnclaimedTarget,
					Site:   site,
					Target: target,
				},
			)
		}
	}
	return problems
}

// covered reports whether a declared region holds offset.
func (g *Graph) covered(offset int) bool {
	for _, node := range g.nodes {
		if node.Start <= offset && offset < node.End {
			return true
		}
	}
	return false
}
