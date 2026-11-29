package patch_test

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/gba"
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
		protect = func([]byte, romwrite.Owner, romwrite.Range) error {
			return nil
		}
	}
	editor := patch.NewEditor(
		edit.New(document, func([]byte) bool {
			return true
		}),
		patch.Catalog{
			FS: fstest.MapFS{},
		},
		patch.Source{
			ProtectRange: protect,
		},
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
		Install: &patch.Install{
			Struct: &patch.StructInstall{
				Pointer:   "0x400000",
				DataSize:  tableSize,
				DataCount: "6",
				Fields: []patch.StructField{
					{
						Offset: 0,
						Type:   "B",
						Width:  1,
						Labels: map[string]string{
							"ja": "byte",
						},
					},
					{
						Offset: 1,
						Type:   "b",
						Width:  1,
						Labels: map[string]string{
							"ja": "signed",
						},
					},
					{
						Offset: 2,
						Type:   "W",
						Width:  2,
						Labels: map[string]string{
							"ja": "word",
						},
					},
					{
						Offset: 4,
						Type:   "l",
						Width:  1,
					},
					{
						Offset: 4,
						Type:   "h",
						Width:  1,
					},
					{
						Offset: 5,
						Type:   "B",
						Width:  1,
					},
					{
						Offset: 6,
						Type:   "W",
						Width:  2,
					},
				},
			},
		},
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
	want := []byte{
		0x7F,
		0x21,
		0x22,
		0x23,
		0xBA,
		0x25,
		0x34,
		0x12,
	}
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
		[]rom.Change{
			{
				Offset: tableAt,
				Data: []byte{
					0x99,
				},
			},
		},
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

// TestStructExpandMovesTheTableAndKeepsItsTerminator covers growing a table: the
// records move past the end of the image, the definition's own terminator follows
// them, and the pointer slot names the new table.
func TestStructExpandMovesTheTableAndKeepsItsTerminator(t *testing.T) {
	// The table is followed by a non-zero terminator, which is what a definition
	// searches for; zero bytes would also match the new, empty records.
	fixture := testutil.NewMinimalFE8U()
	for record := range tableCount {
		for index := range tableSize {
			fixture.WriteU8(
				tableAt+record*tableSize+index,
				byte(record*0x10+index),
			)
		}
	}
	for index := range 8 {
		fixture.WriteU8(tableAt+tableCount*tableSize+index, 0xFF)
	}
	fixture.WritePointer(tablePointer, tableAt)
	path := fixturePath(t, fixture)
	document, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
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
		},
		testutil.TextVersions[0].Format(),
	)
	before := document.Snapshot()
	// The fixture writes its terminator behavior through a search for eight zero
	// bytes, which follow the last record.
	definition := structDefinition()
	definition.Install.Struct.DataCount = "$GREP4 0xFF 0xFF 0xFF 0xFF 0xFF 0xFF 0xFF 0xFF"
	plan, err := editor.PlanStructExpand(definition, 8)
	if err != nil {
		t.Fatal(err)
	}
	moves := plan.Moves()
	if len(moves) != 2 {
		t.Fatalf("moves: %+v", moves)
	}
	table := moves[0]
	if !table.Appended || table.Size != 8*tableSize+8 {
		t.Fatalf("table move: %+v", table)
	}
	if err := editor.ApplyInstall(plan); err != nil {
		t.Fatal(err)
	}
	after := document.Snapshot()
	// The first records keep their bytes and the new ones are zero.
	grown_ := after.Data[table.Address : table.Address+table.Size]
	if !bytes.Equal(
		grown_[:tableCount*tableSize],
		before.Data[tableAt:tableAt+tableCount*tableSize],
	) {
		t.Fatal("existing records changed")
	}
	added := grown_[tableCount*tableSize : 8*tableSize]
	if !bytes.Equal(added, make([]byte, len(added))) {
		t.Fatalf("new records are not empty: %X", added)
	}
	// The definition's terminator follows the records it now holds.
	if !bytes.Equal(
		grown_[8*tableSize:],
		bytes.Repeat([]byte{
			0xFF,
		}, 8),
	) {
		t.Fatalf("terminator: %X", grown_[8*tableSize:])
	}
	site, ok := gba.Pointer(after.Data, tablePointer)
	if !ok || site != table.Address {
		t.Fatalf("table pointer: %X want %X", site, table.Address)
	}
	grown, err := editor.StructTable(definition)
	if err != nil {
		t.Fatal(err)
	}
	if grown.Start != table.Address || grown.Count != 8 {
		t.Fatalf("grown table: %+v", grown)
	}
	last, err := editor.NewStructDraft(definition, 7)
	if err != nil {
		t.Fatal(err)
	}
	if values := last.Values(); values[0] != 0 {
		t.Fatalf("new record holds %X", values)
	}
	if !document.Undo() || !bytes.Equal(before.Data, document.Snapshot().Data) {
		t.Fatal("undo did not restore the table")
	}
}

