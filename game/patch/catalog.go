package patch

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// ErrCatalog marks an unusable patch directory.
var ErrCatalog = fault.Code{
	ID:   "game.invalid_patch_catalog",
	Kind: fault.NotFound,
}

// Catalog is the scanned definitions of one game-version directory.
type Catalog struct {
	Dir         string
	Definitions []*Definition
	// Unreadable files keep their parse errors, bounded and in path order.
	Errors []error
}

const maxCatalogErrors = 16

// Scan reads one game-version patch directory recursively for `PATCH_*.txt`
// definitions. A missing directory is an error; unreadable or typeless files
// are reported and skipped. All reads stay inside the directory.
func Scan(dir string) (result Catalog, err error) {
	defer func() {
		err = fault.Wrap(err, "game.scan_patches", fault.Context{Path: dir})
	}()
	result.Dir = dir
	root, err := os.OpenRoot(dir)
	if err != nil {
		return result, err
	}
	defer func() { _ = root.Close() }()
	var paths []string
	err = fs.WalkDir(
		root.FS(),
		".",
		func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasPrefix(d.Name(), "PATCH_") ||
				!strings.HasSuffix(d.Name(), ".txt") {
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
	for _, path := range paths {
		data, err := root.ReadFile(path)
		if err == nil {
			var def *Definition
			def, err = Parse(dir, filepath.Join(dir, path), data)
			if err == nil {
				result.Definitions = append(result.Definitions, def)
				continue
			}
		}
		if len(result.Errors) < maxCatalogErrors {
			result.Errors = append(result.Errors, fault.Wrap(
				err,
				"game.scan_patch_file",
				fault.Context{Path: path},
			))
		}
	}
	return result, nil
}
