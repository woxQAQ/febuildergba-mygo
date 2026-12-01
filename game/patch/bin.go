package patch

import (
	"io/fs"
	"strconv"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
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
