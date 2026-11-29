package patch_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// newBinSession opens a synthetic ROM with an installer catalog rooted at a
// test filesystem. The protection callback stands in for the session's
// confirmed-resource guard.
func newBinSession(
	t *testing.T,
	fsys fs.FS,
	protect func([]byte, romwrite.Owner, romwrite.Range) error,
) (*rom.Document, *patch.Editor) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.gba")
	if err := testutil.NewMinimalFE8U().Save(path); err != nil {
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
	context := edit.New(document, func([]byte) bool {
		return true
	})
	editor := patch.NewEditor(
		context,
		patch.Catalog{
			FS: fsys,
		},
		patch.Source{
			ProtectRange: protect,
		},
		testutil.TextVersions[0].Format(),
	)
	return document, editor
}

func binDefinition(operations ...patch.Operation) *patch.Definition {
	return &patch.Definition{
		Path: "FE8U/test/PATCH_test.json",
		Dir:  "FE8U/test",
		Type: "BIN",
		Install: &patch.Install{
			Operations: operations,
		},
	}
}

func TestBinInstallFixedAndFreeArea(t *testing.T) {
	fixed := []byte{
		0xAA,
		0xBB,
		0xCC,
	}
	free := []byte{
		1,
		2,
		3,
		4,
		5,
	}
	document, editor := newBinSession(t, fstest.MapFS{
		"FE8U/test/fixed.bin": &fstest.MapFile{
			Data: fixed,
		},
		"FE8U/test/free.bin": &fstest.MapFile{
			Data: free,
		},
	}, nil)
	before := document.Snapshot()
	definition := binDefinition(
		patch.Operation{
			Key:   "BIN:0x300000",
			Value: "fixed.bin",
		},
		patch.Operation{
			Key:   "BINF:$FREEAREA:1",
			Value: "free.bin",
		},
	)
	plan, err := editor.PlanBinInstall(definition)
	if err != nil {
		t.Fatal(err)
	}
	if revision := document.State().Revision; revision != before.Revision {
		t.Fatal("preview changed the document")
	}
	moves := plan.Moves()
	if len(moves) != 2 {
		t.Fatalf("moves: %+v", moves)
	}
	fixedMove := moves[0]
	if fixedMove.Appended || fixedMove.Address != 0x300000 ||
		fixedMove.Size != len(fixed) ||
		!bytes.Equal(fixedMove.Before, []byte{
			0,
			0,
			0,
		}) ||
		!bytes.Equal(fixedMove.After, fixed) {
		t.Fatalf("fixed move: %+v", fixedMove)
	}
	freeMove := moves[1]
	start := (len(before.Data) + 3) &^ 3
	if !freeMove.Appended || freeMove.Address != start ||
		freeMove.Size != len(free) || !bytes.Equal(freeMove.After, free) {
		t.Fatalf("free-area move: %+v", freeMove)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	if !bytes.Equal(after.Data[0x300000:0x300003], fixed) {
		t.Fatal("fixed payload not written")
	}
	if len(after.Data) != start+len(free) ||
		!bytes.Equal(after.Data[start:], free) {
		t.Fatal("free-area payload not appended")
	}
	if !bytes.Equal(before.Data[:0x300000], after.Data[:0x300000]) {
		t.Fatal("install changed unrelated bytes")
	}
	if !document.Undo() ||
		!bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the file size and bytes")
	}
	if !document.Redo() ||
		!bytes.Equal(after.Data, document.Snapshot().Data) {
		t.Fatal("redo did not restore the install")
	}
}

