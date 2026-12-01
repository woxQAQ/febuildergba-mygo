package appstate_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/internal/appstate"
)

func TestDeveloperROMRestoreWorkflow(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache", "dev-session.json")
	first := filepath.Join(root, "first ROM.gba")
	second := filepath.Join(root, "second.gba")
	for _, path := range []string{
		first,
		second,
	} {
		if err := os.WriteFile(
			path,
			[]byte("untouched ROM"),
			0o600,
		); err != nil {
			t.Fatal(err)
		}
	}
	session := appstate.New(cache, true)
	if paths, err := session.StartupPaths(nil); err != nil || len(paths) != 0 {
		t.Fatal("first launch restore", paths, err)
	}
	snapshot := []string{
		second,
		first,
		first,
	}
	session.Remember(snapshot)
	snapshot[0] = "changed caller slice"
	session.Close()
	reopened := appstate.New(cache, true)
	paths, err := reopened.StartupPaths(nil)
	if err != nil || !slices.Equal(paths, []string{
		first,
		second,
	}) {
		t.Fatal("rebuild lost remembered paths", paths, err)
	}
	explicit := []string{
		second,
	}
	chosen, err := reopened.StartupPaths(explicit)
	if err != nil || !slices.Equal(chosen, explicit) {
		t.Fatal("explicit ROM did not override restore")
	}
	for range 30 {
		reopened.Remember([]string{
			first,
		})
	}
	reopened.Remember([]string{
		second,
	})
	reopened.Close()
	latest := appstate.New(cache, true)
	paths, err = latest.StartupPaths(nil)
	if err != nil || !slices.Equal(paths, []string{
		second,
	}) {
		t.Fatal("writer did not retain latest snapshot", paths, err)
	}
	latest.Close()
	for _, path := range []string{
		first,
		second,
	} {
		content, err := os.ReadFile(path)
		if err != nil || string(content) != "untouched ROM" {
			t.Fatal("remembering paths wrote ROM")
		}
	}
	productionPath := filepath.Join(root, "production", "dev-session.json")
	disabled := appstate.New(productionPath, false)
	disabled.Remember([]string{
		first,
	})
	if paths, err := disabled.StartupPaths(nil); err != nil || len(paths) != 0 {
		t.Fatal("production restored dev state")
	}
	if paths, err := disabled.StartupPaths(
		explicit,
	); err != nil ||
		!slices.Equal(paths, explicit) {
		t.Fatal("production explicit paths")
	}
	disabled.Close()
	if _, err := os.Stat(productionPath); !os.IsNotExist(err) {
		t.Fatal("production wrote developer cache")
	}
	if err := os.WriteFile(
		cache,
		[]byte("incomplete JSON"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	damaged := appstate.New(cache, true)
	if _, err := damaged.StartupPaths(nil); err == nil {
		t.Fatal("damaged session silently accepted")
	}
	if paths, err := damaged.StartupPaths(
		explicit,
	); err != nil ||
		!slices.Equal(paths, explicit) {
		t.Fatal("damaged cache prevented explicit open")
	}
	damaged.Remember(explicit)
	damaged.Close()
	recovered := appstate.New(cache, true)
	paths, err = recovered.StartupPaths(nil)
	recovered.Close()
	if err != nil || !slices.Equal(paths, explicit) {
		t.Fatal("successful open did not replace damaged cache")
	}
}
