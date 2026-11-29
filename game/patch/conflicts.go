package patch

import (
	"errors"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// ErrConflictsPending marks a plan whose writes replace bytes another resource
// claims and that the caller has not authorized.
var ErrConflictsPending = fault.Code{
	ID:   "game.patch_conflicts_pending",
	Kind: fault.Conflict,
}

// Conflict is one planned write that replaces bytes a confirmed resource claims.
// Definitions replace such resources on purpose, for example by installing their
// own text entries or terrain table, so planning reports the overlap instead of
// stopping. Applying the plan requires an explicit authorization.
type Conflict struct {
	// Operation indexes the installer step, or the address for a value draft.
	Operation int
	// Resource names the claim the write replaces; it stays empty when the
	// protection callback reports a conflict without claim details.
	Resource string
	Range    romwrite.Range
}

// conflictRecorder collects confirmed-resource overlaps for one planning pass.
// Bounds, layout and unknown writes keep failing: only a claim conflict is
// reported instead of returned.
type conflictRecorder struct {
	check     func([]byte, romwrite.Owner, romwrite.Range) error
	operation int
	conflicts []Conflict
}

// protection reports a claim conflict and lets the write through, so one pass
// yields both the planned bytes and the resources they replace.
func (r *conflictRecorder) protection(
	data []byte,
	owner romwrite.Owner,
	region romwrite.Range,
) error {
	if r.check == nil {
		return nil
	}
	err := r.check(data, owner, region)
	if err == nil {
		return nil
	}
	conflict, claimed := claimedRegion(err, region)
	if !claimed {
		return err
	}
	conflict.Operation = r.operation
	if !r.recorded(conflict) {
		r.conflicts = append(r.conflicts, conflict)
	}
	return nil
}

func (r *conflictRecorder) recorded(conflict Conflict) bool {
	return slices.Contains(r.conflicts, conflict)
}

// claimedRegion extracts the claim a protection failure reports. A callback that
// returns a bare code keeps the write's own range, and the resource stays empty.
func claimedRegion(
	err error,
	region romwrite.Range,
) (Conflict, bool) {
	if !errors.Is(err, romwrite.ErrClaim) {
		return Conflict{}, false
	}
	for probe := err; probe != nil; probe = errors.Unwrap(probe) {
		var frame *fault.Error
		if !errors.As(probe, &frame) || frame.Code != romwrite.ErrClaim {
			continue
		}
		claimed := Conflict{
			Resource: frame.Context.Resource,
			Range:    region,
		}
		if reported := frame.Context.Range; reported != nil {
			claimed.Range = romwrite.Range{
				Start: reported.Offset,
				End:   reported.Offset + reported.Length,
			}
		}
		return claimed, true
	}
	return Conflict{
		Range: region,
	}, true
}
