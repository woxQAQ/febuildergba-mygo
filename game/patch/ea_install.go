package patch

import (
	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/patch/ea"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// Prelude is what an EA payload needs from the ROM it installs on: the table
// addresses the pinned wrapper passed as macros, and the language whose event
// codes the payload writes. It is read from the snapshot being planned, because
// the tables move with edits.
type Prelude struct {
	Language ea.Language
	Defines  map[string]string
}

// freeAreaBase is where a payload that extends the image starts: the end of the
// file rounded up to the alignment the assembler asserts.
func freeAreaBase(size int) int {
	return (size + 3) &^ 3
}

// PlanEAInstall assembles the definition's payload and freezes the result as one
// plan. Bytes past the current end become an appended region; writes inside the
// image go through the same declaration review as every other install.
func (e *Editor) PlanEAInstall(
	d *Definition,
) (result *InstallPlan, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_patch_install",
			fault.Context{
				Path: d.Path,
			},
		)
	}()
	if d == nil || d.Install == nil || d.Install.Payload == "" {
		return nil, ErrInstall
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	prelude := Prelude{}
	if e.source.Prelude != nil {
		prelude = e.source.Prelude(image.Data)
	}
	origin := freeAreaBase(len(image.Data))
	program, err := ea.Assemble(
		e.catalog.FS,
		d.Dir,
		d.Install.Payload,
		ea.Options{
			Origin:   origin,
			FreeArea: origin,
			DataArea: origin,
			Defines:  prelude.Defines,
			Language: prelude.Language,
		},
	)
	if err != nil {
		return nil, err
	}
	if len(program.Writes) == 0 {
		return nil, fault.New(
			ErrInstall,
			"game.plan_patch_install",
			fault.Context{
				Path:  d.Path,
				Field: d.Install.Payload,
			},
			nil,
		)
	}
	owner := romwrite.Owner{
		Resource: "patch",
		ID:       -1,
	}
	recorder := &conflictRecorder{
		check: e.source.ProtectRange,
	}
	protection := romwrite.Protection{}
	if recorder.check != nil {
		protection.Range = recorder.protection
	}
	builder := romwrite.NewOverwritingBuilder(image.Data, protection)
	plan := &InstallPlan{
		definition: d.Path,
	}
	if program.Extent > len(image.Data) {
		// The payload owns the space it extends into; the appended run is the
		// zeros those bytes start as.
		if _, err := builder.Append(
			make([]byte, program.Extent-len(image.Data)),
		); err != nil {
			return nil, err
		}
	}
	for index, write := range program.Writes {
		recorder.operation = index
		move := InstallMove{
			Operation: index,
			Address:   write.Offset,
			After:     write.Data,
			Size:      len(write.Data),
		}
		if write.Offset >= len(image.Data) {
			move.Appended = true
		} else if gba.Within(image.Data, write.Offset, len(write.Data)) {
			move.Before = append(
				[]byte(nil),
				image.Data[write.Offset:write.Offset+len(write.Data)]...,
			)
		}
		if err := builder.Patch(owner, write.Offset, write.Data); err != nil {
			return nil, err
		}
		plan.moves = append(plan.moves, move)
	}
	plan.commit = edit.NewCommit(
		image.Stamp(),
		"patch.install",
		builder.Plan().Edit,
	)
	plan.conflicts = recorder.conflicts
	return plan, nil
}
