package patch

import (
	"bytes"
	"errors"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// PlanBinInstall freezes the definition's writes, clears, copies, hooks, table
// growth and text writes. Fixed targets keep in-place protection; `$FREEAREA`
// payloads are appended to the ROM end at four-byte alignment. A hook may only
// target a payload written earlier in the same definition or an address
// literal.
func (e *Editor) PlanBinInstall(
	d *Definition,
) (result *InstallPlan, err error) {
	if d == nil {
		return nil, rom.ErrStale
	}
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_patch_install",
			fault.Context{
				Path: d.Path,
			},
		)
	}()
	operations, err := parseBinOperations(d)
	if err != nil {
		return nil, err
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	conflicts := &conflictRecorder{
		check: e.source.ProtectRange,
	}
	protection := romwrite.Protection{}
	if conflicts.check != nil {
		protection.Range = conflicts.protection
	}
	state := &binPlan{
		editor: e,
		// The legacy installer mutates the ROM in order, so a later operation
		// replaces the bytes an earlier one planned.
		builder:   romwrite.NewOverwritingBuilder(image.Data, protection),
		conflicts: conflicts,
		owner: romwrite.Owner{
			Resource: "patch",
			ID:       -1,
		},
		definition: d,
		texts:      e.texts,
		working:    bytes.Clone(image.Data),
		written:    make(map[string]int),
	}
	plan := &InstallPlan{
		definition: d.Path,
	}
	for index, operation := range operations {
		state.conflicts.operation = index
		var moves []InstallMove
		switch operation.kind {
		case operationWrite:
			payload, err := e.catalog.readPayload(d, operation.payload)
			if err != nil {
				return nil, err
			}
			moves, err = state.write(operation, payload)
			if err != nil {
				return nil, err
			}
		case operationJump:
			moves, err = state.jump(operation)
			if err != nil {
				return nil, err
			}
		case operationClear:
			moves, err = state.clear(operation)
			if err != nil {
				return nil, err
			}
		case operationCopy:
			moves, err = state.copy(operation)
			if err != nil {
				return nil, err
			}
		case operationExtends:
			moves, err = state.extendTable(operation)
			if err != nil {
				return nil, err
			}
		case operationText:
			moves, err = state.writeText(operation)
			if err != nil {
				return nil, err
			}
		case operationSlide:
			moves, err = state.slide(operation)
			if err != nil {
				return nil, err
			}
		case operationRestore:
			moves, err = state.restore(operation)
			if err != nil {
				return nil, err
			}
		}
		for at := range moves {
			moves[at].Operation = index
		}
		plan.moves = append(plan.moves, moves...)
	}
	plan.commit = edit.NewCommit(
		image.Stamp(),
		"patch.install",
		state.builder.Plan().Edit,
	)
	plan.conflicts = state.conflicts.conflicts
	return plan, nil
}

func (s *binPlan) write(
	operation binOperation,
	payload []byte,
) ([]InstallMove, error) {
	address, appended, content, before, err := s.writePayload(
		operation,
		payload,
	)
	if err != nil {
		return nil, err
	}
	if _, seen := s.written[operation.payload]; !seen {
		s.written[operation.payload] = address
	}
	return []InstallMove{
		{
			Address:  address,
			Before:   before,
			After:    content,
			Size:     len(content),
			Appended: appended,
		},
	}, nil
}

func (s *binPlan) writePayload(
	operation binOperation,
	payload []byte,
) (address int, appended bool, content, before []byte, err error) {
	if operation.target == "$FREEAREA" {
		if operation.hasRelocation {
			address, err = s.builder.AppendEncoded(
				func(destination int) ([]byte, error) {
					content = relocateLDR(
						payload,
						destination,
						operation.relocationBase,
					)
					return content, nil
				},
			)
		} else {
			address, err = s.builder.Append(payload)
			content = payload
		}
		if err != nil {
			return 0, false, nil, nil, err
		}
		s.working = grow(s.working, address+len(content))
		copy(s.working[address:], content)
		return address, true, content, nil, nil
	}
	address, err = s.editor.catalog.resolve(
		s.working,
		s.definition,
		operation.target,
	)
	if err != nil {
		return 0, false, nil, nil, s.editor.targetError(
			s.definition,
			operation.target,
			err,
		)
	}
	content = payload
	if operation.hasRelocation {
		content = relocateLDR(
			payload,
			address,
			operation.relocationBase,
		)
	}
	if !gba.Within(s.working, address, len(content)) {
		return 0, false, nil, nil, s.editor.rangeError(
			s.definition,
			operation.target,
			address,
			len(content),
			len(s.working),
		)
	}
	before = append(
		[]byte(nil),
		s.working[address:address+len(content)]...,
	)
	if err := s.builder.Patch(s.owner, address, content); err != nil {
		return 0, false, nil, nil, err
	}
	copy(s.working[address:], content)
	return address, false, content, before, nil
}

