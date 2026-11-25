package patch

import (
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// ErrCatalog marks an unusable patch directory.
var ErrCatalog = fault.Code{
	ID:   "game.invalid_patch_catalog",
	Kind: fault.NotFound,
}

// Catalog is the scanned definitions of one game-version directory inside a
// filesystem (the bundled patch tree).
type Catalog struct {
	FS          fs.FS
	Dir         string
	Definitions []*Definition
	// Unreadable files keep their parse errors, bounded and in path order.
	Errors []error
}

const maxCatalogErrors = 16

// Scan reads `PATCH_*.json` definitions recursively below dir in fsys. The
// directory must exist; unreadable or typeless files are reported and
// skipped.
func Scan(fsys fs.FS, dir string) (result Catalog, err error) {
	defer func() {
		err = fault.Wrap(err, "game.scan_patches", fault.Context{Path: dir})
	}()
	result.FS, result.Dir = fsys, dir
	if _, err := fs.Stat(fsys, dir); err != nil {
		return result, err
	}
	var paths []string
	err = fs.WalkDir(
		fsys,
		dir,
		func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasPrefix(d.Name(), "PATCH_") ||
				!strings.HasSuffix(d.Name(), ".json") {
				return nil
			}
			paths = append(paths, name)
			return nil
		},
	)
	if err != nil {
		return result, err
	}
	sort.Strings(paths)
	for _, name := range paths {
		data, err := fs.ReadFile(fsys, name)
		if err == nil {
			var def *Definition
			def, err = Parse(path.Dir(name), name, data)
			if err == nil {
				result.Definitions = append(result.Definitions, def)
				continue
			}
		}
		if len(result.Errors) < maxCatalogErrors {
			result.Errors = append(result.Errors, fault.Wrap(
				err,
				"game.scan_patch_file",
				fault.Context{Path: name},
			))
		}
	}
	return result, nil
}
