package patch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"strconv"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

const (
	operationWrite   = "write"
	operationJump    = "jump"
	operationClear   = "clear"
	operationCopy    = "copy"
	operationExtends = "extends"
	operationText    = "text"
	operationSlide   = "slide"
	operationRestore = "uninstall"
)

const (
	jumpRegister = iota
	jumpNone
	jumpBranch
	jumpBranchLink
)

// jumpSpec is the decoded `JUMP` suffix: a register hook, a literal pointer,
// or an explicit Thumb branch.
type jumpSpec struct {
	mode   int
	reg    int
	offset int
}

// binOperation is one supported installer step. Writes keep the legacy target
// expression and payload name; jumps keep the injection site, the referenced
// payload or literal, and the hook form; clears and copies keep the legacy
// sizes and optional source expression; table growth keeps the declared count
// and table name, and text writes keep the text ID and payload name.
type binOperation struct {
	kind           string
	target         string
	payload        string
	source         string
	size           int
	destSize       int
	relocationBase int
	hasRelocation  bool
	jump           jumpSpec
}

// parseBinOperations accepts definitions whose operations are BIN/BINF/BINP/
// BINAP writes, JUMP hooks, CLEAR, COPY, EXTENDS table growth or TEXT/TEXTADV
// writes. Structure, image and assembler keywords stay unsupported.
func parseBinOperations(d *Definition) ([]binOperation, error) {
	if d.Type != "BIN" || d.Install == nil ||
		len(d.Install.Operations) == 0 {
		return nil, ErrInstall
	}
	operations := make([]binOperation, 0, len(d.Install.Operations))
	for _, raw := range d.Install.Operations {
		key := strings.TrimSpace(raw.Key)
		parts := strings.Split(key, ":")
		if len(parts) < 2 {
			return nil, installDefinitionError(d, key, ErrInstall, nil)
		}
		var err error
		switch parts[0] {
		case "BIN", "BINF", "BINP", "BINAP":
			operation, parseErr := parseWriteOperation(d, key, parts, raw.Value)
			err = parseErr
			if err == nil {
				operations = append(operations, operation)
			}
		case "JUMP":
			operation, parseErr := parseJumpOperation(d, key, parts, raw.Value)
			err = parseErr
			if err == nil {
				operations = append(operations, operation)
			}
		case "CLEAR":
			operation, parseErr := parseClearOperation(d, key, parts)
			err = parseErr
			if err == nil {
				operations = append(operations, operation)
			}
		case "COPY":
			operation, parseErr := parseCopyOperation(d, key, parts, raw.Value)
			err = parseErr
			if err == nil {
				operations = append(operations, operation)
			}
		case "EXTENDS":
			operation, parseErr := parseExtendsOperation(
				d,
				key,
				parts,
				raw.Value,
			)
			err = parseErr
			if err == nil {
				operations = append(operations, operation)
			}
		case "UNINSTALL":
			operation, parseErr := parseUninstallOperation(
				d,
				key,
				parts,
				raw.Value,
			)
			err = parseErr
			if err == nil {
				operations = append(operations, operation)
			}
		case "SLIDE":
			operation, parseErr := parseSlideOperation(d, key, parts, raw.Value)
			err = parseErr
			if err == nil {
				operations = append(operations, operation)
			}
		case "TEXT", "TEXTADV":
			operation, parseErr := parseTextOperation(d, key, parts, raw.Value)
			err = parseErr
			if err == nil {
				operations = append(operations, operation)
			}
		default:
			return nil, installDefinitionError(
				d,
				key,
				ErrUnsupportedInstall,
				nil,
			)
		}
		if err != nil {
			return nil, err
		}
	}
	return operations, nil
}