// TestBinInstallBundledDefinition exercises a real converted definition and
// its vendored payload, independent of the synthetic installer tree.
func TestBinInstallBundledDefinition(t *testing.T) {
	catalog, err := patch.Scan(patch.Bundled(), "FE8U")
	if err != nil {
		t.Skipf("no bundled FE8U catalog: %v", err)
	}
	var definition *patch.Definition
	for _, candidate := range catalog.Definitions {
		if candidate.Path ==
			"FE8U/EVENTSCRIPT_AddTrap/PATCH_EVENTSCRIPT_AddTrap.json" {
			definition = candidate
			break
		}
	}
	if definition == nil {
		t.Skip("bundled free-area definition is absent")
	}
	payload, err := fs.ReadFile(
		patch.Bundled(),
		definition.Dir+"/AddTrap.dmp",
	)
	if err != nil {
		t.Fatal(err)
	}
	document, editor := newBinSession(t, patch.Bundled(), nil)
	before := document.Snapshot()
	plan, err := editor.PlanBinInstall(definition)
	if err != nil {
		t.Fatal(err)
	}
	moves := plan.Moves()
	if len(moves) != 1 || !moves[0].Appended ||
		moves[0].Size != len(payload) ||
		moves[0].Address != (len(before.Data)+3)&^3 {
		t.Fatalf("bundled move: %+v", moves)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	start := moves[0].Address
	if len(after.Data) != start+len(payload) ||
		!bytes.Equal(after.Data[start:], payload) {
		t.Fatal("bundled payload was not appended")
	}
	if !document.Undo() || !bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the bundled install")
	}
}

// TestBinJumpInstall checks hook bytes against vectors taken from the legacy
// generator tests, through the same plan and document path used by the page.
func TestBinJumpInstall(t *testing.T) {
	cases := []struct {
		name       string
		operations []patch.Operation
		address    int
		want       []byte
	}{
		{
			name: "register hook",
			operations: []patch.Operation{
				{
					Key:   "BIN:0x0E4FD50",
					Value: "payload.bin",
				},
				{
					Key:   "JUMP:0x0BB180:$r4",
					Value: "payload.bin",
				},
			},
			address: 0x0BB180,
			want: []byte{
				0x00,
				0x4C,
				0xA7,
				0x46,
				0x50,
				0xFD,
				0xE4,
				0x08,
			},
		},
		{
			name: "unaligned register hook",
			operations: []patch.Operation{
				{
					Key:   "BIN:0x0E4FD50",
					Value: "payload.bin",
				},
				{
					Key:   "JUMP:0x0BB182:$r4",
					Value: "payload.bin",
				},
			},
			address: 0x0BB182,
			want: []byte{
				0x00,
				0x00,
				0x00,
				0x4C,
				0xA7,
				0x46,
				0x50,
				0xFD,
				0xE4,
				0x08,
			},
		},
		{
			name: "default register",
			operations: []patch.Operation{
				{
					Key:   "BIN:0x0E4FD50",
					Value: "payload.bin",
				},
				{
					Key:   "JUMP:0x0BB180",
					Value: "payload.bin",
				},
			},
			address: 0x0BB180,
			want: []byte{
				0x00,
				0x48,
				0x87,
				0x46,
				0x50,
				0xFD,
				0xE4,
				0x08,
			},
		},
		{
			name: "literal pointer",
			operations: []patch.Operation{
				{
					Key:   "BIN:0x300000",
					Value: "payload.bin",
				},
				{
					Key:   "JUMP:0x300100:$NONE:+1",
					Value: "payload.bin",
				},
			},
			address: 0x300100,
			want: []byte{
				0x01,
				0x00,
				0x30,
				0x08,
			},
		},
		{
			name: "branch",
			operations: []patch.Operation{
				{
					Key:   "JUMP:0x2694:$B",
					Value: "0x26A4",
				},
			},
			address: 0x2694,
			want: []byte{
				0x06,
				0xE0,
			},
		},
		{
			name: "branch link",
			operations: []patch.Operation{
				{
					Key:   "JUMP:0x4520:$BL",
					Value: "0xD65C0",
				},
			},
			address: 0x4520,
			want: []byte{
				0xD2,
				0xF0,
				0x4E,
				0xF8,
			},
		},
		{
			name: "gba address literal",
			operations: []patch.Operation{
				{
					Key:   "JUMP:0x2694:$B",
					Value: "0x080026A4",
				},
			},
			address: 0x2694,
			want: []byte{
				0x06,
				0xE0,
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			document, editor := newBinSession(t, fstest.MapFS{
				"FE8U/test/payload.bin": &fstest.MapFile{
					Data: []byte{
						0x70,
						0x47,
					},
				},
			}, nil)
			before := document.Snapshot()
			plan, err := editor.PlanBinInstall(
				binDefinition(test.operations...),
			)
			if err != nil {
				t.Fatal(err)
			}
			moves := plan.Moves()
			hook := moves[len(moves)-1]
			if hook.Address != test.address ||
				!bytes.Equal(hook.After, test.want) {
				t.Fatalf("hook move: %+v, want % X", hook, test.want)
			}
			if err := editor.ApplyInstall(plan); err != nil {
				t.Fatal(err)
			}
			after := document.Snapshot()
			if !bytes.Equal(
				after.Data[test.address:test.address+len(test.want)],
				test.want,
			) {
				t.Fatal("hook bytes not written")
			}
			if !document.Undo() ||
				!bytes.Equal(before.Data, document.Snapshot().Data) {
				t.Fatal("undo did not restore the hook site")
			}
		})
	}
}