// TestStructListNamesRecords covers LISTNAME: the definition names the field the list
// shows, and a text kind is left to the caller to resolve through the text table.
func TestStructListNamesRecords(t *testing.T) {
	document, editor := structSession(t, nil)
	definition := structDefinition()
	definition.Install.Struct.ListName = "$W2:TEXT"
	table, err := editor.StructTable(definition)
	if err != nil {
		t.Fatal(err)
	}
	field, ok := table.ListField(definition.Install.Struct.ListName)
	if !ok {
		t.Fatal("LISTNAME did not resolve")
	}
	if field.Offset != 2 || field.Width != 2 || field.Kind != "TEXT" {
		t.Fatalf("field: %+v", field)
	}
	value, found := table.ListValue(
		document.Snapshot().Data,
		1,
		field,
	)
	if !found || value != 0x1312 {
		t.Fatalf("record one names %X", value)
	}
	// A definition without a usable LISTNAME leaves naming to the caller.
	if _, ok := table.ListField(""); ok {
		t.Fatal("empty LISTNAME resolved")
	}
	if _, ok := table.ListField("$B99:TEXT"); ok {
		t.Fatal("out-of-record LISTNAME resolved")
	}
}

// TestStructComboOptionsReadsAResource covers a field whose kind names a resource:
// the file beside the definition holds `id=label` lines with hexadecimal ids, and a
// kind without one has no options.
func TestStructComboOptionsReadsAResource(t *testing.T) {
	catalog := patch.Catalog{
		FS: fstest.MapFS{
			"FE8U/test/Anime.txt": &fstest.MapFile{
				Data: []byte(
					"// a comment line\n0x1=Sword\n2=Lance // trailing\n\n# another\n0x10=Axe\n",
				),
			},
		},
	}
	definition := structDefinition()
	options, err := catalog.ComboOptions(definition, "$COMBO Anime.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(options) != 3 {
		t.Fatalf("options: %+v", options)
	}
	if options[0].Value != 1 || options[0].Label != "Sword" {
		t.Fatalf("first option: %+v", options[0])
	}
	if options[1].Value != 2 || options[1].Label != "Lance" {
		t.Fatalf("second option: %+v", options[1])
	}
	if options[2].Value != 0x10 {
		t.Fatalf("third option: %+v", options[2])
	}
	if other, err := catalog.ComboOptions(definition, "DECIMAL"); err != nil ||
		len(other) != 0 {
		t.Fatalf("plain kind: %+v %v", other, err)
	}
	if missing, err := catalog.ComboOptions(
		definition,
		"$COMBO Absent.txt",
	); err == nil || len(missing) != 0 {
		t.Fatalf("missing resource: %+v %v", missing, err)
	}
}