func parseWriteOperation(
	d *Definition,
	key string,
	parts []string,
	value string,
) (binOperation, error) {
	if len(parts) > 3 {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	target := strings.TrimSpace(parts[1])
	payload := strings.TrimSpace(value)
	if target == "" || payload == "" {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	operation := binOperation{
		kind:    operationWrite,
		target:  target,
		payload: payload,
	}
	if len(parts) == 3 {
		base, err := plainAddress(strings.TrimSpace(parts[2]))
		if err != nil {
			return binOperation{}, installDefinitionError(
				d,
				key,
				ErrInstall,
				err,
			)
		}
		operation.relocationBase = base
		operation.hasRelocation = base > 0
	}
	return operation, nil
}

func parseJumpOperation(
	d *Definition,
	key string,
	parts []string,
	value string,
) (binOperation, error) {
	if len(parts) > 4 {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	injection := strings.TrimSpace(parts[1])
	payload := strings.TrimSpace(value)
	if injection == "" || payload == "" {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	var spec jumpSpec
	if len(parts) >= 3 {
		parsed, err := parseJumpSpec(strings.TrimSpace(parts[2]))
		if err != nil {
			return binOperation{}, installDefinitionError(
				d,
				key,
				ErrInstall,
				err,
			)
		}
		spec = parsed
	}
	if len(parts) == 4 {
		offset, err := parseJumpOffset(strings.TrimSpace(parts[3]))
		if err != nil {
			return binOperation{}, installDefinitionError(
				d,
				key,
				ErrInstall,
				err,
			)
		}
		spec.offset = offset
	}
	return binOperation{
		kind:    operationJump,
		target:  injection,
		payload: payload,
		jump:    spec,
	}, nil
}

func parseClearOperation(
	d *Definition,
	key string,
	parts []string,
) (binOperation, error) {
	if len(parts) != 3 {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	target := strings.TrimSpace(parts[1])
	size, err := parseCount(strings.TrimSpace(parts[2]))
	if err != nil || target == "" {
		return binOperation{}, installDefinitionError(
			d,
			key,
			ErrInstall,
			err,
		)
	}
	return binOperation{
		kind:   operationClear,
		target: target,
		size:   size,
	}, nil
}

func parseCopyOperation(
	d *Definition,
	key string,
	parts []string,
	value string,
) (binOperation, error) {
	if len(parts) != 4 {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	target := strings.TrimSpace(parts[1])
	source := strings.TrimSpace(value)
	size, err := parseCount(strings.TrimSpace(parts[2]))
	if err != nil {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, err)
	}
	destSize, err := parseCount(strings.TrimSpace(parts[3]))
	if err != nil || target == "" || source == "" {
		return binOperation{}, installDefinitionError(
			d,
			key,
			ErrInstall,
			err,
		)
	}
	return binOperation{
		kind:     operationCopy,
		target:   target,
		source:   source,
		size:     size,
		destSize: destSize,
	}, nil
}

// parseUninstallOperation reads `UNINSTALL:<address>=<length>`. The legacy value is
// a byte count, and the bytes it names come from the unmodified image rather than
// from a payload.
func parseUninstallOperation(
	d *Definition,
	key string,
	parts []string,
	value string,
) (binOperation, error) {
	if len(parts) != 2 {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	target := strings.TrimSpace(parts[1])
	size, err := parseCount(strings.TrimSpace(value))
	if target == "" || err != nil {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, err)
	}
	return binOperation{
		kind:   operationRestore,
		target: target,
		size:   size,
	}, nil
}

// parseSlideOperation reads `SLIDE:<address>:<source length>:<target
// length>=<source expression>`. The slide rotates the region between the two
// addresses so the source block ends where the target starts, which is how the
// pinned installer makes room for code it moves.
func parseSlideOperation(
	d *Definition,
	key string,
	parts []string,
	value string,
) (binOperation, error) {
	if len(parts) != 4 {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	target := strings.TrimSpace(parts[1])
	sourceSize, err := parseCount(strings.TrimSpace(parts[2]))
	if err != nil || target == "" {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, err)
	}
	targetSize, err := parseCount(strings.TrimSpace(parts[3]))
	if err != nil {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, err)
	}
	source := strings.TrimSpace(value)
	if source == "" {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	return binOperation{
		kind:     operationSlide,
		target:   target,
		source:   source,
		size:     sourceSize,
		destSize: targetSize,
	}, nil
}

// parseCount reads a byte count: `0x` hexadecimal or bare decimal.
func parseCount(text string) (int, error) {
	if text == "" {
		return 0, ErrInstall
	}
	base := 10
	if rest, found := strings.CutPrefix(text, "0x"); found {
		base, text = 16, rest
	} else if rest, found := strings.CutPrefix(text, "0X"); found {
		base, text = 16, rest
	}
	value, err := strconv.ParseUint(text, base, 32)
	if err != nil || value == 0 {
		return 0, ErrInstall
	}
	return int(value), nil
}

// parseExtendsOperation reads `EXTENDS:<count>=TEXT`. Only the text table is a
// supported target; the legacy menu tables are separate resources.
func parseExtendsOperation(
	d *Definition,
	key string,
	parts []string,
	value string,
) (binOperation, error) {
	if len(parts) != 2 {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	count := strings.TrimSpace(parts[1])
	name := strings.TrimSpace(value)
	if count == "" || name != "TEXT" {
		return binOperation{}, installDefinitionError(
			d,
			key,
			ErrUnsupportedInstall,
			nil,
		)
	}
	return binOperation{
		kind:    operationExtends,
		target:  count,
		payload: name,
	}, nil
}

// parseTextOperation reads `TEXT:<id>` and `TEXTADV:<id>` with the payload file
// as the value. Both notations describe the same write; the payload converter
// accepts the legacy escape and control syntax either form uses.
func parseTextOperation(
	d *Definition,
	key string,
	parts []string,
	value string,
) (binOperation, error) {
	if len(parts) != 2 {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, nil)
	}
	id := strings.TrimSpace(parts[1])
	payload := strings.TrimSpace(value)
	if _, err := parseCount(id); err != nil || payload == "" {
		return binOperation{}, installDefinitionError(d, key, ErrInstall, err)
	}
	return binOperation{
		kind:    operationText,
		target:  id,
		payload: payload,
	}, nil
}

// parseJumpSpec reads `$r0`-`$r7`, `$NONE`, `$B` and `$BL`; an absent suffix
// uses register zero, matching the legacy default.
func parseJumpSpec(text string) (jumpSpec, error) {
	switch text {
	case "$NONE":
		return jumpSpec{
			mode: jumpNone,
		}, nil
	case "$B":
		return jumpSpec{
			mode: jumpBranch,
		}, nil
	case "$BL":
		return jumpSpec{
			mode: jumpBranchLink,
		}, nil
	}
	if len(text) == 3 && strings.HasPrefix(text, "$r") &&
		text[2] >= '0' && text[2] <= '7' {
		return jumpSpec{
			mode: jumpRegister,
			reg:  int(text[2] - '0'),
		}, nil
	}
	return jumpSpec{}, ErrInstall
}

// parseJumpOffset reads the optional `+0x10`/`-8`/bare target adjustment.
func parseJumpOffset(text string) (int, error) {
	if text == "" {
		return 0, nil
	}
	sign := 1
	switch text[0] {
	case '+':
		text = text[1:]
	case '-':
		sign = -1
		text = text[1:]
	}
	if text == "" {
		return 0, ErrInstall
	}
	base := 10
	if rest, found := strings.CutPrefix(text, "0x"); found {
		base, text = 16, rest
	} else if rest, found := strings.CutPrefix(text, "0X"); found {
		base, text = 16, rest
	}
	value, err := strconv.ParseInt(text, base, 32)
	if err != nil {
		return 0, ErrInstall
	}
	return sign * int(value), nil
}

func installDefinitionError(
	d *Definition,
	key string,
	code fault.Code,
	cause error,
) error {
	return fault.New(
		code,
		"game.parse_patch_install",
		fault.Context{
			Path:  d.Path,
			Field: key,
		},
		cause,
	)
}

// readPayload reads one installer payload beside the definition. References stay
// inside the version tree; see payloadPath.
func (c Catalog) readPayload(d *Definition, name string) ([]byte, error) {
	joined, ok := payloadPath(d.Dir, name)
	if c.FS == nil || !ok {
		return nil, ErrInstall
	}
	data, err := fs.ReadFile(c.FS, joined)
	if err != nil {
		return nil, fault.New(
			ErrInstall,
			"game.read_patch_payload",
			fault.Context{
				Path: joined,
			},
			err,
		)
	}
	if len(data) == 0 {
		return nil, fault.New(
			ErrInstall,
			"game.read_patch_payload",
			fault.Context{
				Path: joined,
			},
			nil,
		)
	}
	return data, nil
}

// binPlan accumulates one install against a working copy. Later steps read
// earlier writes, matching the legacy installer's in-order ROM mutation.
type binPlan struct {
	editor     *Editor
	builder    *romwrite.Builder
	conflicts  *conflictRecorder
	owner      romwrite.Owner
	definition *Definition
	texts      text.Format
	working    []byte
	written    map[string]int
}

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

// jumpTarget resolves the referenced payload written earlier in this install or
// an address literal, then applies the legacy target adjustment.
func jumpTarget(
	value string,
	offset int,
	written map[string]int,
) (int, error) {
	if address, ok := written[value]; ok {
		target := address + offset
		if target < 0 {
			return 0, ErrInstall
		}
		return target, nil
	}
	if strings.HasPrefix(value, "0x") {
		address, err := plainAddress(value)
		if err != nil {
			return 0, err
		}
		target := address + offset
		if target < 0 {
			return 0, ErrInstall
		}
		return target, nil
	}
	return 0, ErrInstall
}

func jumpBytes(inject, target int, spec jumpSpec) ([]byte, error) {
	if target < 0 {
		return nil, ErrInstall
	}
	switch spec.mode {
	case jumpRegister:
		return injectJump(inject, target, spec.reg), nil
	case jumpNone:
		return binary.LittleEndian.AppendUint32(nil, pointerWord(target)), nil
	case jumpBranch:
		return branchJump(inject, target)
	case jumpBranchLink:
		return branchLinkJump(inject, target)
	}
	return nil, ErrInstall
}

// injectJump writes the legacy 6-byte hook: ldr rX, [pc]; mov pc, rX; target.
// A two-byte NOP precedes it when the site is not four-byte aligned.
func injectJump(inject, target, reg int) []byte {
	var hook []byte
	if inject%4 != 0 {
		hook = append(hook, 0x00, 0x00)
	}
	ldr := uint16( // #nosec G115 -- reg is masked to three bits.
		0x4800 | (reg&7)<<8,
	)
	mov := uint16( // #nosec G115 -- reg is masked to three bits.
		0x4687 | (reg&7)<<3,
	)
	pointer := pointerWord(target)
	hook = binary.LittleEndian.AppendUint16(hook, ldr)
	hook = binary.LittleEndian.AppendUint16(hook, mov)
	return binary.LittleEndian.AppendUint32(hook, pointer)
}

// branchJump encodes a two-byte Thumb B with a signed 11-bit word offset.
func branchJump(inject, target int) ([]byte, error) {
	delta := target - (inject + 4)
	if delta%2 != 0 {
		return nil, ErrInstall
	}
	offset := delta / 2
	if offset < -1024 || offset > 1023 {
		return nil, ErrInstall
	}
	return binary.LittleEndian.AppendUint16(
		nil,
		uint16( // #nosec G115 -- the offset mask keeps the value in uint16.
			0xE000|(offset&0x7FF),
		),
	), nil
}

// branchLinkJump encodes a four-byte Thumb BL with the standard S/J1/J2 bits.
func branchLinkJump(inject, target int) ([]byte, error) {
	delta := target - (inject + 4)
	if delta%2 != 0 || delta < -(1<<22) || delta >= 1<<22 {
		return nil, ErrInstall
	}
	sign := (delta >> 24) & 1
	imm10 := (delta >> 12) & 0x3FF
	imm11 := (delta >> 1) & 0x7FF
	j1 := ((delta >> 23) & 1) ^ 1 ^ sign
	j2 := ((delta >> 22) & 1) ^ 1 ^ sign
	first := uint16( // #nosec G115 -- the fields fit the instruction word.
		0xF000 | sign<<10 | imm10,
	)
	second := uint16( // #nosec G115 -- the fields fit the instruction word.
		0xD000 | j1<<13 | j2<<11 | imm11,
	)
	var hook []byte
	hook = binary.LittleEndian.AppendUint16(hook, first)
	return binary.LittleEndian.AppendUint16(hook, second), nil
}

// relocateLDR rewrites absolute pointers embedded in Thumb LDR literals that
// point into the payload's assembly range to the actual allocation range,
// mirroring the legacy ChangeAddress pass.
func relocateLDR(payload []byte, allocation, base int) []byte {
	result := bytes.Clone(payload)
	basePointer := int(pointerWord(base))
	allocationPointer := int(pointerWord(allocation))
	for at := 0; at+1 < len(result); {
		instruction := binary.LittleEndian.Uint16(result[at:])
		switch instruction & 0xF800 {
		case 0x4800:
			imm := int(instruction&0xFF) << 2
			literal := (at + 2 + imm + 3) &^ 3
			if literal+4 <= len(result) {
				target := int(binary.LittleEndian.Uint32(result[literal:]))
				if target >= basePointer &&
					target <= basePointer+len(result) {
					value := uint32( // #nosec G115 -- ROM pointers below 32 bits.
						allocationPointer + target - basePointer,
					)
					binary.LittleEndian.PutUint32(result[literal:], value)
				}
			}
			at += 2
		case 0xE800, 0xF000:
			at += 4
		default:
			at += 2
		}
	}
	return result
}

// pointerWord mirrors the legacy offset-to-pointer conversion; values 0 and 1
// stay unchanged.
func pointerWord(offset int) uint32 {
	if offset <= 1 {
		return uint32(offset) // #nosec G115 -- offsets are non-negative.
	}
	if offset < 0x02000000 {
		return uint32(0x08000000 + offset) // #nosec G115 -- ROM offsets.
	}
	return uint32(offset) // #nosec G115 -- ROM offsets stay below 32 MiB.
}