// TestBinClearAndCopy covers the raw BINP/BINAP aliases, a copy that reads an
// earlier write in the same install, and a zero fill. All share one history.
func TestBinClearAndCopy(t *testing.T) {
	payload := []byte{
		1,
		2,
		3,
		4,
	}
	document, editor := newBinSession(t, fstest.MapFS{
		"FE8U/test/payload.bin": &fstest.MapFile{
			Data: payload,
		},
	}, nil)
	before := document.Snapshot()
	definition := binDefinition(
		patch.Operation{
			Key:   "BIN:0x300500",
			Value: "payload.bin",
		},
		patch.Operation{
			Key:   "BINP:0x300800",
			Value: "payload.bin",
		},
		patch.Operation{
			Key:   "BINAP:0x300900",
			Value: "payload.bin",
		},
		patch.Operation{
			Key:   "COPY:0x300600:4:6",
			Value: "0x300500",
		},
		patch.Operation{
			Key:   "CLEAR:0x300700:4",
			Value: "0x0",
		},
	)
	plan, err := editor.PlanBinInstall(definition)
	if err != nil {
		t.Fatal(err)
	}
	moves := plan.Moves()
	if len(moves) != 5 {
		t.Fatalf("moves: %+v", moves)
	}
	if !bytes.Equal(moves[1].After, payload) ||
		!bytes.Equal(moves[2].After, payload) {
		t.Fatal("BINP/BINAP did not write the payload")
	}
	if !bytes.Equal(
		moves[3].After,
		[]byte{
			1,
			2,
			3,
			4,
			0,
			0,
		},
	) {
		t.Fatalf("copy move: % X", moves[3].After)
	}
	if !bytes.Equal(moves[4].After, []byte{
		0,
		0,
		0,
		0,
	}) {
		t.Fatalf("clear move: % X", moves[4].After)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	for _, at := range []int{
		0x300800,
		0x300900,
	} {
		if !bytes.Equal(after.Data[at:at+len(payload)], payload) {
			t.Fatalf("alias write at 0x%X missing", at)
		}
	}
	if !bytes.Equal(after.Data[0x300600:0x300606], []byte{
		1,
		2,
		3,
		4,
		0,
		0,
	}) {
		t.Fatal("copy did not read the earlier write")
	}
	if !bytes.Equal(after.Data[0x300700:0x300704], []byte{
		0,
		0,
		0,
		0,
	}) {
		t.Fatal("clear did not zero the target")
	}
	if !document.Undo() ||
		!bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore clear, copy and alias writes")
	}
}

