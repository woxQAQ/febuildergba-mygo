// Command patchconvert converts the pinned legacy patch2 tree into this
// repository's JSON patch definitions under patches/. It reads legacy
// PATCH_*.txt files and copies the remaining payload files unchanged:
//
//	go run ./tools/patchconvert <legacy patch2 dir> <output patches dir>
//
// The legacy submodule is the fixed source; rerun after a baseline update.
package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// definition is the repository's patch.json shape. Conditions keep file order;
// address expressions keep their legacy text.
type definition struct {
	Name            map[string]string `json:"name,omitempty"`
	Type            string            `json:"type"`
	Author          string            `json:"author,omitempty"`
	Tags            string            `json:"tags,omitempty"`
	Info            map[string]string `json:"info,omitempty"`
	Hint            map[string]string `json:"hint,omitempty"`
	IfComment       map[string]string `json:"ifComment,omitempty"`
	ConflictMessage map[string]string `json:"conflictMessage,omitempty"`
	Conditions      []condition       `json:"conditions,omitempty"`
	Install         *install          `json:"install,omitempty"`
}

// install keeps the installer payload: ADDR knobs as structured fields, BIN
// keyword operations verbatim in file order, or the presets a SWITCH definition
// chooses between.
type install struct {
	Address    string        `json:"address,omitempty"`
	DataSize   int           `json:"datasize,omitempty"`
	ValueType  string        `json:"valueType,omitempty"`
	Hex        bool          `json:"hex,omitempty"`
	Operations []operation   `json:"operations,omitempty"`
	Payload    string        `json:"payload,omitempty"`
	Image      *imageEntry   `json:"image,omitempty"`
	Struct     *structEntry  `json:"struct,omitempty"`
	Options    []optionEntry `json:"options,omitempty"`

	// Determination names the address that decides a SWITCH selection.
	Determination string `json:"determination,omitempty"`
}

// imageEntry is an IMAGE definition's picture slot: the geometry the editor
// enforces, the parts it rewrites, and the parts it keeps.
type imageEntry struct {
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	Palettes    int       `json:"palettes"`
	Image       imageSlot `json:"image"`
	Second      imageSlot `json:"second"`
	Palette     imageSlot `json:"palette"`
	TSA         imageSlot `json:"tsa"`
	KeepImage   bool      `json:"keepImage,omitempty"`
	KeepPalette bool      `json:"keepPalette,omitempty"`
	KeepTSA     bool      `json:"keepTSA,omitempty"`
}

// imageSlot is one part of the picture: the pointer slot holding its address or
// the fixed address it occupies, and its storage.
type imageSlot struct {
	Pointer    string `json:"pointer,omitempty"`
	Address    string `json:"address,omitempty"`
	Compressed bool   `json:"compressed,omitempty"`
	Header     bool   `json:"header,omitempty"`
}

// structEntry is a STRUCT definition's record table.
type structEntry struct {
	Pointer   string        `json:"pointer,omitempty"`
	Address   string        `json:"address,omitempty"`
	DataSize  int           `json:"datasize"`
	DataCount string        `json:"datacount"`
	ListName  string        `json:"listName,omitempty"`
	Target    string        `json:"target,omitempty"`
	MaxExpand int           `json:"maxExpand,omitempty"`
	Fields    []structField `json:"fields"`
}

// structField is one field of a record: the offset its legacy key names, the
// width its type letter implies, the editor kind and the localized names.
type structField struct {
	Offset int               `json:"offset"`
	Type   string            `json:"type"`
	Width  int               `json:"width"`
	Kind   string            `json:"kind,omitempty"`
	Labels map[string]string `json:"labels,omitempty"`
}

// optionEntry is one SWITCH preset: its legacy keyword, the labels the tree
// localizes it under, and the fixed writes it performs.
type optionEntry struct {
	Keyword string            `json:"keyword"`
	Labels  map[string]string `json:"labels,omitempty"`
	Writes  []preset          `json:"writes"`
}

type preset struct {
	Address string `json:"address"`
	Bytes   string `json:"bytes"`
}

