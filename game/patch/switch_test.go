package patch_test

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// switchTarget is the first address the synthetic SWITCH definitions write.
const switchTarget = 0x300000

// newSwitchSession opens a synthetic ROM whose bytes at switchTarget are seeded,
// so a draft can find an already-installed preset.
func newSwitchSession(
	t *testing.T,
	seed []byte,
	protect func([]byte, romwrite.Owner, romwrite.Range) error,
) (*rom.Document, *patch.Editor) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.gba")
	fixture := testutil.NewMinimalFE8U()
	if len(seed) > 0 {
		fixture.WriteAt(switchTarget, seed)
	}
	if err := fixture.Save(path); err != nil {
		t.Fatal(err)
	}
	document, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if protect == nil {
		protect = func([]byte, romwrite.Owner, romwrite.Range) error {
			return nil
		}
	}
	editor := patch.NewEditor(
		edit.New(document, func([]byte) bool {
			return true
		}),
		patch.Catalog{
			FS: patch.Bundled(),
		},
		patch.Source{
			ProtectRange: protect,
		},
		testutil.TextVersions[0].Format(),
	)
	return document, editor
}

// claimingProtection reports a claim conflict for writes overlapping the region,
// standing in for the session's confirmed-resource guard.
func claimingProtection(
	resource string,
	start, end int,
) func([]byte, romwrite.Owner, romwrite.Range) error {
	return func(
		_ []byte,
		_ romwrite.Owner,
		region romwrite.Range,
	) error {
		if region.Start >= end || region.End <= start {
			return nil
		}
		return fault.New(
			romwrite.ErrClaim,
			"space.check_range_write",
			fault.Context{
				Resource: resource,
				Range: &fault.Range{
					Offset: start,
					Length: end - start,
				},
			},
			nil,
		)
	}
}

// switchDefinition builds a SWITCH definition from preset pairs.
func switchDefinition(
	determination string,
	options ...patch.Option,
) *patch.Definition {
	return &patch.Definition{
		Path: "FE8U/test/PATCH_switch.json",
		Dir:  "FE8U/test",
		Type: "SWITCH",
		Install: &patch.Install{
			Options:       options,
			Determination: determination,
		},
	}
}

func TestSwitchDraftMarksInstalledPreset(t *testing.T) {
	definition := switchDefinition(
		"0x300000",
		patch.Option{
			Keyword: "OFF",
			Labels: map[string]string{
				"ja": "Default",
				"en": "Default",
				"zh": "默认",
			},
			Writes: []patch.Preset{
				{
					Address: "0x300000",
					Bytes:   "0x00 0x0C",
				},
			},
		},
		patch.Option{
			Keyword: "FIX",
			Labels: map[string]string{
				"ja": "Fix 2倍",
				"en": "Fix 2x",
				"zh": "固定 2 倍",
			},
			Writes: []patch.Preset{
				{
					Address: "0x300000",
					Bytes:   "0xC0 0x0B",
				},
			},
		},
	)
	document, editor := newSwitchSession(t, []byte{
		0xC0,
		0x0B,
	}, nil)
	draft, err := editor.NewSwitchDraft(definition)
	if err != nil {
		t.Fatal(err)
	}
	if draft.Selected() != 1 || draft.Modified() {
		t.Fatalf("selected %d modified %v", draft.Selected(), draft.Modified())
	}
	options := draft.Options()
	if len(options) != 2 || options[0].LabelText("zh") != "默认" ||
		options[1].LabelText("en") != "Fix 2x" {
		t.Fatalf("options: %+v", options)
	}
	if err := draft.Set(2); !errors.Is(err, edit.ErrValue) {
		t.Fatalf("out-of-range selection: %v", err)
	}
	if err := draft.Set(0); err != nil {
		t.Fatal(err)
	}
	before := document.Snapshot()
	plan, err := editor.PlanSwitchInstall(draft)
	if err != nil {
		t.Fatal(err)
	}
	if revision := document.State().Revision; revision != before.Revision {
		t.Fatal("preview changed the document")
	}
	moves := plan.Moves()
	if len(moves) != 1 || moves[0].Address != switchTarget ||
		!bytes.Equal(moves[0].Before, []byte{
			0xC0,
			0x0B,
		}) ||
		!bytes.Equal(moves[0].After, []byte{
			0x00,
			0x0C,
		}) {
		t.Fatalf("moves: %+v", moves)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	if !bytes.Equal(
		after.Data[switchTarget:switchTarget+2],
		[]byte{
			0x00,
			0x0C,
		},
	) {
		t.Fatal("selected preset was not written")
	}
	if !document.Undo() || !bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the previous preset")
	}
}

