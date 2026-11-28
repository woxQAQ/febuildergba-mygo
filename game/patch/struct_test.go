package patch_test

import (
	"bytes"
	"encoding/binary"
	"testing"
	"testing/fstest"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// The fixture's record table: six records of eight bytes, reached through the
// pointer slot at tablePointer.
const (
	tablePointer = 0x400000
	tableAt      = 0x401000
	tableSize    = 8
	tableCount   = 6
)

// structSession builds a fixture whose record table holds distinct bytes per
// record, so a write can be told apart from its neighbor.
func structSession(
	t *testing.T,
	protect func([]byte, romwrite.Owner, romwrite.Range) error,
) (*rom.Document, *patch.Editor) {
	t.Helper()
	fixture := testutil.NewMinimalFE8U()
	for record := range tableCount {
		for index := range tableSize {
			fixture.WriteU8(
				tableAt+record*tableSize+index,
				byte(record*0x10+index),
			)
		}
	}
	fixture.WritePointer(tablePointer, tableAt)
	path := fixturePath(t, fixture)
	document, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if protect == nil {
		protect = func([]byte, romwrite.Owner, romwrite.Range) error { return nil }
	}
	editor := patch.NewEditor(
		edit.New(document, func([]byte) bool { return true }),
		patch.Catalog{FS: fstest.MapFS{}},
		patch.Source{ProtectRange: protect},
		testutil.TextVersions[0].Format(),
	)
	return document, editor
}

// fixturePath saves a fixture into the test's temporary directory.
func fixturePath(t *testing.T, fixture *testutil.FixtureBuilder) string {
	t.Helper()
	path := t.TempDir() + "/fixture.gba"
	if err := fixture.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// structDefinition builds a definition over the fixture's table: a byte, a word,
// two nibbles sharing a byte, a signed byte and a pointer.
func structDefinition() *patch.Definition {
	return &patch.Definition{
		Path: "FE8U/test/PATCH_struct.json",
		Dir:  "FE8U/test",
		Type: "STRUCT",
		Install: &patch.Install{Struct: &patch.StructInstall{
			Pointer:   "0x400000",
			DataSize:  tableSize,
			DataCount: "6",
			Fields: []patch.StructField{
				{
					Offset: 0,
					Type:   "B",
					Width:  1,
					Labels: map[string]string{"ja": "byte"},
				},
				{
					Offset: 1,
					Type:   "b",
					Width:  1,
					Labels: map[string]string{"ja": "signed"},
				},
				{
					Offset: 2,
					Type:   "W",
					Width:  2,
					Labels: map[string]string{"ja": "word"},
				},
				{Offset: 4, Type: "l", Width: 1},
				{Offset: 4, Type: "h", Width: 1},
				{Offset: 5, Type: "B", Width: 1},
				{Offset: 6, Type: "W", Width: 2},
			},
		}},
	}
}

func TestStructDraftReadsAndWritesOneRecord(t *testing.T) {
	document, editor := structSession(t, nil)
	before := document.Snapshot()
	draft, err := editor.NewStructDraft(structDefinition(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if draft.Address() != tableAt+2*tableSize {
		t.Fatalf("record address: 0x%X", draft.Address())
	}
	values := draft.Values()
	// Record two holds 0x20 + index in every byte; the word at 2 reads
	// little-endian and the nibbles split the byte at 4.
	if values[0] != 0x20 || values[1] != 0x21 ||
		values[2] != 0x2322 || values[3] != 0x04 || values[4] != 0x02 ||
		values[5] != 0x25 || values[6] != 0x2726 {
		t.Fatalf("values: %X", values)
	}
	if draft.Modified() {
		t.Fatal("fresh draft is modified")
	}
	if err := draft.Set(0, 0x7F); err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(3, 0x0A); err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(4, 0x0B); err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(6, 0x1234); err != nil {
		t.Fatal(err)
	}
	if !draft.Modified() {
		t.Fatal("changed draft is not modified")
	}
	plan, err := editor.PlanStructWrite(draft)
	if err != nil {
		t.Fatal(err)
	}
	// Four fields changed, but the two nibbles share one byte, so the plan holds
	// three runs and rewrites that byte once.
	moves := plan.Moves()
	if len(moves) != 3 || plan.Conflicts() != nil {
		t.Fatalf("plan: %+v %+v", moves, plan.Conflicts())
	}
	if moves[1].Address != tableAt+2*tableSize+4 || moves[1].Size != 1 {
		t.Fatalf("nibble run: %+v", moves[1])
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	record := after.Data[tableAt+2*tableSize:][:tableSize]
	// The nibbles share the byte at offset 4: the high half holds 0x0B and the
	// low half 0x0A.
	want := []byte{0x7F, 0x21, 0x22, 0x23, 0xBA, 0x25, 0x34, 0x12}
	if !bytes.Equal(record, want) {
		t.Fatalf("record: %X want %X", record, want)
	}
	// Neighboring records keep their bytes.
	if !bytes.Equal(
		after.Data[tableAt+tableSize:tableAt+2*tableSize],
		before.Data[tableAt+tableSize:tableAt+2*tableSize],
	) {
		t.Fatal("previous record changed")
	}
	if !document.Undo() || !bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the record")
	}
}

func TestStructDraftRefusesValuesOutsideTheField(t *testing.T) {
	_, editor := structSession(t, nil)
	draft, err := editor.NewStructDraft(structDefinition(), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		field int
		value uint32
	}{
		{0, 0x100},   // byte
		{2, 0x10000}, // word
		{3, 0x10},    // low nibble
		{4, 0x10},    // high nibble
	} {
		if err := draft.Set(
			tc.field,
			tc.value,
		); fault.CodeOf(
			err,
		) != patch.ErrStruct {
			t.Fatalf("field %d value %X: %v", tc.field, tc.value, err)
		}
	}
	if draft.Modified() {
		t.Fatal("a refused value changed the draft")
	}
}

func TestStructWriteNeedsAuthorizationForConfirmedData(t *testing.T) {
	document, editor := structSession(
		t,
		claimingProtection("units", tableAt, tableAt+tableSize*tableCount),
	)
	before := document.Snapshot()
	draft, err := editor.NewStructDraft(structDefinition(), 1)
	if err != nil {
		t.Fatalf("claimed table was not drafted: %v", err)
	}
	if err := draft.Set(0, 0x5A); err != nil {
		t.Fatal(err)
	}
	plan, err := editor.PlanStructWrite(draft)
	if err != nil {
		t.Fatal(err)
	}
	if conflicts := plan.Conflicts(); len(conflicts) != 1 ||
		conflicts[0].Resource != "units" {
		t.Fatalf("conflicts: %+v", conflicts)
	}
	if err := editor.ApplyInstall(plan); fault.CodeOf(err) !=
		patch.ErrConflictsPending {
		t.Fatalf("unauthorized apply: %v", err)
	}
	if err := editor.ApplyAuthorizedInstall(plan); err != nil {
		t.Fatal(err)
	}
	if document.Snapshot().Data[tableAt+tableSize] != 0x5A {
		t.Fatal("field was not written")
	}
	if !document.Undo() ||
		!bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the record")
	}
}

// TestStructTableResolvesTheRecordCount covers both count forms: a literal and the
// search a definition uses for its terminator, which is counted in whole records
// from the table's own start.
func TestStructTableResolvesTheRecordCount(t *testing.T) {
	document, editor := structSession(t, nil)
	// The fixture's records are followed by zeros, which the terminator search
	// names.
	definition := structDefinition()
	definition.Install.Struct.DataCount = "$GREP4 0x00 0x00 0x00 0x00 0x00 0x00 0x00 0x00"
	table, err := editor.StructTable(definition)
	if err != nil {
		t.Fatal(err)
	}
	if table.Start != tableAt || table.Size != tableSize ||
		table.Count != tableCount {
		t.Fatalf("table: %+v", table)
	}
	// A stale draft cannot be planned after the document changes.
	draft, err := editor.NewStructDraft(definition, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(0, 0x11); err != nil {
		t.Fatal(err)
	}
	if err := document.Apply(
		document.State().Revision,
		"test",
		[]rom.Change{{Offset: tableAt, Data: []byte{0x99}}},
	); err != nil {
		t.Fatal(err)
	}
	if _, err := editor.PlanStructWrite(
		draft,
	); fault.CodeOf(
		err,
	) != fault.CodeOf(
		rom.ErrStale,
	) {
		t.Fatalf("stale draft: %v", err)
	}
}

// TestStructValueWidthsMatchTheRecord keeps the little-endian spelling of a word
// and the nibble halves of a shared byte.
func TestStructValueWidthsMatchTheRecord(t *testing.T) {
	_, editor := structSession(t, nil)
	draft, err := editor.NewStructDraft(structDefinition(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(6, 0xBEEF); err != nil {
		t.Fatal(err)
	}
	plan, err := editor.PlanStructWrite(draft)
	if err != nil {
		t.Fatal(err)
	}
	move := plan.Moves()[0]
	if move.Address != tableAt+6 || move.Size != 2 {
		t.Fatalf("word move: %+v", move)
	}
	if binary.LittleEndian.Uint16(move.After) != 0xBEEF {
		t.Fatalf("word bytes: %X", move.After)
	}
}