type operation struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// binKeywords are the BIN keyword prefixes kept verbatim, in legacy order.
var binKeywords = []string{
	"BIN",
	"BINP",
	"BINAP",
	"BINF",
	"UNINSTALL",
	"CLEAR",
	"COPY",
	"SLIDE",
	"TEXT",
	"TEXTADV",
	"TEXT_IMPORT",
	"EXTENDS",
	"JUMP",
}

// payloadKeywords carry a file name as their value. JUMP accepts an address
// literal as well, so its value is resolved only when it names a file.
var payloadKeywords = map[string]bool{
	"BIN":         true,
	"BINP":        true,
	"BINAP":       true,
	"BINF":        true,
	"TEXT":        true,
	"TEXTADV":     true,
	"TEXT_IMPORT": true,
	"JUMP":        true,
}

// resolver spells one reference the way the tree stores it. A reference the tree
// does not contain comes back unchanged, so a real gap stays visible.
// treeNames resolves references against the tree being written. The legacy
// loader ran on case-insensitive filesystems, so the pinned references and file
// names disagree in case; the embedded tree matches names exactly.
type treeNames struct {
	fsys  fs.FS
	cache map[string][]string
}

func newTreeNames(fsys fs.FS) *treeNames {
	return &treeNames{
		fsys:  fsys,
		cache: map[string][]string{},
	}
}

// resolve walks the reference segment by segment, keeping ".." and preferring an
// exact name over a case-insensitive one.
func (t *treeNames) resolve(dir, name string) string {
	if name == "" {
		return name
	}
	segments := strings.Split(name, "/")
	resolved := make([]string, 0, len(segments))
	current := dir
	for _, segment := range segments {
		switch segment {
		case "", ".":
			resolved = append(resolved, segment)
			continue
		case "..":
			resolved = append(resolved, segment)
			current = path.Dir(current)
			continue
		}
		match, ok := t.match(current, segment)
		if !ok {
			return name
		}
		resolved = append(resolved, match)
		current = path.Join(current, match)
	}
	return strings.Join(resolved, "/")
}

func (t *treeNames) match(dir, name string) (string, bool) {
	entries, ok := t.cache[dir]
	if !ok {
		list, err := fs.ReadDir(t.fsys, dir)
		if err != nil {
			return "", false
		}
		entries = make([]string, 0, len(list))
		for _, entry := range list {
			entries = append(entries, entry.Name())
		}
		t.cache[dir] = entries
	}
	for _, entry := range entries {
		if entry == name {
			return entry, true
		}
	}
	folded := strings.ToLower(name)
	for _, entry := range entries {
		if strings.ToLower(entry) == folded {
			return entry, true
		}
	}
	return "", false
}

type condition struct {
	Kind    string `json:"kind"`
	Address string `json:"address"`
	Bytes   string `json:"bytes"`
}

// sanitize removes characters embed patterns reject from path segments.
var sanitizer = strings.NewReplacer("'", "", "`", "", "\"", "")

func sanitizePath(rel string) string {
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		parts[i] = sanitizer.Replace(part)
	}
	return strings.Join(parts, "/")
}

// sanitizeFGrep rewrites the file reference of an FGREP address expression to
// the vendored tree's sanitized, spelled-out name.
func sanitizeFGrep(address string, resolve func(string) string) string {
	match := fgrepPattern.FindStringSubmatch(address)
	if match == nil {
		return address
	}
	name := sanitizePath(match[2])
	if resolve != nil {
		name = resolve(name)
	}
	return match[1] + " " + name
}

var fgrepPattern = regexp.MustCompile(`^(\$FGREP[0-9]+) (.*)$`)

var conditionKinds = map[string]string{
	"IF":            "if",
	"IFNOT":         "ifNot",
	"PATCHED_IF":    "installedIf",
	"PATCHED_IFNOT": "installedIfNot",
	"CONFLICT_IF":   "conflictIf",
}

