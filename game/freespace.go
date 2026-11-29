package game

import (
	"fmt"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/references"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

const (
	// freeRangeMinimum is the shortest run worth offering as a target. It matches
	// the pinned free-space search constant, so a run this build offers is one the
	// pinned editor would also consider; below it a move gains nothing over
	// appending.
	freeRangeMinimum = 0x2000
	// freeRangeLimit bounds the list handed to an interface or a planner. The
	// largest runs are kept, because those fit the most payloads.
	freeRangeLimit = 64
)

var (
	// ErrFreeClaimed marks a region a declared resource covers.
	ErrFreeClaimed = fault.Code{
		ID:   "space.free_claimed",
		Kind: fault.Conflict,
	}
	// ErrFreeReferenced marks a region some word in the image resolves into.
	ErrFreeReferenced = fault.Code{
		ID:   "space.free_referenced",
		Kind: fault.Conflict,
	}
	// ErrFreeFill marks a region that is not a uniform run of zeroes or FF bytes.
	ErrFreeFill = fault.Code{
		ID:   "space.free_fill",
		Kind: fault.InvalidInput,
	}
	// ErrFreeBounds marks a region the image does not hold.
	ErrFreeBounds = fault.Code{
		ID:   "space.not_free",
		Kind: fault.InvalidInput,
	}
)

// FreeRanges lists the intervals this image proves unused, largest first, so a
// move can reuse old bytes instead of appending. The evidence is what the
// documents require: a uniform run of zeroes or FF bytes that no declared
// resource covers and that no word in the image resolves into. A run that only
// looks empty is not offered, because zeroes are meaningful inside data.
//
// The evidence is recomputed from the open document, so it never describes an
// older image; nothing is written beside the ROM.
func (s *Session) FreeRanges(data []byte) []romwrite.FreeRange {
	graph := s.ReferenceGraph(data)
	claims := romwrite.ClaimRanges(s.claims(data))
	var ranges []romwrite.FreeRange
	for _, run := range fillRuns(data) {
		region := romwrite.Range{
			Start: run.start,
			End:   run.start + run.length,
		}
		if err := s.freeEvidence(data, graph, claims, region); err != nil {
			continue
		}
		ranges = append(ranges, romwrite.FreeRange{
			Range: region,
			Source: fmt.Sprintf(
				"unclaimed %02X run, no word resolves into it",
				run.fill,
			),
		})
	}
	sortFreeRanges(ranges)
	if len(ranges) > freeRangeLimit {
		ranges = ranges[:freeRangeLimit]
	}
	return ranges
}

// ProveFree answers whether region may be reused, and why not when it may not.
// The distinct codes let the interface say which of the three conditions failed.
func (s *Session) ProveFree(
	data []byte,
	region romwrite.Range,
) (romwrite.FreeRange, error) {
	if region.Start < 0 || region.End <= region.Start ||
		region.End > len(data) {
		return romwrite.FreeRange{}, fault.New(
			ErrFreeBounds,
			"game.prove_free",
			fault.Context{},
			nil,
		)
	}
	fill, _ := uniformFill(data[region.Start:region.End])
	graph := s.ReferenceGraph(data)
	claims := romwrite.ClaimRanges(s.claims(data))
	if err := s.freeEvidence(data, graph, claims, region); err != nil {
		return romwrite.FreeRange{}, err
	}
	return romwrite.FreeRange{
		Range: region,
		Source: fmt.Sprintf(
			"unclaimed %02X run, no word resolves into it",
			fill,
		),
	}, nil
}

// freeEvidence applies the three conditions a reusable interval has to meet: one
// uniform fill, no declared resource, and no word resolving into it.
func (s *Session) freeEvidence(
	data []byte,
	graph *references.Graph,
	claims []romwrite.Range,
	region romwrite.Range,
) error {
	if _, uniform := uniformFill(data[region.Start:region.End]); !uniform {
		return fault.New(ErrFreeFill, "game.prove_free", fault.Context{}, nil)
	}
	for _, claim := range claims {
		if claim.Start < region.End && region.Start < claim.End {
			return fault.New(
				ErrFreeClaimed,
				"game.prove_free",
				fault.Context{
					Range: &fault.Range{
						Offset: claim.Start,
						Length: claim.End - claim.Start,
						Size:   len(data),
					},
				},
				nil,
			)
		}
	}
	if graph.Reaches(region) {
		return fault.New(
			ErrFreeReferenced,
			"game.prove_free",
			fault.Context{},
			nil,
		)
	}
	return nil
}

// fillRun is one maximal uniform run of pixels the scan found.
type fillRun struct {
	start  int
	length int
	fill   byte
}

// fillRuns finds the maximal uniform runs of zeroes or FF bytes, which are the
// only fills that mean "no content" in this format.
func fillRuns(data []byte) []fillRun {
	var runs []fillRun
	for at := 0; at < len(data); {
		fill := data[at]
		if fill != 0x00 && fill != 0xFF {
			at++
			continue
		}
		end := at + 1
		for end < len(data) && data[end] == fill {
			end++
		}
		if end-at >= freeRangeMinimum {
			runs = append(
				runs,
				fillRun{
					start:  at,
					length: end - at,
					fill:   fill,
				},
			)
		}
		at = end
	}
	return runs
}

// uniformFill reports the fill byte of a region and whether it is one run.
func uniformFill(region []byte) (byte, bool) {
	if len(region) == 0 {
		return 0, false
	}
	fill := region[0]
	if fill != 0x00 && fill != 0xFF {
		return fill, false
	}
	for _, b := range region[1:] {
		if b != fill {
			return fill, false
		}
	}
	return fill, true
}

// sortFreeRanges orders by length, then address, so the first entry fits the
// largest payload and ties break towards the earlier address.
func sortFreeRanges(ranges []romwrite.FreeRange) {
	slices.SortFunc(ranges, func(a, b romwrite.FreeRange) int {
		aLen, bLen := a.End-a.Start, b.End-b.Start
		if aLen != bLen {
			return bLen - aLen
		}
		return a.Start - b.Start
	})
}
