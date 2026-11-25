// Package patch catalogs legacy-format patch definitions and evaluates their
// install status against the current ROM bytes. It reads only; installation is
// a separate concern.
//
// Definitions follow the pinned legacy FEBuilderGBA layout: a directory per
// game version holding patch directories, each contributing one or more
// `PATCH_*.txt` files of `key=value` lines. Detection keys carry their address
// expression in the key (`PATCHED_IF:0x15FD0=0x00 0x4B`); expected bytes are
// space-separated hex values.
package patch

import (
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// ErrDefinition marks an unusable patch definition file.
var ErrDefinition = fault.Code{
	ID:   "game.invalid_patch_definition",
	Kind: fault.InvalidData,
}

// ErrAddress marks an unsupported or unusable address expression.
var ErrAddress = fault.Code{
	ID:   "game.unsupported_patch_address",
	Kind: fault.Unsupported,
}

// ErrNotFound marks a search expression whose anchor bytes are absent; for
// detection conditions this is a plain non-match, not an evaluation failure.
var ErrNotFound = fault.Code{
	ID:   "game.patch_address_not_found",
	Kind: fault.NotFound,
}

// Param is one key=value line in file order. Keys keep language suffixes
// (`.en`, `.zh`) and address suffixes (`PATCHED_IF:0x15FD0`) as written.
type Param struct {
	Key, Value string
}

// Condition kinds use the legacy key names' actual evaluation semantics: the
// legacy evaluator treats PATCHED_IFNOT exactly like IF.
type ConditionKind int

const (
	// ConditionIf requires the bytes to match (prerequisite).
	ConditionIf ConditionKind = iota
	// ConditionIfNot requires the bytes not to match (prerequisite).
	ConditionIfNot
	// ConditionPatched marks the patch installed when the bytes match.
	ConditionPatched
	// ConditionPatchedIfNot behaves as a must-match prerequisite.
	ConditionPatchedIfNot
	// ConditionConflict marks a conflict when the bytes match.
	ConditionConflict
)

// Condition is one byte comparison against the ROM.
type Condition struct {
	Kind    ConditionKind
	Key     string
	Address string
	Bytes   []byte
	Err     error
}

// Definition is one parsed patch definition file.
type Definition struct {
	Path       string
	Dir        string
	Params     map[string]string
	Ordered    []Param
	Conditions []Condition
}

// Get returns the last value written for a key, matching legacy Param
// overwrite semantics. Language variants resolve at the presentation layer.
func (d *Definition) Get(key string) string { return d.Params[key] }

// Type is the patch's declared installer type (EA, BIN, IMAGE, STRUCT, ADDR,
// SWITCH, ...). It is not validated for reading.
func (d *Definition) Type() string { return d.Params["TYPE"] }

// Parse reads one definition file's contents. Files without TYPE are not
// patch definitions; legacy scanning skips them silently.
func Parse(dir, path string, data []byte) (*Definition, error) {
	def := &Definition{
		Path:   path,
		Dir:    dir,
		Params: make(map[string]string),
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if comment(line) {
			continue
		}
		line = strings.TrimSpace(clipComment(line))
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		def.Ordered = append(def.Ordered, Param{key, value})
		def.Params[key] = value
		if condition, ok := parseCondition(key, value); ok {
			def.Conditions = append(def.Conditions, condition)
		}
	}
	if def.Params["TYPE"] == "" {
		return nil, fault.New(
			ErrDefinition,
			"game.parse_patch",
			fault.Context{Path: path},
			nil,
		)
	}
	return def, nil
}

// comment reports legacy comment lines: empty, `#`, `;` or `//` prefixed.
func comment(line string) bool {
	return line == "" || line[0] == '#' || line[0] == ';' ||
		strings.HasPrefix(line, "//")
}

// clipComment strips trailing `{J}`/`{U}` version markers and `//` comments,
// only when they begin the line or follow whitespace, mirroring the legacy
// ClipComment/ClipCommentIndexOf pair.
func clipComment(line string) string {
	for _, marker := range []string{"{J}", "{U}", "//"} {
		index := strings.Index(line, marker)
		if index < 0 {
			continue
		}
		if index == 0 {
			return line[:0]
		}
		if line[index-1] == ' ' || line[index-1] == '\t' {
			line = line[:index-1]
		}
	}
	return line
}

// conditionKeywords maps the legacy key prefixes to evaluation semantics.
var conditionKeywords = []struct {
	key  string
	kind ConditionKind
}{
	{"IF", ConditionIf},
	{"IFNOT", ConditionIfNot},
	{"PATCHED_IF", ConditionPatched},
	{"PATCHED_IFNOT", ConditionPatchedIfNot},
	{"CONFLICT_IF", ConditionConflict},
}

func parseCondition(key, value string) (Condition, bool) {
	keyword, address, found := strings.Cut(key, ":")
	if !found {
		return Condition{}, false
	}
	for _, candidate := range conditionKeywords {
		if candidate.key != keyword {
			continue
		}
		condition := Condition{
			Kind:    candidate.kind,
			Key:     key,
			Address: address,
		}
		var err error
		condition.Bytes, err = parseBytes(value)
		if err != nil {
			condition.Err = fault.Wrap(
				err,
				"game.parse_patch_condition",
				fault.Context{Field: key},
			)
		}
		return condition, true
	}
	return Condition{}, false
}

// parseBytes reads space-separated byte values; `0x` and `$` prefixes mark
// hexadecimal, bare tokens are decimal, following legacy atoi0x.
func parseBytes(value string) ([]byte, error) {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return nil, fault.New(
			ErrDefinition,
			"game.parse_patch_bytes",
			fault.Context{Field: value},
			nil,
		)
	}
	result := make([]byte, len(fields))
	for i, field := range fields {
		v, err := parseByte(field)
		if err != nil {
			return nil, fault.Wrap(
				err,
				"game.parse_patch_bytes",
				fault.Context{Field: value},
			)
		}
		result[i] = v
	}
	return result, nil
}