// TestBinRelocation rewrites absolute pointers in Thumb LDR literals that
// point into the payload's declared assembly base.
func TestBinRelocation(t *testing.T) {
	ldrPayload := func(target uint32) []byte {
		data := make([]byte, 8)
		binary.LittleEndian.PutUint16(data[0:], 0x4800)
		binary.LittleEndian.PutUint32(data[4:], target)
		return data
	}
	relocated := func(pointer uint32) []byte {
		data := ldrPayload(pointer)
		return data
	}
	cases := []struct {
		name       string
		key        string
		payload    []byte
		address    int
		wantTarget uint32
	}{
		{
			name:       "free area base",
			key:        "BIN:$FREEAREA:0xE50000",
			payload:    ldrPayload(0x08E50004),
			address:    0x01000000,
			wantTarget: 0x09000004,
		},
		{
			name:       "fixed target base",
			key:        "BIN:0x300000:0xE50000",
			payload:    ldrPayload(0x08E50004),
			address:    0x300000,
			wantTarget: 0x08300004,
		},
		{
			name:       "outside assembly range",
			key:        "BIN:0x300000:0xE50000",
			payload:    ldrPayload(0x08001234),
			address:    0x300000,
			wantTarget: 0x08001234,
		},
		{
			name:       "header base is a no-op",
			key:        "BIN:$FREEAREA:1",
			payload:    ldrPayload(0x08E50004),
			address:    0x01000000,
			wantTarget: 0x08E50004,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			document, editor := newBinSession(t, fstest.MapFS{
				"FE8U/test/reloc.bin": &fstest.MapFile{
					Data: test.payload,
				},
			}, nil)
			before := document.Snapshot()
			plan, err := editor.PlanBinInstall(binDefinition(
				patch.Operation{
					Key:   test.key,
					Value: "reloc.bin",
				},
			))
			if err != nil {
				t.Fatal(err)
			}
			moves := plan.Moves()
			if len(moves) != 1 {
				t.Fatalf("moves: %+v", moves)
			}
			want := relocated(test.wantTarget)
			if moves[0].Address != test.address ||
				!bytes.Equal(moves[0].After, want) {
				t.Fatalf("move: %+v, want % X", moves[0], want)
			}
			if err := editor.ApplyInstall(plan); err != nil {
				t.Fatal(err)
			}
			after := document.Snapshot()
			if !bytes.Equal(
				after.Data[test.address:test.address+len(want)],
				want,
			) {
				t.Fatal("relocated payload not written")
			}
			if !document.Undo() ||
				!bytes.Equal(before.Data, document.Snapshot().Data) {
				t.Fatal("undo did not restore the relocation target")
			}
		})
	}
}