// TestSwitchDeterminationDecidesSelection covers both comparison rules: without
// a determination address every write of a preset takes part, and with one only
// the writes there do, leaving the last matching preset selected.
func TestSwitchDeterminationDecidesSelection(t *testing.T) {
	options := func(second string) []patch.Option {
		return []patch.Option{
			{
				Keyword: "OFF",
				Writes: []patch.Preset{
					{
						Address: "0x300000",
						Bytes:   "0x01 0x02",
					},
					{
						Address: "0x300100",
						Bytes:   second,
					},
				},
			},
			{
				Keyword: "FIX",
				Writes: []patch.Preset{
					{
						Address: "0x300000",
						Bytes:   "0x01 0x02",
					},
					{
						Address: "0x300100",
						Bytes:   "0x04",
					},
				},
			},
		}
	}
	seed := []byte{
		0x01,
		0x02,
	}
	_, editor := newSwitchSession(t, seed, nil)
	// The seeded ROM holds OFF's second write, so all of OFF's writes match and
	// FIX does not.
	all, err := editor.NewSwitchDraft(switchDefinition("", options("0x03")...))
	if err != nil {
		t.Fatal(err)
	}
	if all.Selected() != 0 || all.Modified() {
		t.Fatalf("comparison over all writes selected %d", all.Selected())
	}
	// Both presets agree at the determination address, so the later one wins.
	narrowed, err := editor.NewSwitchDraft(
		switchDefinition("0x300000", options("0x03")...),
	)
	if err != nil {
		t.Fatal(err)
	}
	if narrowed.Selected() != 1 || narrowed.Modified() {
		t.Fatalf("determination address selected %d", narrowed.Selected())
	}
}

func TestSwitchPlanRequiresAuthorization(t *testing.T) {
	definition := switchDefinition(
		"0x300000",
		patch.Option{
			Keyword: "OFF",
			Writes: []patch.Preset{
				{
					Address: "0x300000",
					Bytes:   "0x00 0x0C",
				},
			},
		},
		patch.Option{
			Keyword: "FIX",
			Writes: []patch.Preset{
				{
					Address: "0x300000",
					Bytes:   "0xC0 0x0B",
				},
			},
		},
	)
	document, editor := newSwitchSession(t, nil, claimingProtection(
		"units",
		switchTarget,
		switchTarget+4,
	))
	draft, err := editor.NewSwitchDraft(definition)
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(1); err != nil {
		t.Fatal(err)
	}
	before := document.Snapshot()
	conflicted, err := editor.PlanSwitchInstall(draft)
	if err != nil {
		t.Fatalf("claimed region was not planned: %v", err)
	}
	conflicts := conflicted.Conflicts()
	if len(conflicts) != 1 || conflicts[0].Resource != "units" ||
		conflicts[0].Range.Start != switchTarget ||
		conflicts[0].Range.End != switchTarget+4 {
		t.Fatalf("conflicts: %+v", conflicts)
	}
	err = editor.ApplyInstall(conflicted)
	if fault.CodeOf(err) != patch.ErrConflictsPending {
		t.Fatalf("unauthorized apply: %v", err)
	}
	if !bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("unauthorized apply changed the document")
	}
	if err := editor.ApplyAuthorizedInstall(conflicted); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	if !bytes.Equal(
		after.Data[switchTarget:switchTarget+2],
		[]byte{
			0xC0,
			0x0B,
		},
	) {
		t.Fatal("authorized apply did not write the preset")
	}
	if !document.Undo() || !bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the authorized install")
	}
}

func TestSwitchPresetWithoutWritesCannotInstall(t *testing.T) {
	definition := switchDefinition(
		"",
		patch.Option{
			Keyword: "OFFF",
		},
		patch.Option{
			Keyword: "FIX",
			Writes: []patch.Preset{
				{
					Address: "0x300000",
					Bytes:   "0x71 0x49",
				},
			},
		},
	)
	// The seeded ROM already holds FIX, so the empty preset becomes a selectable
	// change that cannot be installed.
	_, editor := newSwitchSession(t, []byte{
		0x71,
		0x49,
	}, nil)
	draft, err := editor.NewSwitchDraft(definition)
	if err != nil {
		t.Fatal(err)
	}
	if len(draft.Options()) != 2 || draft.Selected() != 1 {
		t.Fatalf(
			"options %d selected %d",
			len(draft.Options()),
			draft.Selected(),
		)
	}
	if err := draft.Set(0); err != nil {
		t.Fatal(err)
	}
	if _, err := editor.PlanSwitchInstall(draft); err == nil ||
		fault.CodeOf(err).ID != "game.invalid_patch_install" {
		t.Fatalf("empty preset planned: %v", err)
	}
}

func TestSwitchDraftRejectsForeignTargets(t *testing.T) {
	definition := switchDefinition(
		"",
		patch.Option{
			Keyword: "OFF",
			Writes: []patch.Preset{
				{
					Address: "0x1000000",
					Bytes:   "0x00",
				},
			},
		},
	)
	_, editor := newSwitchSession(t, nil, nil)
	if _, err := editor.NewSwitchDraft(definition); err == nil ||
		fault.CodeOf(err) != patch.ErrAddress {
		t.Fatalf("out-of-range preset: %v", err)
	}
}