// legacy file parsing mirrors the pinned reader: comment lines and clipped
// markers, first '=' split, and per-language key suffixes. Repeated keys keep
// their first position and take the last value, as the pinned Dictionary does,
// so a definition that lists a parameter twice writes only its later value.
func parseLegacy(data []byte) [][2]string {
	var entries [][2]string
	index := make(map[string]int)
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || line[0] == '#' || line[0] == ';' ||
			strings.HasPrefix(line, "//") {
			continue
		}
		line = strings.TrimSpace(clipComment(line))
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		if at, seen := index[key]; seen {
			entries[at][1] = value
			continue
		}
		index[key] = len(entries)
		entries = append(entries, [2]string{
			key,
			value,
		})
	}
	return entries
}

func clipComment(line string) string {
	for _, marker := range []string{
		"{J}",
		"{U}",
		"//",
	} {
		index := strings.Index(line, marker)
		if index < 0 {
			continue
		}
		if index == 0 {
			return ""
		}
		if line[index-1] == ' ' || line[index-1] == '\t' {
			line = line[:index-1]
		}
	}
	return line
}

// resolveValue picks language values with legacy fallback: an exact suffix, then
// the base key, then English as the second language.
func resolveValue(entries [][2]string, key, lang string) string {
	base, english := "", ""
	for _, entry := range entries {
		switch entry[0] {
		case key:
			base = entry[1]
		case key + "." + lang:
			return entry[1]
		case key + ".en":
			english = entry[1]
		}
	}
	if base != "" {
		return base
	}
	return english
}

// convertInstall maps the installer payloads the pinned loaders read: ADDR
// value knobs as structured fields, BIN keyword operations verbatim in file
// order, and SWITCH presets. Other types keep their parameters for editors this
// build does not implement, so no installer payload is claimed for them.
// resolve spells payload names the way the vendored tree stores them.
func convertInstall(
	definitionType string,
	entries [][2]string,
	resolve func(string) string,
) *install {
	switch definitionType {
	case "SWITCH":
		return convertSwitch(entries)
	case "EA":
		// An EA definition installs by assembling its source; the payload stays
		// verbatim, the assembler resolves it relative to the definition.
		if payload := resolveValue(entries, "EA", "en"); payload != "" {
			return &install{
				Payload: payload,
			}
		}
		return nil
	case "IMAGE":
		return convertImage(entries)
	case "STRUCT":
		return convertStruct(entries)
	case "ADDR", "BIN":
	default:
		return nil
	}
	result := &install{}
	result.Address = resolveValue(entries, "ADDRESS", "en")
	size, err := strconv.Atoi(resolveValue(entries, "DATASIZE", "en"))
	if err == nil && size > 0 {
		result.DataSize = size
	}
	result.ValueType = resolveValue(entries, "ADDRESS_TYPE", "en")
	result.Hex = resolveValue(entries, "HEX", "en") != "false"
	for _, entry := range entries {
		keyword, _, found := strings.Cut(entry[0], ":")
		if !found {
			continue
		}
		if !slices.Contains(binKeywords, keyword) {
			continue
		}
		value := entry[1]
		// A JUMP value may be an address literal instead of a payload name; text
		// payloads commonly start with `0x` as well, so only JUMP skips resolution.
		literal := keyword == "JUMP" && strings.HasPrefix(value, "0x")
		if payloadKeywords[keyword] && !literal && resolve != nil {
			value = resolve(value)
		}
		result.Operations = append(
			result.Operations,
			operation{
				Key:   entry[0],
				Value: value,
			},
		)
	}
	if result.Address == "" && result.DataSize == 0 && result.ValueType == "" &&
		len(result.Operations) == 0 {
		return nil
	}
	return result
}

// fieldTypes maps the legacy type letters to the width each field occupies.
// The letters are also the nibble halves of a byte and a signed byte, which the
// editor treats as one byte.
var fieldTypes = map[byte]int{
	'W': 2,
	'B': 1,
	'b': 1,
	'D': 4,
	'P': 4,
	'l': 1,
	'h': 1,
}

// fieldKey matches a legacy field key: one type letter and the field's byte
// offset inside the record, optionally followed by the editor kind.
var fieldKey = regexp.MustCompile(`^([WBbDPlh])([0-9]+)(?::(.*))?$`)