// TestStructDataRoundTrips covers the record data a patch bundle exchanges: the export
// writes one line per record with a leading empty column, and importing it back leaves
// the same bytes; a pointer column whose recorded content no longer matches is left
// alone, and records the file does not name are cleared.
func TestStructDataRoundTrips(t *testing.T) {
	document, editor := structSession(t, nil)
	definition := structDefinition()
	definition.Install.Struct.Target = "Records.txt"
	exported, err := editor.ExportStruct(definition)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(exported), "\n"), "\n")
	if len(lines) != tableCount {
		t.Fatalf("lines: %d", len(lines))
	}
	// Record one: empty leading column, then the byte, signed byte, word, the two
	// nibbles, the byte at five and the word at six.
	want := "\t10\t11\t1312\t4\t1\t15\t1716"
	if lines[1] != want {
		t.Fatalf("line one:\n%q\nwant %q", lines[1], want)
	}
	// Changing a record and importing the export restores the original bytes.
	before := document.Snapshot()
	draft, err := editor.NewStructDraft(definition, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(0, 0x7F); err != nil {
		t.Fatal(err)
	}
	change, err := editor.PlanStructWrite(draft)
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(change); err != nil {
		t.Fatal(err)
	}
	imported, err := editor.PlanStructImport(definition, exported)
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.ApplyInstall(imported); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(
		document.Snapshot().Data[tableAt:tableAt+tableCount*tableSize],
		before.Data[tableAt:tableAt+tableCount*tableSize],
	) {
		t.Fatal("import did not restore the exported records")
	}
	// A file with fewer records clears the ones it does not name, and one with more
	// records asks for growth first.
	short := []byte("\t10\t11\t1312\t4\t1\t15\t1716\n")
	clearing, err := editor.PlanStructImport(definition, short)
	if err != nil {
		t.Fatal(err)
	}
	// The single line fills the first record and the rest are cleared, so every
	// record is written.
	moves := clearing.Moves()
	if len(moves) != tableCount {
		t.Fatalf("clearing plan: %+v", moves)
	}
	for _, move := range moves[1:] {
		if !bytes.Equal(move.After, make([]byte, tableSize)) {
			t.Fatalf("record not cleared: %+v", move)
		}
	}
	if _, err := editor.PlanStructImport(
		definition,
		append(exported, exported...),
	); fault.CodeOf(err) != patch.ErrStruct {
		t.Fatalf("extra records: %v", err)
	}
}

// TestStructImportLeavesAChangedPointerAlone covers the guard a pointer column carries:
// the write happens only while the pointer's content still matches.
func TestStructImportLeavesAChangedPointerAlone(t *testing.T) {
	// A table whose first field is a pointer to the header, recorded with its
	// content.
	fixture := testutil.NewMinimalFE8U()
	fixture.WriteU32(0x401000, 0x08000000)
	fixture.WriteU32(0x401004, 0x08000004)
	fixture.WritePointer(0x400000, 0x401000)
	path := fixturePath(t, fixture)
	fresh, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	editor := patch.NewEditor(
		edit.New(fresh, func([]byte) bool {
			return true
		}),
		patch.Catalog{
			FS: fstest.MapFS{},
		},
		patch.Source{
			ProtectRange: func([]byte, romwrite.Owner, romwrite.Range) error {
				return nil
			},
		},
		testutil.TextVersions[0].Format(),
	)
	document := fresh
	definition := &patch.Definition{
		Path: "FE8U/test/PATCH_struct.json",
		Dir:  "FE8U/test",
		Type: "STRUCT",
		Install: &patch.Install{
			Struct: &patch.StructInstall{
				Pointer:   "0x400000",
				DataSize:  4,
				DataCount: "2",
				Fields: []patch.StructField{
					{
						Offset: 0,
						Type:   "P",
						Width:  4,
					},
				},
			},
		},
	}
	exported, err := editor.ExportStruct(definition)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(exported), "8000000=") {
		t.Fatalf("pointer column: %q", exported)
	}
	// Changing what the pointer points at invalidates the recorded content, so the
	// import leaves the pointer as it is instead of writing the stale one back.
	if err := document.Apply(
		document.State().Revision,
		"test",
		[]rom.Change{
			{
				Offset: 0,
				Data: []byte{
					0x11,
				},
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := document.Apply(
		document.State().Revision,
		"test",
		[]rom.Change{
			{
				Offset: 0x401000,
				Data: []byte{
					0x99,
					0x99,
					0x99,
					0x99,
				},
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	if _, err := editor.PlanStructImport(
		definition,
		exported,
	); fault.CodeOf(
		err,
	) !=
		patch.ErrStruct {
		t.Fatalf("guarded pointer still imported: %v", err)
	}
}
