package patch_test

import (
	"bytes"
	"testing"
	"testing/fstest"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/game/patch/ea"
)

// eaDefinition builds an EA definition whose payload lives beside it.
func eaDefinition(payload string) *patch.Definition {
	return &patch.Definition{
		Path: "FE8U/test/PATCH_ea.json",
		Dir:  "FE8U/test",
		Type: "EA",
		Install: &patch.Install{
			Payload: payload,
		},
	}
}

func TestEAInstallAppendsAndWritesInPlace(t *testing.T) {
	document, editor := newBinSession(t, fstest.MapFS{
		"FE8U/test/Installer.event": &fstest.MapFile{
			Data: []byte(`
PUSH
ORG 0x300000
BYTE 0x0A 0x0B
POP
jumpToHack(Routine)
ALIGN 4
Routine:
BYTE 0x70 0x47
`),
		},
	}, nil)
	before := document.Snapshot()
	plan, err := editor.PlanEAInstall(eaDefinition("Installer.event"))
	if err != nil {
		t.Fatal(err)
	}
	if revision := document.State().Revision; revision != before.Revision {
		t.Fatal("preview changed the document")
	}
	moves := plan.Moves()
	if len(moves) != 4 {
		t.Fatalf("moves: %+v", moves)
	}
	fixed := moves[0]
	if fixed.Appended || fixed.Address != 0x300000 ||
		!bytes.Equal(fixed.After, []byte{
			0x0A,
			0x0B,
		}) {
		t.Fatalf("in-place move: %+v", fixed)
	}
	start := (len(before.Data) + 3) &^ 3
	hook := moves[1]
	if !hook.Appended || hook.Address != start ||
		!bytes.Equal(hook.After, []byte{
			0x00,
			0x4B,
			0x18,
			0x47,
		}) {
		t.Fatalf("hook move: %+v", hook)
	}
	pointer := moves[2]
	// The hook branches to the routine one byte past its own start, so the
	// pointer carries the ROM base and the Thumb bit the macro adds.
	target := 0x08000000 | (start + 8) | 1
	if !pointer.Appended || pointer.Address != start+4 ||
		!bytes.Equal(pointer.After, pointerBytes(target)) {
		t.Fatalf("pointer move: %+v want %08X", pointer, target)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	if !bytes.Equal(after.Data[0x300000:0x300002], []byte{
		0x0A,
		0x0B,
	}) {
		t.Fatal("fixed bytes were not written")
	}
	if len(after.Data) != start+10 {
		t.Fatalf("length: %d want %d", len(after.Data), start+10)
	}
	if !bytes.Equal(
		after.Data[start:start+4],
		[]byte{
			0x00,
			0x4B,
			0x18,
			0x47,
		},
	) ||
		!bytes.Equal(after.Data[start+8:], []byte{
			0x70,
			0x47,
		}) {
		t.Fatalf("appended payload: %X", after.Data[start:])
	}
	if !document.Undo() || !bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the file size and bytes")
	}
}

// pointerBytes spells a 32-bit address in the order a GBA stores it.
func pointerBytes(value int) []byte {
	data := make([]byte, 4)
	for index := range 4 {
		data[index] = byte( // #nosec G115 -- one byte per step.
			value >> (8 * index),
		)
	}
	return data
}

func TestEAInstallNeedsAuthorizationForConfirmedData(t *testing.T) {
	document, editor := newBinSession(t, fstest.MapFS{
		"FE8U/test/Installer.event": &fstest.MapFile{
			Data: []byte(`
ORG 0x300000
BYTE 0x11 0x22
`),
		},
	}, claimingProtection("units", 0x300000, 0x300004))
	before := document.Snapshot()
	plan, err := editor.PlanEAInstall(eaDefinition("Installer.event"))
	if err != nil {
		t.Fatalf("claimed region was not planned: %v", err)
	}
	if conflicts := plan.Conflicts(); len(conflicts) != 1 ||
		conflicts[0].Resource != "units" {
		t.Fatalf("conflicts: %+v", conflicts)
	}
	if err := editor.ApplyInstall(
		plan,
	); fault.CodeOf(
		err,
	) != patch.ErrConflictsPending {
		t.Fatalf("unauthorized apply: %v", err)
	}
	if !bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("unauthorized apply changed the document")
	}
	if err := editor.ApplyAuthorizedInstall(plan); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(
		document.Snapshot().Data[0x300000:0x300002],
		[]byte{
			0x11,
			0x22,
		},
	) {
		t.Fatal("authorized apply did not write")
	}
	if !document.Undo() || !bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the authorized install")
	}
}

func TestEAInstallReportsAssemblyFailure(t *testing.T) {
	_, editor := newBinSession(t, fstest.MapFS{
		"FE8U/test/Installer.event": &fstest.MapFile{
			Data: []byte(`
ORG 0x300000
callHack_r3(Routine)
`),
		},
	}, nil)
	_, err := editor.PlanEAInstall(eaDefinition("Installer.event"))
	if fault.CodeOf(err) != ea.ErrUnsupported {
		t.Fatalf("unsupported macro: %v", err)
	}
}

func TestEAInstallNeedsPayload(t *testing.T) {
	_, editor := newBinSession(t, fstest.MapFS{}, nil)
	definition := eaDefinition("")
	if _, err := editor.PlanEAInstall(
		definition,
	); fault.CodeOf(
		err,
	) != patch.ErrInstall {
		t.Fatalf("missing payload: %v", err)
	}
}