// convertStruct maps a STRUCT definition to the record table its page edits. The
// table location and record count stay as expressions because both are resolved
// against the snapshot, and every field keeps the offset its key names.
func convertStruct(entries [][2]string) *install {
	size := atoiValue(resolveValue(entries, "DATASIZE", "en"))
	if size <= 0 {
		return nil
	}
	entry := &structEntry{
		Pointer:   resolveValue(entries, "POINTER", "en"),
		Address:   resolveValue(entries, "ADDRESS", "en"),
		DataSize:  size,
		DataCount: resolveValue(entries, "DATACOUNT", "en"),
		ListName:  resolveValue(entries, "LISTNAME", "en"),
		Target:    resolveValue(entries, "UPDATE_FROM_NAME", "en"),
		MaxExpand: atoiValue(resolveValue(entries, "MAX_EXPLANDS_SIZE", "en")),
	}
	if entry.Pointer == "" && entry.Address == "" {
		return nil
	}
	byOffset := make(map[string]int)
	for _, pair := range entries {
		// A language suffix names the same field, so it comes off first; the
		// kind follows the type letter and offset after a colon.
		key, language := pair[0], "ja"
		for _, candidate := range []string{
			"en",
			"zh",
			"ja",
		} {
			if rest, found := strings.CutSuffix(key, "."+candidate); found {
				key, language = rest, candidate
				break
			}
		}
		base, kind, _ := strings.Cut(key, ":")
		match := fieldKey.FindStringSubmatch(base)
		if match == nil {
			continue
		}
		offset := atoiValue(match[2])
		width := fieldTypes[match[1][0]]
		if width == 0 || offset < 0 || offset+width > size {
			continue
		}
		index, seen := byOffset[base]
		if !seen {
			index = len(entry.Fields)
			byOffset[base] = index
			entry.Fields = append(entry.Fields, structField{
				Offset: offset,
				Type:   match[1],
				Width:  width,
			})
		}
		field := &entry.Fields[index]
		if field.Kind == "" {
			field.Kind = strings.TrimSpace(kind)
		}
		if field.Labels == nil {
			field.Labels = make(map[string]string)
		}
		field.Labels[language] = pair[1]
	}
	if len(entry.Fields) == 0 {
		return nil
	}
	return &install{
		Struct: entry,
	}
}

