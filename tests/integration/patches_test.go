//go:build integration

package integration

import (
	"bytes"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
)

// The bundled catalog converted from the pinned legacy patch2 tree is the
// source; ROM inputs are discovered dynamically and no specific patch or
// status distribution is assumed.
func evaluatePatches(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	if len(catalog.Definitions) == 0 {
		t.Skip("empty legacy patch catalog")
	}
	data := s.Document.Snapshot().Data
	counts := map[patch.Status]int{}
	evals := make([]patch.Evaluation, len(catalog.Definitions))
	for i, definition := range catalog.Definitions {
		evals[i] = catalog.Evaluate(data, definition)
		counts[evals[i].Status]++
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
	// Detection candidates resolve failing prerequisites to the definitions
	// whose install detection covers the same resolved address and bytes.
	index := catalog.DetectionIndex(data)
	linked := 0
	for i, definition := range catalog.Definitions {
		if evals[i].Status != patch.StatusMissing {
			continue
		}
		for _, result := range catalog.EvaluateConditions(data, definition) {
			if result.Matched || result.Err != nil {
				continue
			}
			switch result.Condition.Kind {
			case patch.ConditionIf, patch.ConditionIfNot, patch.ConditionPatchedIfNot:
			default:
				continue
			}
			key := patch.DetectionKey{
				Address: result.Resolved,
				Bytes:   string(result.Condition.Bytes),
			}
			for _, candidate := range index[key] {
				if candidate == i {
					t.Fatal("definition is its own prerequisite candidate")
				}
				linked++
			}
		}
	}
	t.Logf("prerequisite links=%d", linked)
	// Evaluation is pure on the snapshot: undo and reopen change nothing.
	s.Document.Save()
	reopened, err := game.Open(s.Document.State().Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, definition := range catalog.Definitions {
		again := catalog.Evaluate(reopened.Document.Snapshot().Data, definition)
		first := catalog.Evaluate(data, definition)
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

// installPatches applies one installable ADDR definition dynamically chosen
// from the bundled catalog, then verifies bytes, history and status flip.
func installPatches(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	apply := func(definition *patch.Definition) bool {
		draft, err := editor.NewAddrDraft(definition)
		if err != nil {
			return false
		}
		value := draft.Value() ^ 1
		if err := draft.Set(value); err != nil {
			return false
		}
		before := s.Document.Snapshot()
		plan, err := editor.PlanAddrInstall(draft)
		if err != nil {
			return false
		}
		moves := plan.Moves()
		if len(moves) == 0 {
			return false
		}
		if err := editor.ApplyInstall(plan); err != nil {
			t.Fatal(err)
		}
		after := s.Document.Snapshot()
		for _, move := range moves {
			if !bytes.Equal(
				move.After,
				after.Data[move.Address:move.Address+len(move.After)],
			) {
				t.Fatalf("install did not write 0x%X", move.Address)
			}
		}
		reopened := historyAndReopen(t, s, before)
		data := reopened.Document.Snapshot().Data
		detect := false
		for _, condition := range definition.Conditions {
			if condition.Kind == patch.ConditionPatched {
				detect = true
			}
		}
		got := catalog.Evaluate(data, definition)
		if detect && got.Status != patch.StatusInstalled {
			t.Fatalf(
				"definition %s not installed after install: %v",
				definition.Path,
				got.Status,
			)
		}
		t.Logf("installed %s at %d address(es), status=%v", definition.Path, len(moves), got.Status)
		return true
	}
	for _, definition := range catalog.Definitions {
		if definition.Type != "ADDR" || definition.Install == nil {
			continue
		}
		detect := false
		for _, condition := range definition.Conditions {
			if condition.Kind == patch.ConditionPatched {
				detect = true
			}
		}
		if detect && apply(definition) {
			return
		}
	}
	for _, definition := range catalog.Definitions {
		if definition.Type != "ADDR" || definition.Install == nil {
			continue
		}
		if apply(definition) {
			return
		}
	}
	t.Skip("no applicable ADDR definition for this ROM")
}
