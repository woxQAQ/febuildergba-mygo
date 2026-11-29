package patch_test

import (
	"bytes"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// newTextInstallSession opens the synthetic text fixture carrying the version's
// anti-Huffman routine. The protection callback stands in for the session's
// confirmed-resource guard, and the returned text editor reads installed IDs
// back through the domain reader.
func newTextInstallSession(
	t *testing.T,
	version testutil.TextVersion,
	fsys fs.FS,
	protect func([]byte, romwrite.Owner, romwrite.Range) error,
) (*rom.Document, *patch.Editor, *text.Editor) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.gba")
	if err := testutil.UnhuffmanFixtureFor(version).Save(path); err != nil {
		t.Fatal(err)
	}
	document, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	format := version.Format()
	editor := patch.NewEditor(
		edit.New(document, func([]byte) bool {
			return true
		}),
		patch.Catalog{
			FS: fsys,
		},
		patch.Source{
			ProtectRange: protect,
		},
		format,
	)
	texts := text.New(
		edit.New(document, func([]byte) bool {
			return true
		}),
		format,
		func([]byte, uint16) text.References {
			return text.References{}
		},
	)
	return document, editor, texts
}

// textOnly authorizes only the text table's own declarations, so an install
// that writes entries or the primary pointer under another owner fails.
func textOnly(
	_ []byte,
	owner romwrite.Owner,
	_ romwrite.Range,
) error {
	if owner.Resource != "text" {
		return romwrite.ErrClaim
	}
	return nil
}

// listed reports whether a byte offset is one of the preview's in-place writes.
func listed(moves []patch.InstallMove, at int) bool {
	for _, move := range moves {
		if !move.Appended && at >= move.Address && at < move.Address+move.Size {
			return true
		}
	}
	return false
}

func textDefinition(operations ...patch.Operation) *patch.Definition {
	return &patch.Definition{
		Path: "FE8U/test/PATCH_test.json",
		Dir:  "FE8U/test",
		Type: "BIN",
		Install: &patch.Install{
			Operations: operations,
		},
	}
}

// TestTextInstallGrowthAndWrites installs a growth followed by two text writes:
// one the code tree can represent and one only the patched plain reader accepts.
func TestTextInstallGrowthAndWrites(t *testing.T) {
	const (
		plainID = 7
		treeID  = 8
		emptyID = 9
	)
	for _, version := range testutil.TextVersions {
		t.Run(version.ID, func(t *testing.T) {
			document, editor, texts := newTextInstallSession(
				t,
				version,
				fstest.MapFS{
					"FE8U/test/note.txt": &fstest.MapFile{
						Data: []byte("AB"),
					},
					"FE8U/test/plain.txt": &fstest.MapFile{
						Data: []byte("C"),
					},
				},
				textOnly,
			)
			before := document.Snapshot()
			format := version.Format()
			table, err := format.Table(before.Data)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := editor.PlanBinInstall(textDefinition(
				patch.Operation{
					Key:   "EXTENDS:0x0009",
					Value: "TEXT",
				},
				patch.Operation{
					Key:   "TEXT:0x0008",
					Value: "note.txt",
				},
				patch.Operation{
					Key:   "TEXTADV:0x0007",
					Value: "plain.txt",
				},
			))
			if err != nil {
				t.Fatal(err)
			}
			if document.State().Revision != before.Revision {
				t.Fatal("preview changed the document")
			}
			moves := plan.Moves()
			// Growth appends the empty stream and the table, then moves the
			// primary pointer; each write appends a stream and repoints its
			// entry.
			if len(moves) != 7 {
				t.Fatalf("moves: %+v", moves)
			}
			pointer := moves[2]
			oldPointer := append(
				[]byte(nil),
				before.Data[format.Pointer:format.Pointer+4]...)
			if pointer.Appended || pointer.Address != format.Pointer ||
				!bytes.Equal(pointer.Before, oldPointer) ||
				bytes.Equal(pointer.After, oldPointer) {
				t.Fatalf("primary pointer move: %+v", pointer)
			}
			if err := editor.ApplyInstall(plan); err != nil {
				t.Fatal(err)
			}
			after := document.Snapshot()
			if len(after.Data) <= len(before.Data) {
				t.Fatal("growth did not append the new table")
			}
			// The old table keeps its bytes: independent references to the old
			// extent stay valid, so only the primary pointer moved.
			for at := table.Address; at < table.Address+table.Count*4; at++ {
				if before.Data[at] != after.Data[at] {
					t.Fatalf("old table byte 0x%X changed", at)
				}
			}
			// Every changed byte lies in a write the preview listed, and every
			// appended byte starts at or after the previous file end.
			for at := range before.Data {
				if before.Data[at] == after.Data[at] || listed(moves, at) {
					continue
				}
				t.Fatalf("unexpected change at 0x%X", at)
			}
			grown, err := format.Table(after.Data)
			if err != nil || grown.Count != 10 {
				t.Fatalf("grown table: %+v, %v", grown, err)
			}
			values := map[uint16]string{}
			for _, id := range []uint16{
				plainID,
				treeID,
				emptyID,
			} {
				value, err := texts.Read(id)
				if err != nil {
					t.Fatalf("read 0x%X: %v", id, err)
				}
				values[id] = value.Content
			}
			if values[treeID] != "AB" || values[plainID] != "C" ||
				values[emptyID] != "" {
				t.Fatalf("installed texts: %v", values)
			}
			flags := map[uint16]uint32{}
			for _, id := range []uint16{
				plainID,
				treeID,
			} {
				word := after.Data[grown.Address+int(id)*4:]
				flags[id] = uint32(word[0]) | uint32(word[1])<<8 |
					uint32(word[2])<<16 | uint32(word[3])<<24
			}
			if flags[treeID] < 0x08000000 || flags[treeID] >= 0x88000000 {
				t.Fatalf("tree entry word: 0x%08X", flags[treeID])
			}
			if flags[plainID] < 0x88000000 {
				t.Fatalf("plain entry word: 0x%08X", flags[plainID])
			}
			if !document.Undo() ||
				!bytes.Equal(before.Data, document.Snapshot().Data) {
				t.Fatal("undo did not restore the file size and bytes")
			}
			if !document.Redo() ||
				!bytes.Equal(after.Data, document.Snapshot().Data) {
				t.Fatal("redo did not restore the install")
			}
		})
	}
}

