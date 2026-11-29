// Package patch catalogs the repository's bundled patch definitions and
// evaluates their install status against the current ROM bytes. It reads
// only; installation is a separate concern.
//
// Definitions are JSON files converted from the pinned legacy patch2 tree by
// tools/patchconvert, one `PATCH_*.json` per definition, organized by game
// version directory. Conditions keep the legacy address expression text and
// space-separated byte values.
package patch

import (
	"embed"
	"encoding/json"
	"io/fs"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// bundled holds the vendored patch tree converted from the pinned legacy
// patch2 directory by tools/patchconvert.
//
//go:embed all:patches
var bundled embed.FS

// versions is the bundled tree rooted at the game-version directories (FE6,
// FE7J, FE7U, FE8J, FE8U).
var versions = func() fs.FS {
	sub, err := fs.Sub(bundled, "patches")
	if err != nil {
		panic(err)
	}
	return sub
}()

// Bundled returns the repository's patch tree, rooted at the game-version
// directories (FE6, FE7J, FE7U, FE8J, FE8U).
func Bundled() fs.FS {
	return versions
}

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

// Condition kinds use their legacy counterparts' actual evaluation semantics:
// the legacy evaluator treats PATCHED_IFNOT exactly like IF.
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

var conditionKinds = map[string]ConditionKind{
	"if":             ConditionIf,
	"ifNot":          ConditionIfNot,
	"installedIf":    ConditionPatched,
	"installedIfNot": ConditionPatchedIfNot,
	"conflictIf":     ConditionConflict,
}

// Condition is one byte comparison against the ROM.
type Condition struct {
	Kind    ConditionKind
	Key     string
	Address string
	Bytes   []byte
	Err     error
}

// Definition is one parsed patch definition. Name, Info, Hint, IfComment and
// ConflictMessage map language tags ("ja" for the author's original text,
// "en", "zh") to content.
type Definition struct {
	Path string
	Dir  string

	Name            map[string]string
	Type            string
	Author          string
	Tags            string
	Info            map[string]string
	Hint            map[string]string
	IfComment       map[string]string
	ConflictMessage map[string]string
	Conditions      []Condition
	Install         *Install
}

// Install is the patch's installer payload: ADDR knobs as structured fields,
// BIN keyword operations verbatim in file order, or SWITCH preset options.
type Install struct {
	Address    string `json:"address"`
	DataSize   int    `json:"datasize"`
	ValueType  string `json:"valueType"`
	Hex        bool   `json:"hex"`
	Operations []Operation
	// Payload names the Event Assembler source an EA definition installs.
	Payload string `json:"payload,omitempty"`
	// Image names the picture slots an IMAGE definition edits.
	Image *ImageInstall `json:"image,omitempty"`
	// Struct names the record table a STRUCT definition edits.
	Struct *StructInstall `json:"struct,omitempty"`
	// Options are the SWITCH presets; Determination names the single address
	// that decides the current selection when the definition declares one.
	Options       []Option
	Determination string `json:"determination,omitempty"`
}

// StructInstall describes a STRUCT definition: one fixed table of records whose
// fields the legacy page edits a record at a time. DataCount keeps the legacy
// expression — a literal record count or a search for the table's terminator —
// because it is resolved against the snapshot being planned. MaxExpand bounds how
// far the list may be extended when the definition allows it.
type StructInstall struct {
	Pointer   string `json:"pointer,omitempty"`
	Address   string `json:"address,omitempty"`
	DataSize  int    `json:"datasize"`
	DataCount string `json:"datacount"`
	ListName  string `json:"listName,omitempty"`
	// Target is the file the definition exchanges its records through; an empty
	// value means the definition's own base name.
	Target    string        `json:"target,omitempty"`
	MaxExpand int           `json:"maxExpand,omitempty"`
	Fields    []StructField `json:"fields"`
}

// StructField is one field inside a record. The legacy key names the type letter
// and the field's byte offset on its own (`W4`, `B2`, `P8`), so a definition never
// depends on the order its lines appear in. Kind is the editor the definition
// asks for, kept verbatim; Labels holds the localized field names.
type StructField struct {
	Offset int               `json:"offset"`
	Type   string            `json:"type"`
	Width  int               `json:"width"`
	Kind   string            `json:"kind,omitempty"`
	Labels map[string]string `json:"labels,omitempty"`
}

// ImageInstall names the picture slots an IMAGE definition edits. The legacy
// page for such a definition is a picture editor rather than a byte installer:
// the operator picks an image and the editor rewrites the data its slots point
// at. Width and Height bound the picture, Palettes is the number of 4bpp palette
// rows it may use, and the Keep flags mark the parts the definition leaves as
// they are.
type ImageInstall struct {
	Width    int       `json:"width"`
	Height   int       `json:"height"`
	Palettes int       `json:"palettes"`
	Image    ImageSlot `json:"image"`
	Second   ImageSlot `json:"second"`
	Palette  ImageSlot `json:"palette"`
	TSA      ImageSlot `json:"tsa"`
	// KeepImage, KeepPalette and KeepTSA mark parts the definition preserves.
	KeepImage   bool `json:"keepImage,omitempty"`
	KeepPalette bool `json:"keepPalette,omitempty"`
	KeepTSA     bool `json:"keepTSA,omitempty"`
}

// ImageSlot is one part of a definition's picture: the pointer slot that holds
// its address or the fixed address it occupies, and how the bytes are stored.
// Compressed marks LZ77 storage, Header a TSA kept as a header entry, and the
// pointer target keeps its own compression.
type ImageSlot struct {
	Pointer    string `json:"pointer,omitempty"`
	Address    string `json:"address,omitempty"`
	Compressed bool   `json:"compressed,omitempty"`
	Header     bool   `json:"header,omitempty"`
}

// Present reports whether the definition names this part at all.
func (s ImageSlot) Present() bool {
	return s.Pointer != "" || s.Address != ""
}

// Operation is one verbatim BIN keyword line.
type Operation struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Option is one SWITCH preset: the legacy keyword it writes, its per-language
// labels, and the fixed bytes it places at each declared address.
type Option struct {
	Keyword string            `json:"keyword"`
	Labels  map[string]string `json:"labels,omitempty"`
	Writes  []Preset          `json:"writes"`
}

// Preset is one fixed write of a SWITCH option.
type Preset struct {
	Address string `json:"address"`
	Bytes   string `json:"bytes"`
}

// LabelText resolves the option's display label, falling back to its keyword.
func (o Option) LabelText(lang string) string {
	if label := Text(lang, o.Labels); label != "" {
		return label
	}
	return o.Keyword
}

// Text resolves a language map for a UI language base ("zh" or "en"),
// preferring the requested language, then English, then the original.
func Text(lang string, values map[string]string) string {
	if lang == "zh" {
		if v := values["zh"]; v != "" {
			return v
		}
		if v := values["en"]; v != "" {
			return v
		}
		return values["ja"]
	}
	if v := values[lang]; v != "" {
		return v
	}
	return values["ja"]
}

// NameText resolves the definition's display name, falling back to the file
// name without the PATCH_ prefix and extension.
func (d *Definition) NameText(lang string) string {
	if name := Text(lang, d.Name); name != "" {
		return name
	}
	base := d.Path[strings.LastIndexByte(d.Path, '/')+1:]
	base = strings.TrimSuffix(base, ".json")
	return strings.TrimPrefix(base, "PATCH_")
}

type definitionJSON struct {
	Name            map[string]string `json:"name"`
	Type            string            `json:"type"`
	Author          string            `json:"author"`
	Tags            string            `json:"tags"`
	Info            map[string]string `json:"info"`
	Hint            map[string]string `json:"hint"`
	IfComment       map[string]string `json:"ifComment"`
	ConflictMessage map[string]string `json:"conflictMessage"`
	Install         *Install          `json:"install"`
	Conditions      []struct {
		Kind    string `json:"kind"`
		Address string `json:"address"`
		Bytes   string `json:"bytes"`
	} `json:"conditions"`
}

// Parse reads one JSON definition. Files without a type are not patch
// definitions and are rejected like the legacy typeless files.
func Parse(dir, path string, data []byte) (*Definition, error) {
	var raw definitionJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fault.New(
			ErrDefinition,
			"game.parse_patch",
			fault.Context{
				Path: path,
			},
			err,
		)
	}
	def := &Definition{
		Path:            path,
		Dir:             dir,
		Name:            raw.Name,
		Type:            raw.Type,
		Author:          raw.Author,
		Tags:            raw.Tags,
		Info:            raw.Info,
		Hint:            raw.Hint,
		IfComment:       raw.IfComment,
		ConflictMessage: raw.ConflictMessage,
		Install:         raw.Install,
	}
	for _, condition := range raw.Conditions {
		kind, ok := conditionKinds[condition.Kind]
		if !ok {
			continue
		}
		parsed := Condition{
			Kind:    kind,
			Key:     condition.Kind + ":" + condition.Address,
			Address: condition.Address,
		}
		bytes, err := parseBytes(condition.Bytes)
		if err != nil {
			parsed.Err = fault.Wrap(
				err,
				"game.parse_patch_condition",
				fault.Context{
					Path:  path,
					Field: parsed.Key,
				},
			)
		}
		parsed.Bytes = bytes
		def.Conditions = append(def.Conditions, parsed)
	}
	if def.Type == "" {
		return nil, fault.New(
			ErrDefinition,
			"game.parse_patch",
			fault.Context{
				Path: path,
			},
			nil,
		)
	}
	return def, nil
}

// parseBytes reads space-separated byte values; `0x` and `$` prefixes mark
// hexadecimal, bare tokens are decimal, following legacy atoi0x.
func parseBytes(value string) ([]byte, error) {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return nil, fault.New(
			ErrDefinition,
			"game.parse_patch_bytes",
			fault.Context{
				Field: value,
			},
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
				fault.Context{
					Field: value,
				},
			)
		}
		result[i] = v
	}
	return result, nil
}
