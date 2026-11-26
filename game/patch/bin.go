package patch

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// relocationFreeBase is the highest legacy payload base that needs no LDR
// literal rewrite; those values point into the ROM header.
const relocationFreeBase = 5

const (
	operationWrite = "write"
	operationJump  = "jump"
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
// payload or literal, and the hook form.
type binOperation struct {
	kind    string
	target  string
	payload string
	jump    jumpSpec
}

// parseBinOperations accepts definitions whose operations are entirely
// BIN/BINF writes or JUMP hooks. Pointer, text and structure keywords stay
// unsupported.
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
		case "BIN", "BINF":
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
		// The legacy third field relocates LDR literals pointing into the
		// payload's assembly base. The bundled no-op bases (0-5) lie in the
		// header and cannot match a ROM pointer; larger bases need the Thumb
		// relocation pass, which is not implemented yet.
		if base > relocationFreeBase {
			return binOperation{}, installDefinitionError(
				d,
				key,
				ErrUnsupportedInstall,
				nil,
			)
		}
	}
	return binOperation{
		kind:    operationWrite,
		target:  target,
		payload: payload,
	}, nil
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

// parseJumpSpec reads `$r0`-`$r7`, `$NONE`, `$B` and `$BL`; an absent suffix
// uses register zero, matching the legacy default.
func parseJumpSpec(text string) (jumpSpec, error) {
	switch text {
	case "$NONE":
		return jumpSpec{mode: jumpNone}, nil
	case "$B":
		return jumpSpec{mode: jumpBranch}, nil
	case "$BL":
		return jumpSpec{mode: jumpBranchLink}, nil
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
		fault.Context{Path: d.Path, Field: key},
		cause,
	)
}

// readPayload reads one installer payload beside the definition. Paths that
// escape the definition directory are rejected.
func (c Catalog) readPayload(d *Definition, name string) ([]byte, error) {
	if c.FS == nil || name == "" || path.IsAbs(name) {
		return nil, ErrInstall
	}
	dir := path.Clean(d.Dir)
	joined := path.Join(dir, name)
	if joined == ".." || strings.HasPrefix(joined, "../") ||
		(dir != "." && !strings.HasPrefix(joined, dir+"/")) {
		return nil, ErrInstall
	}
	data, err := fs.ReadFile(c.FS, joined)
	if err != nil {
		return nil, fault.New(
			ErrInstall,
			"game.read_patch_payload",
			fault.Context{Path: joined},
			err,
		)
	}
	if len(data) == 0 {
		return nil, fault.New(
			ErrInstall,
			"game.read_patch_payload",
			fault.Context{Path: joined},
			nil,
		)
	}
	return data, nil
}

// PlanBinInstall freezes the definition's writes and hooks. Fixed targets keep
// in-place protection; `$FREEAREA` payloads are appended to the ROM end at
// four-byte alignment. A hook may only target a payload written earlier in the
// same definition or an address literal.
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
			fault.Context{Path: d.Path},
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
	owner := romwrite.Owner{Resource: "patch", ID: -1}
	builder := romwrite.NewBuilder(image.Data, romwrite.Protection{
		Range: e.source.ProtectRange,
	})
	plan := &InstallPlan{}
	written := make(map[string]int)
	for _, operation := range operations {
		switch operation.kind {
		case operationWrite:
			payload, err := e.catalog.readPayload(d, operation.payload)
			if err != nil {
				return nil, err
			}
			address, appended, err := e.planWrite(
				builder,
				owner,
				image.Data,
				d,
				operation.target,
				payload,
			)
			if err != nil {
				return nil, err
			}
			if _, seen := written[operation.payload]; !seen {
				written[operation.payload] = address
			}
			plan.moves = append(plan.moves, InstallMove{
				Address:  address,
				Before:   beforeBytes(image.Data, address, payload, appended),
				After:    payload,
				Size:     len(payload),
				Appended: appended,
			})
		case operationJump:
			move, err := e.planJump(
				builder,
				owner,
				image.Data,
				d,
				operation,
				written,
			)
			if err != nil {
				return nil, err
			}
			plan.moves = append(plan.moves, move)
		}
	}
	plan.commit = edit.NewCommit(
		image.Stamp(),
		"patch.install",
		builder.Plan().Edit,
	)
	return plan, nil
}

