//go:build integration

package integration

import (
	"path/filepath"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
)

// The pinned legacy patch2 tree is the catalog source; ROM inputs are
// discovered dynamically and no specific patch or status distribution is
// assumed.
func evaluatePatches(t *testing.T, s *game.Session) {
	dir := filepath.Join(
		"..", "..", "FEBuilderGBA", "FEBuilderGBA", "bin", "Debug",
		"config", "patch2", s.Version(),
	)
	catalog, err := patch.Scan(dir)
	if err != nil {
		t.Skipf("no legacy patch catalog for %s: %v", s.Version(), err)
	}
	if len(catalog.Definitions) == 0 {
		t.Skip("empty legacy patch catalog")
	}
	data := s.Document.Snapshot().Data
	counts := map[patch.Status]int{}
	for _, definition := range catalog.Definitions {
		evaluation := patch.Evaluate(data, definition)
		counts[evaluation.Status]++
	}
	if counts[patch.StatusReady]+counts[patch.StatusInstalled] == 0 {
		t.Fatal("no installable definitions evaluated")
	}
	t.Logf(
		"definitions=%d parseErrors=%d ready=%d installed=%d conflict=%d missing=%d unknown=%d",
		len(catalog.Definitions),
		len(catalog.Errors),
		counts[patch.StatusReady],
		counts[patch.StatusInstalled],
		counts[patch.StatusConflict],
		counts[patch.StatusMissing],
		counts[patch.StatusUnknown],
	)
	// Evaluation is pure on the snapshot: undo and reopen change nothing.
	s.Document.Save()
	reopened, err := game.Open(s.Document.State().Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, definition := range catalog.Definitions {
		again := patch.Evaluate(reopened.Document.Snapshot().Data, definition)
		first := patch.Evaluate(data, definition)
		if again.Status != first.Status || again.Detail != first.Detail {
			t.Fatalf(
				"status for %s changed across reopen: %v → %v",
				definition.Path,
				first.Status,
				again.Status,
			)
		}
	}
}