// convertImage maps an IMAGE definition to the slot its editor writes. The
// pointer keys are alternatives, in the order the legacy loader tries them, and
// the compressed forms carry an LZ77 stream; PALETTE_ADDRESS names a palette
// stored without a pointer.
func convertImage(entries [][2]string) *install {
	width := atoiValue(resolveValue(entries, "WIDTH", "en"))
	height := atoiValue(resolveValue(entries, "HEIGHT", "en"))
	if width <= 0 || height <= 0 {
		return nil
	}
	// The editor trims the geometry to whole tiles and uses one palette row
	// unless the definition asks for more.
	width, height = width/8*8, height/8*8
	if width == 0 || height == 0 {
		return nil
	}
	entry := &imageEntry{
		Width:       width,
		Height:      height,
		Palettes:    atoiValue(resolveValue(entries, "PALETTE", "en")),
		KeepImage:   atoiValue(resolveValue(entries, "KEEPIMAGE", "en")) != 0,
		KeepPalette: atoiValue(resolveValue(entries, "KEEPPALETTE", "en")) != 0,
		KeepTSA:     atoiValue(resolveValue(entries, "KEEPTSA", "en")) != 0,
	}
	if entry.Palettes <= 0 {
		entry.Palettes = 1
	}
	switch {
	case resolveValue(entries, "IMAGE_POINTER", "en") != "":
		entry.Image = imageSlot{
			Pointer: resolveValue(entries, "IMAGE_POINTER", "en"),
		}
	case resolveValue(entries, "ZIMAGE_POINTER", "en") != "":
		entry.Image = imageSlot{
			Pointer:    resolveValue(entries, "ZIMAGE_POINTER", "en"),
			Compressed: true,
		}
	case resolveValue(entries, "Z256IMAGE_POINTER", "en") != "":
		// A 256-color slot always holds sixteen palette rows.
		entry.Image = imageSlot{
			Pointer:    resolveValue(entries, "Z256IMAGE_POINTER", "en"),
			Compressed: true,
		}
		entry.Palettes = 16
	default:
		return nil
	}
	if second := resolveValue(entries, "Z2IMAGE_POINTER", "en"); second != "" {
		entry.Second = imageSlot{
			Pointer:    second,
			Compressed: true,
		}
	}
	switch {
	case resolveValue(entries, "PALETTE_POINTER", "en") != "":
		entry.Palette = imageSlot{
			Pointer: resolveValue(entries, "PALETTE_POINTER", "en"),
		}
	case resolveValue(entries, "PALETTE_ADDRESS", "en") != "":
		entry.Palette = imageSlot{
			Address: resolveValue(entries, "PALETTE_ADDRESS", "en"),
		}
	default:
		return nil
	}
	switch {
	case resolveValue(entries, "TSA_POINTER", "en") != "":
		entry.TSA = imageSlot{
			Pointer: resolveValue(entries, "TSA_POINTER", "en"),
		}
	case resolveValue(entries, "ZTSA_POINTER", "en") != "":
		entry.TSA = imageSlot{
			Pointer:    resolveValue(entries, "ZTSA_POINTER", "en"),
			Compressed: true,
		}
	case resolveValue(entries, "HEADERTSA_POINTER", "en") != "":
		entry.TSA = imageSlot{
			Pointer: resolveValue(entries, "HEADERTSA_POINTER", "en"),
			Header:  true,
		}
	case resolveValue(entries, "ZHEADERTSA_POINTER", "en") != "":
		entry.TSA = imageSlot{
			Pointer:    resolveValue(entries, "ZHEADERTSA_POINTER", "en"),
			Compressed: true,
			Header:     true,
		}
	}
	return &install{
		Image: entry,
	}
}

// atoiValue parses a legacy numeric parameter, which may be hex and may carry
// a trailing comment.
func atoiValue(value string) int {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return 0
	}
	value = fields[0]
	base := 10
	if rest, found := strings.CutPrefix(value, "0x"); found {
		base, value = 16, rest
	}
	parsed, err := strconv.ParseInt(value, base, 32)
	if err != nil {
		return 0
	}
	return int(parsed)
}

// comboLangs lists the languages the tree localizes SWITCH labels in. The
// keyword column is shared, so only labels differ between them.
var comboLangs = []string{
	"en",
	"zh",
}

// convertSwitch maps a SWITCH definition to its presets. The legacy loader takes
// labels from COMBO, the fixed bytes from `keyword:address` parameters, and
// selects a preset by comparing those bytes; DETERMINATION_ADDRESS narrows that
// comparison to one address.
func convertSwitch(entries [][2]string) *install {
	base := resolveValue(entries, "COMBO", "")
	if base == "" {
		return nil
	}
	keywords, baseLabels := splitCombo(base)
	if len(keywords) == 0 {
		return nil
	}
	labels := make([]map[string]string, len(baseLabels))
	for index, label := range baseLabels {
		labels[index] = map[string]string{
			"ja": label,
		}
	}
	for _, lang := range comboLangs {
		localized := resolveValue(entries, "COMBO", lang)
		if localized == "" {
			continue
		}
		langKeywords, langLabels := splitCombo(localized)
		// A language whose keyword column disagrees cannot be mapped onto the
		// presets, so the base labels stand in for it.
		if !slices.Equal(langKeywords, keywords) {
			continue
		}
		for index, label := range langLabels {
			labels[index][lang] = label
		}
	}
	result := &install{
		Determination: resolveValue(entries, "DETERMINATION_ADDRESS", "en"),
	}
	for index, keyword := range keywords {
		option := optionEntry{
			Keyword: keyword,
			Labels:  labels[index],
		}
		for _, entry := range entries {
			key, address, found := strings.Cut(entry[0], ":")
			if !found || key != keyword {
				continue
			}
			option.Writes = append(
				option.Writes,
				preset{
					Address: address,
					Bytes:   entry[1],
				},
			)
		}
		result.Options = append(result.Options, option)
	}
	return result
}

