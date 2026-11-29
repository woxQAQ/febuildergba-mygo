package patch

import (
	"bytes"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// SwitchDraft edits one SWITCH patch's selected preset. It binds the
// definition, the document revision and the resolved preset writes.
type SwitchDraft struct {
	binding    edit.Stamp
	definition *Definition
	options    []switchOption
	selected   int
	original   int
}

// switchOption is one preset resolved against the current snapshot.
type switchOption struct {
	option Option
	writes []switchWrite
}

// switchWrite is one fixed write together with the bytes it would replace.
type switchWrite struct {
	address int
	preset  []byte
	current []byte
}

// NewSwitchDraft resolves a SWITCH definition's presets and marks the one the
// current bytes already hold. As in the legacy loader the last matching preset
// wins, and DETERMINATION_ADDRESS limits the comparison to one address.
func (e *Editor) NewSwitchDraft(
	d *Definition,
) (result *SwitchDraft, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.patch_switch_draft",
			fault.Context{
				Path: d.Path,
			},
		)
	}()
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	if d.Type != "SWITCH" || d.Install == nil || len(d.Install.Options) == 0 {
		return nil, ErrInstall
	}
	draft := &SwitchDraft{
		binding:    image.Stamp(),
		definition: d,
	}
	for _, option := range d.Install.Options {
		resolved := switchOption{
			option: option,
		}
		for _, preset := range option.Writes {
			payload, err := parseBytes(preset.Bytes)
			if err != nil {
				return nil, err
			}
			address, err := e.catalog.resolve(image.Data, d, preset.Address)
			if err != nil {
				return nil, err
			}
			if !gba.Within(image.Data, address, len(payload)) {
				return nil, fault.Wrap(
					ErrAddress,
					"game.patch_switch_target",
					fault.Context{
						Field: preset.Address,
					},
				)
			}
			resolved.writes = append(resolved.writes, switchWrite{
				address: address,
				preset:  payload,
				current: append(
					[]byte(nil),
					image.Data[address:address+len(payload)]...,
				),
			})
		}
		draft.options = append(draft.options, resolved)
	}
	determination := -1
	if d.Install.Determination != "" {
		address, err := e.catalog.resolve(
			image.Data,
			d,
			d.Install.Determination,
		)
		if err != nil {
			return nil, err
		}
		determination = address
	}
	for index, option := range draft.options {
		if option.holds(determination) {
			draft.selected = index
		}
	}
	draft.original = draft.selected
	return draft, nil
}

// holds reports whether the current bytes already equal the preset. A
// determination address limits the comparison to the writes there, and a preset
// with no write at that address never holds.
func (o switchOption) holds(determination int) bool {
	compared := 0
	for _, write := range o.writes {
		if determination >= 0 && write.address != determination {
			continue
		}
		if !bytes.Equal(write.current, write.preset) {
			return false
		}
		compared++
	}
	return compared > 0
}

func (d *SwitchDraft) Current(e *Editor) bool {
	return d != nil && d.binding.Current(e.context)
}

// Options returns the selectable presets in definition order. A preset that
// writes nothing stays listed because the legacy loader lists it too, though it
// cannot be installed.
func (d *SwitchDraft) Options() []Option {
	options := make([]Option, len(d.options))
	for index, option := range d.options {
		options[index] = option.option
	}
	return options
}

func (d *SwitchDraft) Selected() int {
	return d.selected
}

func (d *SwitchDraft) Modified() bool {
	return d.selected != d.original
}

func (d *SwitchDraft) Set(index int) error {
	if index < 0 || index >= len(d.options) {
		return edit.ErrValue
	}
	d.selected = index
	return nil
}

// PlanSwitchInstall freezes the selected preset's writes with range protection;
// targets overlapping confirmed resources are reported for review.
func (e *Editor) PlanSwitchInstall(
	d *SwitchDraft,
) (result *InstallPlan, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_patch_install",
			fault.Context{
				Path: d.definition.Path,
			},
		)
	}()
	if d == nil {
		return nil, rom.ErrStale
	}
	if err = d.binding.Check(e.context); err != nil {
		return nil, err
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	if !d.Modified() {
		return nil, edit.ErrValue
	}
	option := d.options[d.selected]
	if len(option.writes) == 0 {
		return nil, fault.New(
			ErrInstall,
			"game.plan_patch_install",
			fault.Context{
				Field: option.option.Keyword,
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
	builder := romwrite.NewBuilder(image.Data, protection)
	plan := &InstallPlan{
		definition: d.definition.Path,
	}
	for index, write := range option.writes {
		recorder.operation = index
		if err := builder.Patch(
			owner,
			write.address,
			write.preset,
		); err != nil {
			return nil, err
		}
		plan.moves = append(plan.moves, InstallMove{
			Operation: index,
			Address:   write.address,
			Before:    write.current,
			After:     write.preset,
			Size:      len(write.preset),
		})
	}
	plan.commit = edit.NewCommit(
		d.binding,
		"patch.install",
		builder.Plan().Edit,
	)
	plan.conflicts = recorder.conflicts
	return plan, nil
}
