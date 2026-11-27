// Command patchconvert converts the pinned legacy patch2 tree into this
// repository's JSON patch definitions under patches/. It reads legacy
// PATCH_*.txt files and copies the remaining payload files unchanged:
//
//	go run ./cmd/patchconvert <legacy patch2 dir> <output patches dir>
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

// install keeps the installer payload: ADDR knobs as structured fields and
// the BIN keyword operations verbatim in file order.
type install struct {
	Address    string      `json:"address,omitempty"`
	DataSize   int         `json:"datasize,omitempty"`
	ValueType  string      `json:"valueType,omitempty"`
	Hex        bool        `json:"hex"`
	Operations []operation `json:"operations,omitempty"`
}

type operation struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// binKeywords are the BIN keyword prefixes kept verbatim, in legacy order.
var binKeywords = []string{
	"BIN", "BINP", "BINAP", "BINF", "UNINSTALL", "CLEAR", "COPY",
	"SLIDE", "TEXT", "TEXTADV", "TEXT_IMPORT", "EXTENDS", "JUMP",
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
// the vendored tree's sanitized names.
func sanitizeFGrep(address string) string {
	match := fgrepPattern.FindStringSubmatch(address)
	if match == nil {
		return address
	}
	return match[1] + " " + sanitizePath(match[2])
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
// markers, first '=' split, and per-language key suffixes.
func parseLegacy(data []byte) [][2]string {
	var entries [][2]string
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
		entries = append(entries, [2]string{key, value})
	}
	return entries
}

func clipComment(line string) string {
	for _, marker := range []string{"{J}", "{U}", "//"} {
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

// resolve picks language values with legacy fallback: an exact suffix, then
// the base key, then English as the second language.
func resolve(entries [][2]string, key, lang string) string {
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
// value knobs as structured fields and, for BIN definitions, keyword operations
// verbatim in file order. Other types keep their parameters for editors this
// build does not implement, so no installer payload is claimed for them.
func convertInstall(definitionType string, entries [][2]string) *install {
	if definitionType != "ADDR" && definitionType != "BIN" {
		return nil
	}
	result := &install{}
	result.Address = resolve(entries, "ADDRESS", "en")
	size, err := strconv.Atoi(resolve(entries, "DATASIZE", "en"))
	if err == nil && size > 0 {
		result.DataSize = size
	}
	result.ValueType = resolve(entries, "ADDRESS_TYPE", "en")
	result.Hex = resolve(entries, "HEX", "en") != "false"
	for _, entry := range entries {
		keyword, _, found := strings.Cut(entry[0], ":")
		if !found {
			continue
		}
		if slices.Contains(binKeywords, keyword) {
			result.Operations = append(
				result.Operations,
				operation{Key: entry[0], Value: entry[1]},
			)
		}
	}
	if result.Address == "" && result.DataSize == 0 && result.ValueType == "" &&
		len(result.Operations) == 0 {
		return nil
	}
	return result
}

func convert(dir, path string, data []byte) (*definition, error) {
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
				Address: sanitizeFGrep(address),
				Bytes:   value,
			})
		}
	}
	def.Type = resolve(entries, "TYPE", "en")
	if def.Type == "" {
		return nil, fmt.Errorf("definition without TYPE: %s", path)
	}
	def.Author = resolve(entries, "AUTHOR", "en")
	def.Tags = resolve(entries, "TAG", "en")
	if install := convertInstall(def.Type, entries); install != nil {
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
		if base := resolve(entries, target.key, ""); base != "" {
			resolved["ja"] = base
		}
		if en := resolve(entries, target.key, "en"); en != "" {
			resolved["en"] = en
		}
		if zh := resolve(entries, target.key, "zh"); zh != "" {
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
	defer func() { _ = src.Close() }()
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
	defer func() { _ = dst.Close() }()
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
				def, err := convert(path.Dir(rel), rel, data)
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