func TestBinInstallUnsupportedOperations(t *testing.T) {
	document, editor := newBinSession(t, fstest.MapFS{
		"FE8U/test/payload.bin": &fstest.MapFile{
			Data: []byte{
				0x90,
			},
		},
		"secret.bin": &fstest.MapFile{
			Data: []byte{
				0x91,
			},
		},
	}, nil)
	before := document.Snapshot()
	cases := []struct {
		name string
		def  *patch.Definition
		want error
	}{
		{
			name: "unwritten jump target",
			def: binDefinition(
				patch.Operation{
					Key:   "JUMP:0x300000:$r3",
					Value: "payload.bin",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "bad jump register",
			def: binDefinition(
				patch.Operation{
					Key:   "JUMP:0x300000:$r8",
					Value: "0x300004",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "odd jump site",
			def: binDefinition(
				patch.Operation{
					Key:   "JUMP:0x300001:$B",
					Value: "0x300004",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "branch out of range",
			def: binDefinition(
				patch.Operation{
					Key:   "JUMP:0x300000:$B",
					Value: "0x400000",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "menu table growth",
			def: binDefinition(
				patch.Operation{
					Key:   "EXTENDS:0x2000",
					Value: "UNITMENU",
				},
			),
			want: patch.ErrUnsupportedInstall,
		},
		{
			name: "malformed text id",
			def: binDefinition(
				patch.Operation{
					Key:   "TEXT:abc",
					Value: "payload.bin",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "missing text payload",
			def: binDefinition(
				patch.Operation{
					Key:   "TEXTADV:0x002",
					Value: "absent.txt",
				},
			),
			want: patch.ErrInstall,
		},
		{
			// A restore without the unmodified image has nothing to copy.
			name: "uninstall",
			def: binDefinition(
				patch.Operation{
					Key:   "UNINSTALL:0x300000",
					Value: "8",
				},
			),
			want: patch.ErrUninstall,
		},
		{
			name: "malformed clear",
			def: binDefinition(
				patch.Operation{
					Key:   "CLEAR:0x300000",
					Value: "0",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "empty clear",
			def: binDefinition(
				patch.Operation{
					Key:   "CLEAR:0x300000:0",
					Value: "0",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "clear beyond the file",
			def: binDefinition(
				patch.Operation{
					Key:   "CLEAR:0xFFFFFF:0x100",
					Value: "0",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "malformed copy",
			def: binDefinition(
				patch.Operation{
					Key:   "COPY:0x300000:4",
					Value: "0x300100",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "copy source beyond the file",
			def: binDefinition(
				patch.Operation{
					Key:   "COPY:0x300000:4:4",
					Value: "0xFFFFFF",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "malformed relocation base",
			def: binDefinition(
				patch.Operation{
					Key:   "BIN:0x300000:base",
					Value: "payload.bin",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "malformed key",
			def: binDefinition(
				patch.Operation{
					Key:   "BIN",
					Value: "payload.bin",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "missing payload",
			def: binDefinition(
				patch.Operation{
					Key:   "BIN:0x300000",
					Value: "absent.bin",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "escaping payload",
			def: binDefinition(
				patch.Operation{
					Key:   "BIN:0x300000",
					Value: "../../secret.bin",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "absolute payload",
			def: binDefinition(
				patch.Operation{
					Key:   "BIN:0x300000",
					Value: "/secret.bin",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "target beyond the file",
			def: binDefinition(
				patch.Operation{
					Key:   "BIN:0x1000000",
					Value: "payload.bin",
				},
			),
			want: patch.ErrInstall,
		},
		{
			name: "not a bin definition",
			def: &patch.Definition{
				Path: "FE8U/test/PATCH_test.json",
				Dir:  "FE8U/test",
				Type: "EA",
				Install: &patch.Install{
					Operations: []patch.Operation{
						{
							Key:   "BIN:0x300000",
							Value: "payload.bin",
						},
					},
				},
			},
			want: patch.ErrInstall,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := editor.PlanBinInstall(
				test.def,
			); !errors.Is(
				err,
				test.want,
			) {
				t.Fatalf("plan error: %v", err)
			}
			if !bytes.Equal(before.Data, document.Snapshot().Data) {
				t.Fatal("rejected install changed bytes")
			}
		})
	}
}

func TestBinInstallClaimsStaleAndOverlap(t *testing.T) {
	payload := []byte{
		1,
		2,
		3,
	}
	document, editor := newBinSession(t, fstest.MapFS{
		"FE8U/test/payload.bin": &fstest.MapFile{
			Data: payload,
		},
	}, func(_ []byte, _ romwrite.Owner, region romwrite.Range) error {
		if region.Start < 0x301000 && region.End > 0x300F00 {
			return fault.New(
				romwrite.ErrClaim,
				"space.check_range_write",
				fault.Context{
					Resource: "record",
					Range: &fault.Range{
						Offset: 0x300F00,
						Length: 0x100,
					},
				},
				nil,
			)
		}
		return nil
	})
	before := document.Snapshot()
	// A target inside a confirmed resource is planned and reported; applying it
	// needs an explicit authorization.
	conflicted, err := editor.PlanBinInstall(binDefinition(
		patch.Operation{
			Key:   "BIN:0x300FFF",
			Value: "payload.bin",
		},
	))
	if err != nil {
		t.Fatalf("claimed region was not planned: %v", err)
	}
	conflicts := conflicted.Conflicts()
	if len(conflicts) != 1 || conflicts[0].Operation != 0 ||
		conflicts[0].Resource != "record" ||
		conflicts[0].Range != (romwrite.Range{
			Start: 0x300F00,
			End:   0x301000,
		}) {
		t.Fatalf("conflicts: %+v", conflicts)
	}
	if err := editor.ApplyInstall(conflicted); !errors.Is(
		err,
		patch.ErrConflictsPending,
	) {
		t.Fatalf("unauthorized install applied: %v", err)
	}
	if !bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("unauthorized install changed bytes")
	}
	if err := editor.ApplyAuthorizedInstall(conflicted); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(
		document.Snapshot().Data[0x300FFF:0x301002],
		payload,
	) {
		t.Fatal("authorized install did not write the payload")
	}
	if !document.Undo() ||
		!bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the authorized install")
	}

	// Later operations replace the bytes an earlier one planned, following the
	// legacy in-order installer.
	layered, err := editor.PlanBinInstall(binDefinition(
		patch.Operation{
			Key:   "BIN:0x300000",
			Value: "payload.bin",
		},
		patch.Operation{
			Key:   "BIN:0x300001",
			Value: "payload.bin",
		},
	))
	if err != nil {
		t.Fatalf("layered writes: %v", err)
	}
	if err := editor.ApplyInstall(layered); err != nil {
		t.Fatal(err)
	}
	if layered := document.Snapshot().Data[0x300000:0x300004]; !bytes.Equal(
		layered,
		[]byte{
			1,
			1,
			2,
			3,
		},
	) {
		t.Fatalf("layered bytes: % X", layered)
	}
	if !document.Undo() ||
		!bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the layered writes")
	}

	definition := binDefinition(
		patch.Operation{
			Key:   "BIN:0x300000",
			Value: "payload.bin",
		},
	)
	first, err := editor.PlanBinInstall(definition)
	if err != nil {
		t.Fatal(err)
	}
	second, err := editor.PlanBinInstall(definition)
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(first); err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(second); !errors.Is(err, rom.ErrStale) {
		t.Fatalf("stale plan applied: %v", err)
	}

	display, err := editor.PlanBinInstall(binDefinition(
		patch.Operation{
			Key:   "BIN:$FREEAREA",
			Value: "payload.bin",
		},
	))
	if err != nil {
		t.Fatal(err)
	}
	moves := display.Moves()
	if len(moves) != 1 || !moves[0].Appended || moves[0].Size != len(payload) {
		t.Fatalf("appended move: %+v", moves)
	}
}

// TestBinInstallSlidesRegion covers SLIDE: the region between the two addresses is
// rotated so the source block lands where the target starts.
func TestBinInstallSlidesRegion(t *testing.T) {
	document, editor := newBinSession(t, fstest.MapFS{}, nil)
	before := document.Snapshot()
	editorOriginal := append([]byte(nil), before.Data...)
	// The header holds distinct bytes, so a rotation is visible.
	const source, target = 0xA0, 0xA8
	definition := binDefinition(patch.Operation{
		Key:   "SLIDE:0xA8:4:4",
		Value: "0xA0",
	})
	plan, err := editor.PlanBinInstall(definition)
	if err != nil {
		t.Fatal(err)
	}
	moves := plan.Moves()
	if len(moves) != 1 || moves[0].Address != source || moves[0].Size != 8 {
		t.Fatalf("slide plan: %+v", moves)
	}
	// The region rotates left: the bytes after the source come first, the
	// source block follows.
	want := append(
		append([]byte(nil), editorOriginal[source+4:target]...),
		editorOriginal[source:source+4]...,
	)
	if !bytes.Equal(moves[0].After, want) {
		t.Fatalf("slide bytes: %X want %X", moves[0].After, want)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	if !bytes.Equal(after.Data[source:target], want) {
		t.Fatalf("region not rotated: %X", after.Data[source:target])
	}
	if !document.Undo() {
		t.Fatal("no history")
	}
	if !bytes.Equal(
		before.Data[source:target],
		document.Snapshot().Data[source:target],
	) {
		t.Fatal("undo did not restore the region")
	}
}

// TestUninstallRevertsARecordedInstall covers reverting an install this session
// applied: the bytes the install replaced come back, and the bytes it appended stay
// because the image cannot shrink.
func TestUninstallRevertsARecordedInstall(t *testing.T) {
	document, editor := newBinSession(t, fstest.MapFS{
		"FE8U/test/payload.bin": &fstest.MapFile{
			Data: []byte{
				0x11,
				0x22,
				0x33,
				0x44,
			},
		},
	}, nil)
	before := document.Snapshot()
	definition := binDefinition(patch.Operation{
		Key:   "BIN:0x300000",
		Value: "payload.bin",
	})
	install, err := editor.PlanBinInstall(definition)
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(install); err != nil {
		t.Fatal(err)
	}
	records := editor.Records(definition)
	if len(records) != 1 {
		t.Fatalf("records: %d", len(records))
	}
	appended, err := editor.PlanBinInstall(binDefinition(patch.Operation{
		Key:   "BIN:$FREEAREA",
		Value: "payload.bin",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(appended); err != nil {
		t.Fatal(err)
	}
	// The newest record is the free-area install: everything it wrote is past the
	// old end of the image, so there is nothing to restore.
	if _, err := editor.PlanUninstall(
		editor.Records(definition)[0],
	); !errors.Is(err, patch.ErrUninstall) {
		t.Fatalf("append-only revert: %v", err)
	}
	// Records are listed newest first, so the in-place install is last.
	revert, err := editor.PlanUninstall(editor.Records(definition)[1])
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(revert); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	if !bytes.Equal(
		after.Data[0x300000:0x300004],
		before.Data[0x300000:0x300004],
	) {
		t.Fatalf("revert left %X", after.Data[0x300000:0x300004])
	}
	// History holds the two installs and the revert, so three undos walk back to
	// the input.
	for range 3 {
		if !document.Undo() {
			t.Fatal("no history")
		}
	}
	if !bytes.Equal(
		document.Snapshot().Data[0x300000:0x300004],
		before.Data[0x300000:0x300004],
	) {
		t.Fatal("undo did not restore the payload")
	}
}

// TestBinInstallRestoresFromTheReferenceImage covers UNINSTALL: the bytes come from
// the unmodified image the session supplied, not from a payload.
func TestBinInstallRestoresFromTheReferenceImage(t *testing.T) {
	document, _ := newBinSession(t, fstest.MapFS{}, nil)
	// The fixture's own bytes stand in for the unmodified image.
	original := document.Snapshot().Data
	editor := patch.NewEditor(
		edit.New(document, func([]byte) bool {
			return true
		}),
		patch.Catalog{
			FS: fstest.MapFS{},
		},
		patch.Source{
			ProtectRange: func([]byte, romwrite.Owner, romwrite.Range) error {
				return nil
			},
			Original: func() ([]byte, bool) {
				return original, true
			},
		},
		testutil.TextVersions[0].Format(),
	)
	// Overwrite a header byte, then restore it.
	payload := document.Snapshot().Data[0xA0:0xA4]
	if err := document.Apply(
		document.State().Revision,
		"test",
		[]rom.Change{
			{
				Offset: 0xA0,
				Data: []byte{
					0xEE,
					0xEE,
					0xEE,
					0xEE,
				},
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	plan, err := editor.PlanBinInstall(binDefinition(patch.Operation{
		Key:   "UNINSTALL:0xA0",
		Value: "4",
	}))
	if err != nil {
		t.Fatal(err)
	}
	moves := plan.Moves()
	if len(moves) != 1 || !bytes.Equal(moves[0].After, payload) {
		t.Fatalf("restore plan: %+v want %X", moves, payload)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(document.Snapshot().Data[0xA0:0xA4], payload) {
		t.Fatalf("restored %X", document.Snapshot().Data[0xA0:0xA4])
	}
}
