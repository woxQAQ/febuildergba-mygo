package ea

import (
	"io/fs"
	"path"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// maxIncludeDepth bounds nested includes so a cycle fails instead of looping.
const maxIncludeDepth = 32

// instr is one statement after macro expansion. op is the directive name in
// upper case, or an empty op for a label.
type instr struct {
	op   string
	name string
	args []string
	pos  Pos
	// version indexes the macro values in force at this statement, so a
	// definition only affects the statements below it.
	version int
}

// macro is one #define. A quoted body holds statements; any other body is a
// replacement text the expression evaluator resolves.
type macro struct {
	params []string
	body   string
	quoted bool
}

// preprocessor expands one payload into statements: it reads includes, tracks
// the macros in force and expands the ones that stand for statements.
type preprocessor struct {
	fsys   fs.FS
	macros map[string]macro
	// values is the macro table in force; history keeps every earlier table so
	// a statement resolves the macros written above it.
	values  map[string]string
	history []map[string]string
	out     []instr
	stack   []string
	cond    []condFrame
}

// lowerNames keys macros by lower case, as the preprocessor resolves them.
func lowerNames(values map[string]string) map[string]string {
	lowered := make(map[string]string, len(values))
	for name, value := range values {
		lowered[strings.ToLower(name)] = value
	}
	return lowered
}

// readSource returns the file text with Unix line endings.
func (p *preprocessor) readSource(pos Pos) (string, error) {
	data, err := fs.ReadFile(p.fsys, pos.File)
	if err != nil {
		return "", fault.New(
			ErrMissing,
			"ea.read_source",
			fault.Context{
				Path: pos.File,
			},
			err,
		)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	// Sources in the tree start with a byte-order mark that is not part of the
	// first statement.
	text = strings.TrimPrefix(text, "\ufeff")
	return text, nil
}

// resolve finds a referenced file beside the source, then in the payload root.
// Names in the tree mix separators and case, so both are normalised.
func (p *preprocessor) resolve(pos Pos, name string) (string, error) {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	candidates := []string{
		path.Join(path.Dir(pos.File), name),
	}
	if len(p.stack) > 0 {
		candidates = append(candidates, path.Join(path.Dir(p.stack[0]), name))
	}
	for _, candidate := range candidates {
		cleaned := path.Clean(candidate)
		if cleaned == "" || cleaned == "." || strings.HasPrefix(cleaned, "..") {
			continue
		}
		if entry, err := fs.Stat(
			p.fsys,
			cleaned,
		); err == nil &&
			!entry.IsDir() {
			return cleaned, nil
		}
		if resolved, ok := caseInsensitive(p.fsys, cleaned); ok {
			return resolved, nil
		}
	}
	return "", fault.New(
		ErrMissing,
		"ea.resolve_source",
		fault.Context{
			Path:  pos.File,
			Field: name,
		},
		nil,
	)
}

// caseInsensitive resolves path segment by segment, preferring an exact match.
func caseInsensitive(fsys fs.FS, name string) (string, bool) {
	segments := strings.Split(name, "/")
	resolved := make([]string, 0, len(segments))
	for _, segment := range segments {
		candidate := segment
		if len(resolved) > 0 {
			candidate = strings.Join(resolved, "/") + "/" + segment
		}
		if _, err := fs.Stat(fsys, candidate); err == nil {
			resolved = append(resolved, segment)
			continue
		}
		dir := "."
		if len(resolved) > 0 {
			dir = strings.Join(resolved, "/")
		}
		entries, err := fs.ReadDir(fsys, dir)
		if err != nil {
			return "", false
		}
		found := ""
		for _, entry := range entries {
			if strings.EqualFold(entry.Name(), segment) {
				found = entry.Name()
				break
			}
		}
		if found == "" {
			return "", false
		}
		resolved = append(resolved, found)
	}
	return strings.Join(resolved, "/"), true
}