// TestTextInstallRejectsUnrepresentablePayload keeps one failed write from
// leaving a partial install.
func TestTextInstallRejectsUnrepresentablePayload(t *testing.T) {
	document, editor, _ := newTextInstallSession(
		t,
		testutil.TextVersions[0],
		fstest.MapFS{
			"FE8U/test/dangling.txt": &fstest.MapFile{
				Data: []byte("[LoadFace]"),
			},
		},
		nil,
	)
	before := document.Snapshot()
	_, err := editor.PlanBinInstall(textDefinition(
		patch.Operation{
			Key:   "TEXT:0x0006",
			Value: "dangling.txt",
		},
	))
	if err == nil || fault.CodeOf(err).ID != "game.invalid_text_argument" {
		t.Fatalf("dangling portrait argument: %v", err)
	}
	after := document.Snapshot()
	if after.Revision != before.Revision ||
		!bytes.Equal(before.Data, after.Data) {
		t.Fatal("failed planning changed the document")
	}
}

// TestTextInstallOwnsTableWrites keeps the table pointer and entry writes inside
// the text table's own declarations, so a text install reports no conflict while
// its appended streams stay new bytes.
func TestTextInstallOwnsTableWrites(t *testing.T) {
	var owners []romwrite.Owner
	document, editor, texts := newTextInstallSession(
		t,
		testutil.TextVersions[0],
		fstest.MapFS{
			"FE8U/test/note.txt": &fstest.MapFile{
				Data: []byte("AB"),
			},
		},
		func(_ []byte, owner romwrite.Owner, _ romwrite.Range) error {
			owners = append(owners, owner)
			return nil
		},
	)
	plan, err := editor.PlanBinInstall(textDefinition(
		patch.Operation{
			Key:   "TEXT:0x0006",
			Value: "note.txt",
		},
	))
	if err != nil {
		t.Fatal(err)
	}
	// The entry word is the only existing byte a text write replaces; the stream
	// is appended and needs no declaration.
	if len(owners) != 1 || owners[0].Resource != "text" {
		t.Fatalf("protected writes: %+v", owners)
	}
	if conflicts := plan.Conflicts(); len(conflicts) != 0 {
		t.Fatalf("text write reported a conflict: %+v", conflicts)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	if value, err := texts.Read(6); err != nil || value.Content != "AB" {
		t.Fatalf("installed text: %q, %v", value.Content, err)
	}
	if !document.Undo() {
		t.Fatal("undo did not restore the text write")
	}
}