func (s *binPlan) clear(operation binOperation) ([]InstallMove, error) {
	address, err := s.editor.catalog.resolve(
		s.working,
		s.definition,
		operation.target,
	)
	if err != nil {
		return nil, s.editor.targetError(
			s.definition,
			operation.target,
			err,
		)
	}
	if operation.size <= 0 ||
		!gba.Within(s.working, address, operation.size) {
		return nil, s.editor.rangeError(
			s.definition,
			operation.target,
			address,
			operation.size,
			len(s.working),
		)
	}
	zeros := make([]byte, operation.size)
	before := append(
		[]byte(nil),
		s.working[address:address+operation.size]...,
	)
	if err := s.builder.Patch(s.owner, address, zeros); err != nil {
		return nil, err
	}
	copy(s.working[address:], zeros)
	return []InstallMove{
		{
			Address: address,
			Before:  before,
			After:   zeros,
			Size:    len(zeros),
		},
	}, nil
}

// copy reads the declared source bytes and writes them at the target, padding
// to the destination size with zeroes or truncating.
func (s *binPlan) copy(operation binOperation) ([]InstallMove, error) {
	target, err := s.editor.catalog.resolve(
		s.working,
		s.definition,
		operation.target,
	)
	if err != nil {
		return nil, s.editor.targetError(
			s.definition,
			operation.target,
			err,
		)
	}
	source, err := s.editor.catalog.resolve(
		s.working,
		s.definition,
		operation.source,
	)
	if err != nil {
		return nil, s.editor.targetError(
			s.definition,
			operation.source,
			err,
		)
	}
	if operation.size <= 0 ||
		!gba.Within(s.working, source, operation.size) {
		return nil, s.editor.rangeError(
			s.definition,
			operation.source,
			source,
			operation.size,
			len(s.working),
		)
	}
	if operation.destSize <= 0 ||
		!gba.Within(s.working, target, operation.destSize) {
		return nil, s.editor.rangeError(
			s.definition,
			operation.target,
			target,
			operation.destSize,
			len(s.working),
		)
	}
	payload := make([]byte, operation.destSize)
	copy(payload, s.working[source:source+operation.size])
	before := append(
		[]byte(nil),
		s.working[target:target+operation.destSize]...,
	)
	if err := s.builder.Patch(s.owner, target, payload); err != nil {
		return nil, err
	}
	copy(s.working[target:], payload)
	return []InstallMove{
		{
			Address: target,
			Before:  before,
			After:   payload,
			Size:    len(payload),
		},
	}, nil
}

// slide rotates the region between the source and the target so the source block
// lands where the target starts. Only bytes inside that region change, so a slide
// never depends on anything outside it.
func (s *binPlan) slide(operation binOperation) ([]InstallMove, error) {
	source, err := s.editor.catalog.resolve(
		s.working,
		s.definition,
		operation.source,
	)
	if err != nil {
		return nil, s.editor.targetError(s.definition, operation.source, err)
	}
	target, err := s.editor.catalog.resolve(
		s.working,
		s.definition,
		operation.target,
	)
	if err != nil {
		return nil, s.editor.targetError(s.definition, operation.target, err)
	}
	if source > target {
		source, target = target, source
	}
	region := target - source
	if region <= 0 || operation.size > region {
		return nil, fault.New(ErrInstall, "game.patch_slide", fault.Context{
			Path:  s.definition.Path,
			Field: operation.target,
			Range: &fault.Range{
				Offset: source,
				Length: region,
				Size:   len(s.working),
			},
		}, nil)
	}
	if target+operation.size > len(s.working) {
		return nil, s.editor.rangeError(
			s.definition,
			operation.target,
			source,
			region,
			len(s.working),
		)
	}
	before := append([]byte(nil), s.working[source:target]...)
	shifted := append(
		append([]byte(nil), s.working[source+operation.size:target]...),
		s.working[source:source+operation.size]...,
	)
	if err := s.builder.Patch(s.owner, source, shifted); err != nil {
		return nil, err
	}
	copy(s.working[source:], shifted)
	return []InstallMove{
		{
			Address: source,
			Before:  before,
			After:   shifted,
			Size:    len(shifted),
		},
	}, nil
}

