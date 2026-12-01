// Package appstate persists application-owned state: preference and cache files
// that outlive a window but never describe ROM contents.
package appstate

import (
	"os"
	"path/filepath"
)

// Write replaces one state file after the new contents are written. Each file is
// staged in its own directory and renamed, so a failed write cannot truncate the
// previous contents.
func Write(path string, content []byte) error {
	directory := filepath.Dir(path)
	err := os.MkdirAll(directory, 0o700)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer func() {
		_ = os.Remove(temporary)
	}()
	_, err = file.Write(content)
	if err != nil {
		_ = file.Close()
		return err
	}
	err = file.Close()
	if err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
