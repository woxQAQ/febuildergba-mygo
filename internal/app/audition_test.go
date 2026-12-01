package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAuditionKeepsOneRenderingPerContent covers the audition step as a workflow: the
// bytes land in the cache under a name that carries their digest, the desktop is asked
// to open exactly that file, and a second audition of the same rendering reuses it
// instead of filling the directory with copies.
func TestAuditionKeepsOneRenderingPerContent(t *testing.T) {
	dir := t.TempDir()
	var opened []string
	open := func(path string) error {
		opened = append(opened, path)
		return nil
	}
	first := []byte("MThd rendering one")
	if err := auditionInto(dir, "song 003.mid", first, open); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 {
		t.Fatalf("opened = %v", opened)
	}
	if !strings.HasSuffix(opened[0], ".mid") ||
		strings.Contains(filepath.Base(opened[0]), " ") {
		t.Fatalf("name = %q", opened[0])
	}
	if got, err := os.ReadFile(
		opened[0],
	); err != nil ||
		string(got) != string(first) {
		t.Fatalf("written = %q, %v", got, err)
	}
	if err := auditionInto(dir, "song 003.mid", first, open); err != nil {
		t.Fatal(err)
	}
	if opened[0] != opened[1] {
		t.Fatalf("the same rendering was written twice: %v", opened)
	}
	if entries := readDir(t, dir); len(entries) != 1 {
		t.Fatalf("files = %v", entries)
	}
	// An edited song renders differently, so it must not play the stale file.
	if err := auditionInto(
		dir,
		"song 003.mid",
		append(first, '!'),
		open,
	); err != nil {
		t.Fatal(err)
	}
	if opened[2] == opened[0] {
		t.Fatal("an edited song reused the previous rendering")
	}
	if entries := readDir(t, dir); len(entries) != 2 {
		t.Fatalf("files = %v", entries)
	}
	// Nothing to play is reported rather than opening an empty file.
	if err := auditionInto(dir, "song 003.mid", nil, open); !errors.Is(
		err,
		errEmptyAudition,
	) {
		t.Fatalf("empty rendering = %v", err)
	}
	if len(opened) != 3 {
		t.Fatalf("an empty rendering reached the player: %v", opened)
	}
}

// TestSafeStemKeepsTheNamePlain covers the characters a suggested name may carry: the
// player receives a file name, not one the shell would have to quote.
func TestSafeStemKeepsTheNamePlain(t *testing.T) {
	for _, name := range []string{"song 003.mid", "../song 003.mid", "曲 003.mid"} {
		stem := safeStem(name)
		if strings.ContainsAny(stem, " /\\.") {
			t.Fatalf("stem %q from %q", stem, name)
		}
	}
	if safeStem("") != "song" {
		t.Fatalf("empty name = %q", safeStem(""))
	}
}

func readDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}