func (e *Editor) planWrite(
	builder *romwrite.Builder,
	owner romwrite.Owner,
	data []byte,
	d *Definition,
	target string,
	payload []byte,
) (address int, appended bool, err error) {
	if target == "$FREEAREA" {
		address, err = builder.Append(payload)
		if err != nil {
			return 0, false, err
		}
		return address, true, nil
	}
	address, err = e.catalog.resolve(data, d, target)
	if err != nil {
		code := fault.CodeOf(err)
		if errors.Is(err, ErrAddress) {
			code = ErrUnsupportedInstall
		}
		return 0, false, fault.New(
			code,
			"game.patch_bin_target",
			fault.Context{Path: d.Path, Field: target},
			err,
		)
	}
	if !gba.Within(data, address, len(payload)) {
		return 0, false, fault.New(
			ErrInstall,
			"game.patch_bin_target",
			fault.Context{
				Path:  d.Path,
				Field: target,
				Range: &fault.Range{
					Offset: address,
					Length: len(payload),
					Size:   len(data),
				},
			},
			nil,
		)
	}
	if err := builder.Patch(owner, address, payload); err != nil {
		return 0, false, err
	}
	return address, false, nil
}

func (e *Editor) planJump(
	builder *romwrite.Builder,
	owner romwrite.Owner,
	data []byte,
	d *Definition,
	operation binOperation,
	written map[string]int,
) (InstallMove, error) {
	injection, err := e.catalog.resolve(data, d, operation.target)
	if err != nil {
		code := fault.CodeOf(err)
		if errors.Is(err, ErrAddress) {
			code = ErrUnsupportedInstall
		}
		return InstallMove{}, fault.New(
			code,
			"game.patch_jump_target",
			fault.Context{Path: d.Path, Field: operation.target},
			err,
		)
	}
	if injection%2 != 0 || !gba.Within(data, injection, 2) {
		return InstallMove{}, fault.New(
			ErrInstall,
			"game.patch_jump_target",
			fault.Context{
				Path:  d.Path,
				Field: operation.target,
				Range: &fault.Range{
					Offset: injection,
					Length: 2,
					Size:   len(data),
				},
			},
			nil,
		)
	}
	target, err := jumpTarget(operation.payload, operation.jump.offset, written)
	if err != nil {
		return InstallMove{}, fault.New(
			ErrInstall,
			"game.patch_jump_target",
			fault.Context{Path: d.Path, Field: operation.payload},
			err,
		)
	}
	hook, err := jumpBytes(injection, target, operation.jump)
	if err != nil {
		return InstallMove{}, fault.New(
			ErrInstall,
			"game.patch_jump_target",
			fault.Context{
				Path:  d.Path,
				Field: operation.target,
				Range: &fault.Range{
					Offset: injection,
					Length: len(hook),
					Size:   len(data),
				},
			},
			err,
		)
	}
	if !gba.Within(data, injection, len(hook)) {
		return InstallMove{}, fault.New(
			ErrInstall,
			"game.patch_jump_target",
			fault.Context{
				Path:  d.Path,
				Field: operation.target,
				Range: &fault.Range{
					Offset: injection,
					Length: len(hook),
					Size:   len(data),
				},
			},
			nil,
		)
	}
	before := beforeBytes(data, injection, hook, false)
	if err := builder.Patch(owner, injection, hook); err != nil {
		return InstallMove{}, err
	}
	return InstallMove{
		Address: injection,
		Before:  before,
		After:   hook,
		Size:    len(hook),
	}, nil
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

func beforeBytes(
	data []byte,
	address int,
	payload []byte,
	appended bool,
) []byte {
	if appended || !gba.Within(data, address, len(payload)) {
		return nil
	}
	return append([]byte(nil), data[address:address+len(payload)]...)
}
