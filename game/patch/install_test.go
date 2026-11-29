package patch_test

import (
	"bytes"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

func addrDefinition() *patch.Definition {
	return &patch.Definition{
		Path: "FE8U/knob/PATCH_knob.json",
		Dir:  "FE8U/knob",
		Type: "ADDR",
		Install: &patch.Install{
			Address:   "0x200 0x08000204",
			DataSize:  1,
			Hex:       true,
			ValueType: "UNIT",
		},
	}
}

func TestAddrInstallWorkflow(t *testing.T) {
	f := testutil.NewMinimalFE8U()
	s := testutil.Open(t, f)
	before := s.Document.Snapshot()
	editor := s.PatchInstall
	draft, err := editor.NewAddrDraft(addrDefinition())
	if err != nil {
		t.Fatal(err)
	}
	if draft.Size() != 1 || draft.ValueType() != "UNIT" || !draft.Hex() {
		t.Fatal("draft metadata lost")
	}
	if len(draft.Addresses()) != 2 ||
		draft.Addresses()[0] != 0x200 || draft.Addresses()[1] != 0x204 {
		t.Fatal("addresses not resolved", draft.Addresses())
	}
	if draft.Value() != 0 || draft.Modified() {
		t.Fatal("current value lost")
	}
	if err := draft.Set(0x100); !errors.Is(err, edit.ErrValue) {
		t.Fatalf("out-of-range value accepted: %v", err)
	}
	if err := draft.Set(0x7F); err != nil {
		t.Fatal(err)
	}
	if !draft.Modified() {
		t.Fatal("change did not mark the draft modified")
	}
	plan, err := editor.PlanAddrInstall(draft)
	if err != nil {
		t.Fatal(err)
	}
	if s.Document.State().Revision != before.Revision ||
		s.Document.State().Dirty {
		t.Fatal("preview changed document")
	}
	moves := plan.Moves()
	if len(moves) != 2 || moves[0].Address != 0x200 ||
		!bytes.Equal(moves[0].Before, []byte{
			0,
		}) ||
		!bytes.Equal(moves[0].After, []byte{
			0x7F,
		}) {
		t.Fatalf("moves: %+v", moves)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := s.Document.Snapshot()
	if after.Data[0x200] != 0x7F || after.Data[0x204] != 0x7F {
		t.Fatal("install did not write all addresses")
	}
	if !bytes.Equal(before.Data[:0x200], after.Data[:0x200]) ||
		!bytes.Equal(before.Data[0x205:], after.Data[0x205:]) {
		t.Fatal("install changed unrelated bytes")
	}
	if !s.Document.Undo() ||
		!bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
		!s.Document.Redo() ||
		!bytes.Equal(after.Data, s.Document.Snapshot().Data) {
		t.Fatal("install history")
	}
	if err := s.Document.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := editor.NewAddrDraft(addrDefinition())
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Value() != 0x7F {
		t.Fatal("saved install lost the written value")
	}
}

func TestAddrInstallConflictsAndStale(t *testing.T) {
	f := testutil.NewMinimalFE8U()
	s := testutil.Open(t, f)
	editor := s.PatchInstall

	// A target overlapping the confirmed units table is planned for review and
	// applies only after the caller authorizes it.
	draft, err := editor.NewAddrDraft(&patch.Definition{
		Path: "FE8U/knob/PATCH_knob.json",
		Dir:  "FE8U/knob",
		Type: "ADDR",
		Install: &patch.Install{
			Address:  "0x200000",
			DataSize: 1,
			Hex:      true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(1); err != nil {
		t.Fatal(err)
	}
	before := s.Document.Snapshot()
	conflicted, err := editor.PlanAddrInstall(draft)
	if err != nil {
		t.Fatalf("claimed region was not planned: %v", err)
	}
	if len(conflicted.Conflicts()) != 1 {
		t.Fatalf("conflicts: %+v", conflicted.Conflicts())
	}
	if err := editor.ApplyInstall(conflicted); !errors.Is(
		err,
		patch.ErrConflictsPending,
	) {
		t.Fatalf("unauthorized install applied: %v", err)
	}
	if !bytes.Equal(before.Data, s.Document.Snapshot().Data) {
		t.Fatal("unauthorized install changed bytes")
	}
	if err := editor.ApplyAuthorizedInstall(conflicted); err != nil {
		t.Fatal(err)
	}
	if s.Document.Snapshot().Data[0x200000] != 1 {
		t.Fatal("authorized value was not written")
	}
	if !s.Document.Undo() ||
		!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
		t.Fatal("undo did not restore the authorized value")
	}

	// Foreign and stale drafts are rejected.
	other := testutil.Open(t, testutil.NewMinimalFE8U())
	if _, err := other.PatchInstall.PlanAddrInstall(
		draft,
	); !errors.Is(err, rom.ErrStale) {
		t.Fatalf("foreign draft planned: %v", err)
	}
	draft, err = editor.NewAddrDraft(addrDefinition())
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(3); err != nil {
		t.Fatal(err)
	}
	plan, err := editor.PlanAddrInstall(draft)
	if err != nil {
		t.Fatal(err)
	}
	bump, err := editor.NewAddrDraft(addrDefinition())
	if err != nil {
		t.Fatal(err)
	}
	if err := bump.Set(4); err != nil {
		t.Fatal(err)
	}
	bumpPlan, err := editor.PlanAddrInstall(bump)
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(bumpPlan); err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(plan); !errors.Is(err, rom.ErrStale) {
		t.Fatalf("stale plan applied after an edit: %v", err)
	}

	// Unsupported or non-ADDR definitions report instead of writing.
	for _, def := range []*patch.Definition{
		{
			Type: "ADDR",
			Install: &patch.Install{
				Address:  "0x200",
				DataSize: 8,
			},
		},
		{
			Type: "BIN",
			Install: &patch.Install{
				Address: "0x200",
			},
		},
		{
			Type: "ADDR",
		},
		{
			Type: "ADDR",
			Install: &patch.Install{
				Address: "0x99999999",
			},
		},
	} {
		if _, err := editor.NewAddrDraft(def); err == nil {
			t.Fatalf("invalid definition drafted an install: %+v", def.Install)
		}
	}
}

// TestInstallPreviewBoundsLargePlans keeps the displayed move list bounded while
// the commit keeps every write: a large text install plans thousands of writes.
func TestInstallPreviewBoundsLargePlans(t *testing.T) {
	operations := make([]patch.Operation, 0, 200)
	for range 200 {
		operations = append(operations, patch.Operation{
			Key:   "BIN:$FREEAREA",
			Value: "payload.bin",
		})
	}
	document, editor := newBinSession(t, fstest.MapFS{
		"FE8U/test/payload.bin": &fstest.MapFile{
			Data: []byte{
				1,
				2,
				3,
				4,
			},
		},
	}, nil)
	before := document.Snapshot()
	plan, err := editor.PlanBinInstall(binDefinition(operations...))
	if err != nil {
		t.Fatal(err)
	}
	if total := plan.MoveCount(); total != len(operations) {
		t.Fatalf("planned writes: %d", total)
	}
	if shown := len(plan.Moves()); shown >= plan.MoveCount() || shown == 0 {
		t.Fatalf("displayed writes: %d of %d", shown, plan.MoveCount())
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	if grown := len(document.Snapshot().Data) - len(before.Data); grown < len(
		operations,
	) {
		t.Fatalf("appended %d bytes for %d payloads", grown, len(operations))
	}
}