// restore copies the bytes the unmodified image holds at an address, which is how
// the pinned uninstaller undoes an install. Without a reference image there is
// nothing to copy, so the operation is refused rather than approximated.
func (s *binPlan) restore(operation binOperation) ([]InstallMove, error) {
	original, ok := s.editor.original()
	if !ok {
		return nil, fault.New(ErrUninstall, "game.patch_restore", fault.Context{
			Path:  s.definition.Path,
			Field: operation.target,
		}, nil)
	}
	target, err := s.editor.catalog.resolve(
		s.working,
		s.definition,
		operation.target,
	)
	if err != nil {
		return nil, s.editor.targetError(s.definition, operation.target, err)
	}
	if !gba.Within(s.working, target, operation.size) ||
		!gba.Within(original, target, operation.size) {
		return nil, s.editor.rangeError(
			s.definition,
			operation.target,
			target,
			operation.size,
			len(s.working),
		)
	}
	content := append([]byte(nil), original[target:target+operation.size]...)
	before := append([]byte(nil), s.working[target:target+operation.size]...)
	if err := s.builder.Patch(s.owner, target, content); err != nil {
		return nil, err
	}
	copy(s.working[target:], content)
	return []InstallMove{
		{
			Address: target,
			Before:  before,
			After:   content,
			Size:    len(content),
		},
	}, nil
}

func (s *binPlan) jump(operation binOperation) ([]InstallMove, error) {
	injection, err := s.editor.catalog.resolve(
		s.working,
		s.definition,
		operation.target,
	)
	if err != nil {
		return nil, s.editor.targetError(
			s.definition,
			operation.target,
			err,
		)
	}
	if injection%2 != 0 || !gba.Within(s.working, injection, 2) {
		return nil, fault.New(
			ErrInstall,
			"game.patch_jump_target",
			fault.Context{
				Path:  s.definition.Path,
				Field: operation.target,
				Range: &fault.Range{
					Offset: injection,
					Length: 2,
					Size:   len(s.working),
				},
			},
			nil,
		)
	}
	target, err := jumpTarget(
		operation.payload,
		operation.jump.offset,
		s.written,
	)
	if err != nil {
		return nil, fault.New(
			ErrInstall,
			"game.patch_jump_target",
			fault.Context{
				Path:  s.definition.Path,
				Field: operation.payload,
			},
			err,
		)
	}
	hook, err := jumpBytes(injection, target, operation.jump)
	if err != nil {
		return nil, fault.New(
			ErrInstall,
			"game.patch_jump_target",
			fault.Context{
				Path:  s.definition.Path,
				Field: operation.target,
				Range: &fault.Range{
					Offset: injection,
					Length: len(hook),
					Size:   len(s.working),
				},
			},
			err,
		)
	}
	if !gba.Within(s.working, injection, len(hook)) {
		return nil, fault.New(
			ErrInstall,
			"game.patch_jump_target",
			fault.Context{
				Path:  s.definition.Path,
				Field: operation.target,
				Range: &fault.Range{
					Offset: injection,
					Length: len(hook),
					Size:   len(s.working),
				},
			},
			nil,
		)
	}
	before := append(
		[]byte(nil),
		s.working[injection:injection+len(hook)]...,
	)
	if err := s.builder.Patch(s.owner, injection, hook); err != nil {
		return nil, err
	}
	copy(s.working[injection:], hook)
	return []InstallMove{
		{
			Address: injection,
			Before:  before,
			After:   hook,
			Size:    len(hook),
		},
	}, nil
}

func (e *Editor) targetError(
	d *Definition,
	field string,
	err error,
) error {
	code := fault.CodeOf(err)
	if errors.Is(err, ErrAddress) {
		code = ErrUnsupportedInstall
	}
	return fault.New(
		code,
		"game.patch_bin_target",
		fault.Context{
			Path:  d.Path,
			Field: field,
		},
		err,
	)
}

func (e *Editor) rangeError(
	d *Definition,
	field string,
	address, length, dataSize int,
) error {
	return fault.New(
		ErrInstall,
		"game.patch_bin_target",
		fault.Context{
			Path:  d.Path,
			Field: field,
			Range: &fault.Range{
				Offset: address,
				Length: length,
				Size:   dataSize,
			},
		},
		nil,
	)
}

// grow extends the working copy to size, filling the gap like a document
// resize. Earlier appended ranges are already covered.
func grow(data []byte, size int) []byte {
	if size <= len(data) {
		return data
	}
	return append(data, bytes.Repeat(
		[]byte{
			0xFF,
		},
		size-len(data),
	)...)
}
