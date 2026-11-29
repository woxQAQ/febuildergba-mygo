package patch

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// installRecords bounds how many applied installs the editor remembers. Reverting
// is only offered for settings this build applied itself, because the pinned
// uninstaller needs an unmodified ROM and this build does not ask for one.
const installRecords = 32

// InstallRecord is one applied install: the definition it came from and the bytes
// each of its writes replaced. It is what a revert needs, and it is kept in
// memory with the session rather than written beside the ROM.
type InstallRecord struct {
	// Definition is the path of the definition that was installed.
	Definition string
	// Moves holds the applied writes in planning order, with their prior bytes.
	Moves []InstallMove
	// Size is the file length before the install.
	Size int
}

// InstallRecords returns the installs this session applied, newest last.
func (e *Editor) InstallRecords() []InstallRecord {
	return slices.Clone(e.records)
}

// Records returns the remembered installs of one definition, newest first.
func (e *Editor) Records(d *Definition) []InstallRecord {
	var found []InstallRecord
	for _, v := range slices.Backward(e.records) {
		if d != nil && v.Definition == d.Path {
			found = append(found, v)
		}
	}
	return found
}

// remember appends one applied install, dropping the oldest when the record is
// full.
func (e *Editor) remember(
	path string,
	plan *InstallPlan,
	size int,
) InstallRecord {
	record := InstallRecord{
		Moves:      plan.moves,
		Size:       size,
		Definition: path,
	}
	e.records = append(e.records, record)
	if len(e.records) > installRecords {
		e.records = e.records[len(e.records)-installRecords:]
	}
	return record
}

// original returns the unmodified image the session supplied, when it did.
func (e *Editor) original() ([]byte, bool) {
	if e.source.Original == nil {
		return nil, false
	}
	return e.source.Original()
}

// ErrUninstall marks a revert that cannot be planned against the current bytes.
var ErrUninstall = fault.Code{
	ID:   "game.patch_uninstall_unavailable",
	Kind: fault.Unsupported,
}

// PlanUninstall freezes the opposite of one recorded install: every byte the
// install replaced is written back. Bytes the install appended past the end of the
// image cannot be removed, so they stay where they are and no pointer to them
// remains. Writes that replace confirmed resources are reported as conflicts, so a
// revert of a patch that took over declared data needs the same confirmation the
// install did.
func (e *Editor) PlanUninstall(
	record InstallRecord,
) (result *InstallPlan, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_patch_uninstall",
			fault.Context{
				Path: record.Definition,
			},
		)
	}()
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	if len(record.Moves) == 0 {
		return nil, ErrUninstall
	}
	recorder := &conflictRecorder{
		check: e.source.ProtectRange,
	}
	protection := romwrite.Protection{}
	if recorder.check != nil {
		protection.Range = recorder.protection
	}
	// The install applied its writes in order, so the revert applies them in
	// reverse: the earliest write is the one whose bytes belong to the input.
	builder := romwrite.NewOverwritingBuilder(image.Data, protection)
	owner := romwrite.Owner{
		Resource: "patch",
		ID:       -1,
	}
	plan := &InstallPlan{}
	for index, move := range slices.Backward(record.Moves) {

		if move.Appended || len(move.Before) == 0 {
			// Appended bytes have no earlier content to restore.
			continue
		}
		if !gba.Within(image.Data, move.Address, len(move.Before)) {
			return nil, fault.New(
				ErrUninstall,
				"game.plan_patch_uninstall",
				fault.Context{
					Path: record.Definition,
					Range: &fault.Range{
						Offset: move.Address,
						Length: len(move.Before),
						Size:   len(image.Data),
					},
				},
				nil,
			)
		}
		recorder.operation = index
		if err := builder.Patch(owner, move.Address, move.Before); err != nil {
			return nil, err
		}
		plan.moves = append(plan.moves, InstallMove{
			Operation: index,
			Address:   move.Address,
			Before: slices.Clone(
				image.Data[move.Address : move.Address+len(move.Before)],
			),
			After: slices.Clone(move.Before),
			Size:  len(move.Before),
		})
	}
	if len(plan.moves) == 0 {
		return nil, ErrUninstall
	}
	plan.commit = edit.NewCommit(
		image.Stamp(),
		"patch.uninstall",
		builder.Plan().Edit,
	)
	plan.conflicts = recorder.conflicts
	return plan, nil
}
