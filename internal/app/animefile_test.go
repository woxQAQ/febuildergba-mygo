package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
)

// TestWriteAnimationFilesWritesTheScriptAndItsImages covers the export's file step: the script goes
// where the operator pointed, and each image lands beside it under the name the script uses.
func TestWriteAnimationFilesWritesTheScriptAndItsImages(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lorm.txt")
	err := writeAnimationFiles(path, []byte("0 p- lorm_000.png\n"), []pages.NamedFile{
		{
			Name:    "lorm_000.png",
			Content: []byte("png-one"),
		},
		{
			Name:    "lorm_001.png",
			Content: []byte("png-two"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(script) != "0 p- lorm_000.png\n" {
		t.Fatalf("script = %q", script)
	}
	for name, want := range map[string]string{
		"lorm_000.png": "png-one",
		"lorm_001.png": "png-two",
	} {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(content) != want {
			t.Fatalf("%s = %q", name, content)
		}
	}
	// A rendering that produced nothing is refused rather than leaving an empty script behind.
	if err := writeAnimationFiles(
		filepath.Join(dir, "empty.txt"),
		nil,
		nil,
	); !errors.Is(err, ErrExportEmpty) {
		t.Fatalf("empty script = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "empty.txt")); !os.IsNotExist(err) {
		t.Fatal("an empty script was written")
	}
}