// splitCombo splits a COMBO list into its label and keyword columns.
func splitCombo(value string) ([]string, []string) {
	parts := strings.Split(value, "|")
	keywords := make([]string, 0, len(parts)/2)
	labels := make([]string, 0, len(parts)/2)
	for index := 0; index+1 < len(parts); index += 2 {
		keywords = append(keywords, parts[index+1])
		labels = append(labels, parts[index])
	}
	return keywords, labels
}

func convert(
	names *treeNames,
	dir, path string,
	data []byte,
) (*definition, error) {
	var spell func(string) string
	if names != nil {
		spell = func(name string) string {
			return names.resolve(dir, name)
		}
	}
	entries := parseLegacy(data)
	def := &definition{}
	for _, entry := range entries {
		key, value := entry[0], entry[1]
		if keyword, address, found := strings.Cut(key, ":"); found {
			kind, ok := conditionKinds[keyword]
			if !ok {
				continue
			}
			def.Conditions = append(def.Conditions, condition{
				Kind:    kind,
				Address: sanitizeFGrep(address, spell),
				Bytes:   value,
			})
		}
	}
	def.Type = resolveValue(entries, "TYPE", "en")
	if def.Type == "" {
		return nil, fmt.Errorf("definition without TYPE: %s", path)
	}
	def.Author = resolveValue(entries, "AUTHOR", "en")
	def.Tags = resolveValue(entries, "TAG", "en")
	if install := convertInstall(def.Type, entries, spell); install != nil {
		def.Install = install
	}
	for _, target := range []struct {
		key  string
		into *map[string]string
	}{
		{"NAME", &def.Name},
		{"INFO", &def.Info},
		{"HINT", &def.Hint},
		{"IF_COMMENT", &def.IfComment},
		{"CONFLICT_MESSAGE", &def.ConflictMessage},
	} {
		resolved := map[string]string{}
		if base := resolveValue(entries, target.key, ""); base != "" {
			resolved["ja"] = base
		}
		if en := resolveValue(entries, target.key, "en"); en != "" {
			resolved["en"] = en
		}
		if zh := resolveValue(entries, target.key, "zh"); zh != "" {
			resolved["zh"] = zh
		}
		if len(resolved) > 0 {
			*target.into = resolved
		}
	}
	return def, nil
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(
			os.Stderr,
			"usage: patchconvert <legacy patch2 dir> <output dir>",
		)
		os.Exit(2)
	}
	source, dest := os.Args[1], os.Args[2]
	src, err := os.OpenRoot(source)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() {
		_ = src.Close()
	}()
	if err := os.MkdirAll( // #nosec G703 -- dest is the operator's output argument.
		dest,
		0o700,
	); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dst, err := os.OpenRoot(dest)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() {
		_ = dst.Close()
	}()
	names := newTreeNames(src.FS())
	var converted, copied, skipped int
	err = fs.WalkDir(
		src.FS(),
		".",
		func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel := sanitizePath(name)
			if d.IsDir() {
				return dst.MkdirAll(rel, 0o700)
			}
			base := d.Name()
			if strings.HasPrefix(base, "PATCH_") &&
				strings.HasSuffix(base, ".txt") {
				data, err := src.ReadFile(name)
				if err != nil {
					return err
				}
				def, err := convert(names, path.Dir(rel), rel, data)
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					skipped++
					return nil
				}
				out, err := json.MarshalIndent(def, "", "  ")
				if err != nil {
					return err
				}
				out = append(out, '\n')
				target := strings.TrimSuffix(rel, ".txt") + ".json"
				if err := dst.WriteFile(target, out, 0o600); err != nil {
					return err
				}
				converted++
				return nil
			}
			data, err := src.ReadFile(name)
			if err != nil {
				return err
			}
			if err := dst.WriteFile(rel, data, 0o600); err != nil {
				return err
			}
			copied++
			return nil
		},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf(
		"converted %d definitions, copied %d files, skipped %d\n",
		converted,
		copied,
		skipped,
	)
}
