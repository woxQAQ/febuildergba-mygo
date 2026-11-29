package records_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func TestSharedNameEdits(t *testing.T) {
	for _, kind := range []records.Kind{
		records.Units,
		records.Classes,
		records.Items,
	} {
		t.Run(string(kind), func(t *testing.T) {
			s := testutil.Open(t, testutil.NameFixture())
			before := s.Document.Snapshot()
			id := s.Records.Table(kind).FirstID
			edit, err := s.Records.PlanTextEdit(kind, id, "name_id", "ABC")
			if err != nil {
				t.Fatal(err)
			}
			if len(edit.Uses()) != 4 || edit.TextID() != 1 ||
				edit.Destination() != len(before.Data) {
				t.Fatalf("unexpected shared-name preview: %+v", edit)
			}
			uses := edit.Uses()
			uses[0].ID = 999
			if edit.Uses()[0].ID == 999 || s.Document.State().Dirty ||
				s.Document.State().Revision != before.Revision {
				t.Fatal("preview was mutable or changed the document")
			}
			if err := s.Texts.Apply(edit); err != nil {
				t.Fatal(err)
			}
			after := s.Document.Snapshot()
			want := []byte{
				0xEE,
				1,
				0,
				0,
				0,
			}
			if edit.Length() != len(want) ||
				edit.Size() != len(before.Data)+len(want) ||
				!bytes.Equal(after.Data[edit.Destination():], want) {
				t.Fatal(
					"encoded name differs from the fixed low-bit-first sample or lacks trailing read space",
				)
			}
			prefix := bytes.Clone(before.Data)
			binary.LittleEndian.PutUint32(
				prefix[testutil.NameTable+4:],
				testutil.PointerWord(edit.Destination()),
			)
			if !bytes.Equal(prefix, after.Data[:len(prefix)]) {
				t.Fatal(
					"changed bytes outside the selected text entry, including old text or its alias",
				)
			}
			for _, table := range s.Records.Tables() {
				for _, row := range table.Rows {
					if row.NameID == 1 &&
						(row.Name != "ABC" || row.TextError != nil) {
						t.Fatalf(
							"shared record %s/%d was not refreshed: %+v",
							table.Kind,
							row.ID,
							row,
						)
					}
				}
			}
			if s.Records.Table(records.Classes).Rows[1].Name != "AB" ||
				s.Records.Table(records.Items).Rows[1].Name != "B" {
				t.Fatal("an independent text ID changed")
			}
			if !s.Document.Undo() || s.Document.State().CanUndo ||
				s.Document.State().Dirty ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal(
					"one undo did not restore text, pointers, history and file size",
				)
			}
			s.Refresh()
			if s.Records.Table(kind).Rows[0].Name != "AB" ||
				!s.Document.Redo() {
				t.Fatal("undo interpretation or redo failed")
			}
			s.Refresh()
			if !bytes.Equal(after.Data, s.Document.Snapshot().Data) {
				t.Fatal("redo did not restore the complete name edit")
			}
			if err := s.Document.Save(); err != nil {
				t.Fatal(err)
			}
			reopened, err := game.Open(s.Document.State().Path)
			if err != nil {
				t.Fatal(err)
			}
			if reopened.Records.Table(kind).Rows[0].Name != "ABC" {
				t.Fatal("saved name did not reopen")
			}
			next, err := reopened.Records.PlanTextEdit(kind, id, "name_id", "B")
			if err != nil {
				t.Fatal(err)
			}
			if err := reopened.Texts.Apply(next); err != nil {
				t.Fatal(err)
			}
			continued := reopened.Document.Snapshot().Data
			if next.Destination()%4 != 0 ||
				reopened.Records.Table(kind).Rows[0].Name != "B" ||
				!bytes.Equal(
					continued[len(after.Data):next.Destination()],
					[]byte{
						0xFF,
						0xFF,
						0xFF,
					},
				) ||
				!bytes.Equal(continued[edit.Destination():edit.Size()], want) {
				t.Fatal(
					"continued editing lost the previous text or aligned FF padding",
				)
			}
		})
	}
}

func TestNameEncodingSamples(t *testing.T) {
	s := testutil.Open(t, testutil.NameFixture())
	for _, sample := range []struct {
		name string
		want []byte
	}{
		{"A", []byte{
			0x1E,
			0,
			0,
			0,
		}},
		{"AB", []byte{
			0x7B,
			0,
			0,
			0,
			0,
		}},
		{"ABA", []byte{
			0xF3,
			0,
			0,
			0,
			0,
		}},
		{"ABC", []byte{
			0xEE,
			1,
			0,
			0,
			0,
		}},
		{"", []byte{
			0x0F,
			0,
			0,
			0,
		}},
	} {
		t.Run(sample.name, func(t *testing.T) {
			edit, err := s.Records.PlanTextEdit(
				records.Units,
				1,
				"name_id",
				sample.name,
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Texts.Apply(edit); err != nil {
				t.Fatal(err)
			}
			if got := s.Document.Snapshot().Data[edit.Destination():]; !bytes.Equal(
				got,
				sample.want,
			) {
				t.Fatalf(
					"encoded %q as %X, want %X",
					sample.name,
					got,
					sample.want,
				)
			}
			if s.Records.Table(records.Units).Rows[0].Name != sample.name ||
				!s.Document.Undo() {
				t.Fatal("encoded name did not round-trip or undo")
			}
			s.Refresh()
		})
	}
}

func TestNameEditRejectsInvalidInput(t *testing.T) {
	for _, sample := range []struct {
		name   string
		input  string
		modify func(*testutil.FixtureBuilder)
		want   error
	}{
		{"missing-symbol", "C", nil, text.ErrNameEncoding},
		{"unicode", "中文", nil, text.ErrNameEncoding},
		{"control", "A\x00B", nil, text.ErrNameEncoding},
		{"spaces", " A", nil, text.ErrNameEncoding},
		{"too-long", strings.Repeat("A", 4097), nil, text.ErrNameEncoding},
		{"reserved-id", "A", func(f *testutil.FixtureBuilder) {
			f.WriteU16(f.GetPosition("units"), 0)
		}, text.ErrText},
		{"out-of-range-id", "A", func(f *testutil.FixtureBuilder) {
			f.WriteU16(f.GetPosition("units"), 0x7FFF)
		}, text.ErrText},
		{"recovery-is-read-only", "A", func(f *testutil.FixtureBuilder) {
			f.WriteU32(0xA2A0, 0xFFFFFFFF)
			f.WritePointer(0x15D48C+4, testutil.NameStream)
		}, text.ErrText},
		{"invalid-root", "A", func(f *testutil.FixtureBuilder) {
			f.WriteU32(testutil.NameRoot, 0xFFFFFFFF)
		}, text.ErrText},
		{"cycle-in-unused-branch", "A", func(f *testutil.FixtureBuilder) {
			f.WriteAt(testutil.NameStream, []byte{
				0x1E,
				0,
			}) // The readable old name A avoids the broken AB branch.
			f.WriteU32(testutil.NameTree+20, 0x00050005)
		}, text.ErrText},
		{"missing-end-symbol", "A", func(f *testutil.FixtureBuilder) {
			f.WriteU32(testutil.NameTable+4, 0x88000000|testutil.NameRaw)
			f.WriteU32(testutil.NameTree+32, 0x80000042)
		}, text.ErrText},
		{"table-overlap", "A", func(f *testutil.FixtureBuilder) {
			f.WritePointer(0xA2A0, f.GetPosition("units")+0x28)
			f.WriteAt(0x300000, []byte{
				0x7B,
				0,
			})
		}, edit.ErrLayout},
	} {
		t.Run(sample.name, func(t *testing.T) {
			f := testutil.NameFixture()
			if sample.modify != nil {
				sample.modify(f)
			}
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			if _, err := s.Records.PlanTextEdit(
				records.Units,
				1,
				"name_id",
				sample.input,
			); !errors.Is(
				err,
				sample.want,
			) {
				t.Fatalf("preview error %v, want %v", err, sample.want)
			}
			if s.Document.State().Revision != before.Revision ||
				s.Document.State().Dirty ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("failed preview changed bytes, size or history")
			}
		})
	}
}

func TestNameEditBindsDocumentRevisionAndLayouts(t *testing.T) {
	s := testutil.Open(t, testutil.NameFixture())
	edit, err := s.Records.PlanTextEdit(records.Units, 1, "name_id", "ABC")
	if err != nil {
		t.Fatal(err)
	}
	other := testutil.Open(t, testutil.NameFixture())
	if err := other.Texts.Apply(
		edit,
	); !errors.Is(err, rom.ErrStale) ||
		other.Document.State().Dirty {
		t.Fatalf("foreign preview: %v", err)
	}
	if err := s.Records.Set(
		records.Units,
		[]int{
			1,
		},
		"base.hp",
		17,
	); err != nil {
		t.Fatal(err)
	}
	before := s.Document.Snapshot()
	if err := s.Texts.Apply(
		edit,
	); !errors.Is(err, rom.ErrStale) ||
		!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
		t.Fatalf("stale preview: %v", err)
	}
	edit, err = s.Records.PlanTextEdit(records.Units, 1, "name_id", "ABC")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Records.UseLayout(
		records.Classes,
		s.Records.Table(records.Classes).Layout,
	); err != nil {
		t.Fatal(err)
	}
	if err := s.Texts.Apply(
		edit,
	); !errors.Is(err, rom.ErrStale) ||
		!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
		t.Fatalf("changed interpretation accepted old preview: %v", err)
	}
}

func TestNameEditCapacity(t *testing.T) {
	for _, size := range []int{
		rom.MaxSize - 5,
		rom.MaxSize,
	} {
		s := testutil.Open(t, testutil.NameFixture())
		if err := s.Document.ApplyEdit(
			0,
			"fixture capacity",
			rom.Edit{
				Size: size,
			},
		); err != nil {
			t.Fatal(err)
		}
		before := s.Document.Snapshot()
		edit, err := s.Records.PlanTextEdit(records.Units, 1, "name_id", "A")
		if size == rom.MaxSize {
			if !errors.Is(err, romwrite.ErrCapacity) ||
				s.Document.State().Revision != before.Revision ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatalf("capacity failure changed the ROM: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Texts.Apply(edit); err != nil {
			t.Fatal(err)
		}
		if s.Document.State().Size != rom.MaxSize ||
			s.Records.Table(records.Units).Rows[0].Name != "A" {
			t.Fatal("exact capacity was not accepted")
		}
	}
}

func TestNameEditAfterTableRelocation(t *testing.T) {
	s := testutil.Open(t, testutil.NameFixture())
	move, err := s.Records.PlanTableMove(records.Units, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Records.ApplyTableMove(move); err != nil {
		t.Fatal(err)
	}
	moved := s.Document.Snapshot()
	edit, err := s.Records.PlanTextEdit(records.Units, 1, "name_id", "ABC")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Texts.Apply(edit); err != nil {
		t.Fatal(err)
	}
	if s.Records.Table(records.Units).Address != move.Destination() ||
		s.Records.Table(records.Units).Rows[0].Name != "ABC" {
		t.Fatal("relocated record did not use the new name")
	}
	if !s.Document.Undo() ||
		!bytes.Equal(moved.Data, s.Document.Snapshot().Data) {
		t.Fatal("name undo changed the preceding table relocation")
	}
	s.Refresh()
	if s.Records.Table(records.Units).Address != move.Destination() ||
		s.Records.Table(records.Units).Rows[0].Name != "AB" {
		t.Fatal("name undo lost the relocated record interpretation")
	}
}

func TestNameEditReplacesAntiHuffmanEntryWithCompressedText(t *testing.T) {
	s := testutil.Open(t, testutil.NameFixture())
	edit, err := s.Records.PlanTextEdit(records.Items, 1, "name_id", "ABC")
	if err != nil {
		t.Fatal(err)
	}
	if edit.TextID() != 3 || len(edit.Uses()) != 1 {
		t.Fatal("selected the wrong shared text ID")
	}
	if err := s.Texts.Apply(edit); err != nil {
		t.Fatal(err)
	}
	data := s.Document.Snapshot().Data
	if gba.Uint32(
		data,
		testutil.NameTable+12,
	) != testutil.PointerWord(edit.Destination()) ||
		s.Records.Table(records.Items).Rows[1].Name != "ABC" ||
		!bytes.Equal(
			data[testutil.NameRaw:testutil.NameRaw+2],
			[]byte{
				'B',
				0,
			},
		) {
		t.Fatal(
			"did not preserve the raw source and write a normal compressed pointer",
		)
	}
}

func TestNativeNamePadding(t *testing.T) {
	for _, word := range []uint32{
		0x80001F41,
		0x8000411F,
	} {
		f := testutil.NameFixture()
		f.WriteU32(testutil.NameTree+4, word)
		s := testutil.Open(t, f)
		edit, err := s.Records.PlanTextEdit(records.Units, 1, "name_id", "A")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Texts.Apply(edit); err != nil {
			t.Fatal(err)
		}
		if s.Records.Table(records.Units).Rows[0].Name != "A" ||
			!bytes.Equal(
				s.Document.Snapshot().Data[edit.Destination():],
				[]byte{
					0x1E,
					0,
					0,
					0,
				},
			) {
			t.Fatal("native padding code did not preserve the visible name")
		}
		before := s.Document.Snapshot()
		if _, err := s.Records.PlanTextEdit(
			records.Units,
			1,
			"name_id",
			strings.Repeat("A", 2049),
		); !errors.Is(err, text.ErrNameEncoding) ||
			s.Document.State().Revision != before.Revision {
			t.Fatalf("decoded padding exceeded the reader bound: %v", err)
		}
	}
	f := testutil.NameFixture()
	f.WriteU32(testutil.NameTable+4, 0x88000000|testutil.NameRaw)
	f.WriteU32(testutil.NameTree+32, 0x80001F1F)
	s := testutil.Open(t, f)
	if _, err := s.Records.PlanTextEdit(
		records.Units,
		1,
		"name_id",
		"A",
	); !errors.Is(err, text.ErrText) ||
		s.Document.State().Dirty {
		t.Fatalf("padding-only leaf was mistaken for an end symbol: %v", err)
	}
}

func TestCompactNameWrites(t *testing.T) {
	for _, sample := range []struct {
		version testutil.TextVersion
		glyphs  []uint16
		want    []byte
	}{
		{testutil.TextVersions[1], []uint16{
			0x7084,
			0x7184,
			0x7284,
			0x7384,
		}, []byte{
			0xA0,
			0x1C,
			0,
			0,
			0,
			0,
		}},
		{testutil.TextVersions[3], []uint16{
			0x4087,
			0x4187,
			0x4287,
			0x4387,
			0x4487,
			0x4587,
			0x4687,
		}, []byte{
			0xA0,
			0x9C,
			0xEE,
			0,
			0,
			0,
			0,
		}},
		{testutil.TextVersions[4], []uint16{
			0x4A87,
			0x4B87,
			0x4C87,
			0x4D87,
			0x4E87,
			0x4F87,
			0x5087,
		}, []byte{
			0xA0,
			0x9C,
			0xEE,
			0,
			0,
			0,
			0,
		}},
	} {
		t.Run(sample.version.ID, func(t *testing.T) {
			f := testutil.NameFixtureFor(sample.version)
			// A complete three-level tree assigns the glyphs in order, followed
			// by end leaves. Expected streams are fixed independently of the
			// encoder.
			for i := range 7 {
				f.WriteU16(testutil.NameTree+i*4, uint16(i*2+1))
				f.WriteU16(testutil.NameTree+i*4+2, uint16(i*2+2))
			}
			for i := range 8 {
				word := uint32(0x80000000)
				if i < len(sample.glyphs) {
					word |= uint32(sample.glyphs[i])
				}
				f.WriteU32(testutil.NameTree+(i+7)*4, word)
			}
			f.WriteAt(
				testutil.NameStream,
				[]byte{
					7,
					0,
				},
			) // An end leaf keeps existing names readable.
			s := testutil.Open(t, f)
			const name = "(ﾄﾞﾗｺﾞﾝﾏｽﾀｰ)"
			edit, err := s.Records.PlanTextEdit(
				records.Classes,
				0,
				"name_id",
				name,
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Texts.Apply(edit); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(
				s.Document.Snapshot().Data[edit.Destination():],
				sample.want,
			) ||
				s.Records.Table(records.Classes).Rows[0].Name != name {
				t.Fatal(
					"compact display name did not encode to the version's original glyph sequence",
				)
			}
		})
	}
}

func TestJapaneseNameCharacters(t *testing.T) {
	for _, version := range testutil.TextVersions {
		if !version.Japanese {
			continue
		}
		t.Run(version.ID, func(t *testing.T) {
			f := testutil.NameFixtureFor(version)
			f.WriteU32(testutil.NameTree+4, 0x80008A83)  // リ.
			f.WriteU32(testutil.NameTree+12, 0x80000041) // A.
			f.WriteU32(testutil.NameTree+20, 0x800000B1) // Half-width ｱ.
			s := testutil.Open(t, f)
			edit, err := s.Records.PlanTextEdit(
				records.Units,
				1,
				"name_id",
				"リAｱ",
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Texts.Apply(edit); err != nil {
				t.Fatal(err)
			}
			if s.Records.Table(records.Units).Rows[0].Name != "リAｱ" ||
				!bytes.Equal(
					s.Document.Snapshot().Data[edit.Destination():],
					[]byte{
						0xDA,
						3,
						0,
						0,
						0,
					},
				) {
				t.Fatal(
					"mixed Shift-JIS, ASCII and half-width characters did not round-trip",
				)
			}
			before := s.Document.Snapshot()
			for _, name := range []string{
				"🙂",
				"¥",
				"リ\x00A",
				" リ",
				string([]byte{
					0xFF,
				}),
				strings.Repeat("リ", 2049),
			} {
				if _, err := s.Records.PlanTextEdit(
					records.Units,
					1,
					"name_id",
					name,
				); !errors.Is(
					err,
					text.ErrNameEncoding,
				) {
					t.Fatalf(
						"accepted unsupported or lossy name %q: %v",
						name,
						err,
					)
				}
			}
			if s.Document.State().Revision != before.Revision ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("rejected Japanese input changed the document")
			}
			if _, err := s.Records.PlanTextEdit(
				records.Units,
				1,
				"name_id",
				strings.Repeat("リ", 1400),
			); err != nil {
				t.Fatalf(
					"applied the byte bound to UTF-8 rather than game encoding: %v",
					err,
				)
			}
			f = testutil.NameFixtureFor(version)
			f.WriteU32(testutil.NameTree+4, 0x80000083)
			f.WriteU32(testutil.NameTree+12, 0x8000008A)
			split := testutil.Open(t, f)
			if _, err := split.Records.PlanTextEdit(
				records.Units,
				1,
				"name_id",
				"リ",
			); !errors.Is(err, text.ErrNameEncoding) ||
				split.Document.State().Dirty {
				t.Fatalf(
					"split a Shift-JIS character across single-byte codes: %v",
					err,
				)
			}
		})
	}
}

func TestVersionNameEdits(t *testing.T) {
	for _, version := range testutil.TextVersions {
		t.Run(version.ID, func(t *testing.T) {
			f := testutil.NameFixtureFor(version)
			name, nextName := "ABC", "A"
			want := []byte{
				0xEE,
				1,
				0,
				0,
				0,
			}
			nextWant := []byte{
				0x1E,
				0,
				0,
				0,
			}
			if version.Japanese {
				f.WriteU32(testutil.NameTree+4, 0x80008A83)  // リ in Shift-JIS.
				f.WriteU32(testutil.NameTree+12, 0x80009383) // ン in Shift-JIS.
				name, nextName = "リン", "リ"
				want = []byte{
					0x7A,
					0,
					0,
					0,
					0,
				}
				nextWant = []byte{
					0x1E,
					0,
					0,
					0,
					0,
				} // Eight end bits require the second stream byte.
			}
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			edit, err := s.Records.PlanTextEdit(
				records.Units,
				1,
				"name_id",
				name,
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Texts.Apply(edit); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(
				s.Document.Snapshot().Data[edit.Destination():],
				want,
			) ||
				s.Records.Table(records.Units).Rows[0].Name != name ||
				s.Records.Table(records.Classes).Rows[1].Name != "AB" {
				t.Fatal(
					"wrong version encoding or changed an independent text ID",
				)
			}
			if !s.Document.Undo() ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
				!s.Document.Redo() {
				t.Fatal("version-specific name history lost bytes")
			}
			if err := s.Document.Save(); err != nil {
				t.Fatal(err)
			}
			reopened, err := game.Open(s.Document.State().Path)
			if err != nil ||
				reopened.Records.Table(records.Units).Rows[0].Name != name {
				t.Fatalf("name did not reopen: %v", err)
			}
			next, err := reopened.Records.PlanTextEdit(
				records.Units,
				1,
				"name_id",
				nextName,
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := reopened.Texts.Apply(next); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(
				reopened.Document.Snapshot().Data[next.Destination():],
				nextWant,
			) ||
				reopened.Records.Table(records.Units).Rows[0].Name != nextName {
				t.Fatal(
					"continued editing did not preserve version-specific end padding",
				)
			}
		})
	}
}

func TestDescriptionEdits(t *testing.T) {
	for _, sample := range []struct {
		kind  records.Kind
		id    int
		field string
	}{
		{records.Units, 1, "description_id"},
		{records.Classes, 0, "description_id"},
		{records.Items, 0, "description_id"},
		{records.Items, 0, "use_description_id"},
	} {
		t.Run(string(sample.kind)+"/"+sample.field, func(t *testing.T) {
			s := testutil.Open(t, testutil.DescriptionFixture())
			original, err := s.Records.Text(
				sample.kind,
				sample.id,
				sample.field,
			)
			if err != nil || original.Content != testutil.OriginalDescription ||
				!original.Editable ||
				!slices.Equal(
					original.ControlCodes(),
					[]uint16{
						0x80,
						0x21,
						0x10,
						0x0141,
						0x1F,
					},
				) {
				t.Fatalf(
					"control boundaries were lost while reading: %+v, %v",
					original,
					err,
				)
			}
			before := s.Document.Snapshot()
			edit, err := s.Records.PlanTextEdit(
				sample.kind,
				sample.id,
				sample.field,
				testutil.EditedDescription,
			)
			if err != nil {
				t.Fatal(err)
			}
			wantUses := []text.Use{
				{
					Kind:  string(records.Units),
					ID:    1,
					Field: "description_id",
				},
				{
					Kind:  string(records.Units),
					ID:    2,
					Field: "name_id",
				},
				{
					Kind:  string(records.Units),
					ID:    2,
					Field: "description_id",
				},
				{
					Kind:  string(records.Classes),
					ID:    0,
					Field: "description_id",
				},
				{
					Kind:  string(records.Items),
					ID:    0,
					Field: "description_id",
				},
				{
					Kind:  string(records.Items),
					ID:    0,
					Field: "use_description_id",
				},
			}
			if edit.TextID() != 4 || !slices.Equal(edit.Uses(), wantUses) ||
				s.Document.State().Revision != before.Revision {
				t.Fatal("preview missed shared fields or modified the document")
			}
			if err := s.Texts.Apply(edit); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(
				s.Document.Snapshot().Data[edit.Destination():],
				[]byte{
					0x2C,
					0xE6,
					0x91,
					0xA8,
					0,
					0,
					0,
					0,
				},
			) {
				t.Fatal(
					"description did not match the independent fixed bitstream",
				)
			}
			value, err := s.Records.Text(records.Items, 0, "use_description_id")
			if err != nil || value.Content != testutil.EditedDescription ||
				!slices.Equal(value.ControlCodes(), original.ControlCodes()) {
				t.Fatalf("shared content or 16-bit arguments changed: %v", err)
			}
			alias, err := s.Records.Text(records.Classes, 1, "description_id")
			if err != nil || alias.Content != testutil.OriginalDescription ||
				!bytes.Equal(
					before.Data[testutil.DescriptionStream:testutil.DescriptionStream+8],
					s.Document.Snapshot().Data[testutil.DescriptionStream:testutil.DescriptionStream+8],
				) {
				t.Fatal(
					"independent alias or original resource was overwritten",
				)
			}
			if !s.Document.Undo() ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
				!s.Document.Redo() {
				t.Fatal(
					"single undo/redo did not restore bytes, pointer and file length",
				)
			}
			if err := s.Document.Save(); err != nil {
				t.Fatal(err)
			}
			reopened, err := game.Open(s.Document.State().Path)
			if err != nil {
				t.Fatal(err)
			}
			value, err = reopened.Records.Text(
				sample.kind,
				sample.id,
				sample.field,
			)
			if err != nil || value.Content != testutil.EditedDescription ||
				!slices.Equal(value.ControlCodes(), original.ControlCodes()) {
				t.Fatalf("saved description did not reopen losslessly: %v", err)
			}
			next, err := reopened.Records.PlanTextEdit(
				sample.kind,
				sample.id,
				sample.field,
				value.Content+"\n",
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := reopened.Texts.Apply(next); err != nil {
				t.Fatal(err)
			}
			value, err = reopened.Records.Text(
				sample.kind,
				sample.id,
				sample.field,
			)
			if err != nil || value.Content != testutil.EditedDescription+"\n" {
				t.Fatalf("could not continue editing after reopening: %v", err)
			}
		})
	}
}

func TestDescriptionRejectsLossyEdits(t *testing.T) {
	s := testutil.Open(t, testutil.DescriptionFixture())
	before := s.Document.Snapshot()
	for _, sample := range []struct {
		content string
		want    fault.Code
	}{
		{testutil.EditedDescription + "[Unknown]", text.ErrTextControl},
		{strings.Replace(testutil.EditedDescription, "[ToggleRed]", "[Item]", 1), text.ErrTextEncoding},
		{strings.Replace(testutil.EditedDescription, "[LoadFace][0x0141]", "[0x0141][LoadFace]", 1), text.ErrTextControl},
		{testutil.EditedDescription + "[LoadFace]", text.ErrTextArgument},
		{testutil.EditedDescription + "[0x0000]", text.ErrTextControl},
		{testutil.EditedDescription + "[0x0100]", text.ErrTextControl},
		{testutil.EditedDescription + "[0x01]", text.ErrTextEncoding},
		{testutil.EditedDescription + "\\n", text.ErrTextEncoding},
		{testutil.EditedDescription + "é", text.ErrTextEncoding},
		{testutil.EditedDescription + "\x00", text.ErrTextEncoding},
		{testutil.EditedDescription + "\t", text.ErrTextEncoding},
		{testutil.EditedDescription + strings.Repeat("A", 4097), text.ErrTextEncoding},
	} {
		if _, err := s.Records.PlanTextEdit(
			records.Units,
			1,
			"description_id",
			sample.content,
		); fault.CodeOf(
			err,
		) != sample.want {
			t.Fatalf(
				"text %q: got %v, want %v",
				sample.content,
				err,
				sample.want,
			)
		}
	}
	for _, content := range []string{
		testutil.OriginalDescription,
		strings.ReplaceAll(testutil.OriginalDescription, "\n", "\r\n"),
	} {
		if _, err := s.Records.PlanTextEdit(
			records.Units,
			1,
			"description_id",
			content,
		); !errors.Is(
			err,
			edit.ErrValue,
		) {
			t.Fatalf("unchanged text was unnecessarily reencoded: %v", err)
		}
	}
	if _, err := s.Records.PlanTextEdit(
		records.Units,
		1,
		"base.hp",
		"AB",
	); !errors.Is(
		err,
		edit.ErrField,
	) {
		t.Fatalf("numeric field accepted as a text ID: %v", err)
	}
	if _, err := s.Records.PlanTextEdit(
		records.Items,
		1,
		"description_id",
		"AB",
	); !errors.Is(
		err,
		text.ErrText,
	) {
		t.Fatalf("reserved text ID zero accepted: %v", err)
	}
	if s.Document.State().Revision != before.Revision ||
		s.Document.State().Dirty ||
		!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
		t.Fatal("rejected input left document changes")
	}
}

func TestUnsupportedDescriptionControls(t *testing.T) {
	for _, sample := range []struct {
		label string
		leaf  int
		word  uint32
	}{
		{"unknown-command", 1, 0x1E},
		{"unknown-extension", 7, 0x26},
		{"missing-argument", 9, 0},
		{"unsupported-packed-portrait", 1, 0x4110},
	} {
		t.Run(sample.label, func(t *testing.T) {
			f := testutil.DescriptionFixture()
			f.WriteU32(
				testutil.NameTree+(sample.leaf+15)*4,
				0x80000000|sample.word,
			)
			s := testutil.Open(t, f)
			value, err := s.Records.Text(records.Units, 1, "description_id")
			if err != nil || value.Editable || value.Content == "" {
				t.Fatalf(
					"unsupported controls were not retained for read-only display: %v",
					err,
				)
			}
			if _, err := s.Records.PlanTextEdit(
				records.Units,
				1,
				"description_id",
				value.Content+"\n",
			); fault.CodeOf(err) != fault.CodeOf(value.ReadOnlyReason) ||
				s.Document.State().Dirty {
				t.Fatalf(
					"unsupported control semantics were rewritten: %v",
					err,
				)
			}
		})
	}
}

func TestRawDescriptionAndLiteralEscapes(t *testing.T) {
	s := testutil.Open(t, testutil.DescriptionFixture())
	value, err := s.Records.Text(records.Items, 1, "use_description_id")
	if err != nil || value.Content != "B\n[.]" || !value.Editable {
		t.Fatalf("anti-Huffman text did not preserve controls: %v", err)
	}
	const content = "\\[AB]\\\\\nB[.]"
	edit, err := s.Records.PlanTextEdit(
		records.Items,
		1,
		"use_description_id",
		content,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Texts.Apply(edit); err != nil {
		t.Fatal(err)
	}
	value, err = s.Records.Text(records.Items, 1, "use_description_id")
	if err != nil || value.Content != content ||
		!slices.Equal(value.ControlCodes(), []uint16{
			0x1F,
		}) ||
		gba.Uint32(
			s.Document.Snapshot().Data,
			testutil.NameTable+24,
		) >= 0x88000000 {
		t.Fatalf(
			"literal escapes or raw-input conversion changed the text: %v",
			err,
		)
	}
	f := testutil.DescriptionFixture()
	f.WriteU32(testutil.NameTree+16*4, 0x80002180)
	s = testutil.Open(t, f)
	value, err = s.Records.Text(records.Units, 1, "description_id")
	if err != nil || !value.Editable ||
		!strings.HasPrefix(value.Content, "[ToggleRed]") {
		t.Fatalf("packed extended command was not retained: %v", err)
	}
	edit, err = s.Records.PlanTextEdit(
		records.Units,
		1,
		"description_id",
		value.Content+"\n",
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Texts.Apply(edit); err != nil {
		t.Fatal(err)
	}
	changed, err := s.Records.Text(records.Units, 1, "description_id")
	if err != nil || changed.Content != value.Content+"\n" ||
		!slices.Equal(changed.ControlCodes(), value.ControlCodes()) {
		t.Fatalf("packed command was split or changed: %v", err)
	}
}

func TestDescriptionVersions(t *testing.T) {
	for _, version := range testutil.TextVersions {
		t.Run(version.ID, func(t *testing.T) {
			f := testutil.DescriptionFixtureFor(version)
			originalContent, content := testutil.OriginalDescription, testutil.EditedDescription
			want := []byte{
				0x2C,
				0xE6,
				0x91,
				0xA8,
				0,
				0,
				0,
				0,
			}
			if version.Japanese {
				f.WriteU32(testutil.NameTree+16*4, 0x80008A83) // リ.
				f.WriteU32(
					testutil.NameTree+17*4,
					0x80008083,
				) // ム; the trail byte must not start an extended command.
				f.WriteU32(
					testutil.NameTree+24*4,
					0x80004183,
				) // A portrait argument that also forms the glyph ア.
				originalContent = "リ\n[ToggleRed][LoadFace][0x4183]ム[.]"
				content = "リリム\n[ToggleRed][LoadFace][0x4183]リ[.]"
				want = []byte{
					0x88,
					0x24,
					0xE6,
					0x91,
					0xA8,
					0,
					0,
					0,
					0,
				}
			}
			s := testutil.Open(t, f)
			original, err := s.Records.Text(records.Units, 1, "description_id")
			if err != nil || !original.Editable ||
				original.Content != originalContent {
				t.Fatalf(
					"version-specific text or parameters did not decode: %v",
					err,
				)
			}
			before := s.Document.Snapshot()
			edit, err := s.Records.PlanTextEdit(
				records.Units,
				1,
				"description_id",
				content,
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Texts.Apply(edit); err != nil {
				t.Fatal(err)
			}
			value, err := s.Records.Text(records.Units, 1, "description_id")
			if err != nil || value.Content != content ||
				!slices.Equal(value.ControlCodes(), original.ControlCodes()) ||
				!bytes.Equal(
					s.Document.Snapshot().Data[edit.Destination():],
					want,
				) {
				t.Fatalf(
					"character boundary, parameter or fixed stream changed: %v",
					err,
				)
			}
			if !s.Document.Undo() ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
				!s.Document.Redo() {
				t.Fatal("version-specific history lost bytes")
			}
			if err := s.Document.Save(); err != nil {
				t.Fatal(err)
			}
			reopened, err := game.Open(s.Document.State().Path)
			if err != nil {
				t.Fatal(err)
			}
			value, err = reopened.Records.Text(
				records.Items,
				0,
				"use_description_id",
			)
			if err != nil || value.Content != content ||
				!slices.Equal(value.ControlCodes(), original.ControlCodes()) {
				t.Fatalf("shared description did not survive saving: %v", err)
			}
			next, err := reopened.Records.PlanTextEdit(
				records.Items,
				0,
				"use_description_id",
				content+"\n",
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := reopened.Texts.Apply(next); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestJapaneseDescriptionCharacters(t *testing.T) {
	for _, version := range testutil.TextVersions {
		if !version.Japanese {
			continue
		}
		t.Run(version.ID, func(t *testing.T) {
			f := testutil.DescriptionFixtureFor(version)
			f.WriteU32(testutil.NameTree+16*4, 0x80008A83) // リ.
			f.WriteU32(testutil.NameTree+17*4, 0x80008083) // ム.
			f.WriteU32(testutil.NameTree+28*4, 0x800000B1) // Half-width ｱ.
			f.WriteAt(
				testutil.NameRaw+16,
				[]byte{
					0x83,
					0x8A,
					0x80,
					0x21,
					0x83,
					0x80,
					0x1F,
					0,
				},
			)
			s := testutil.Open(t, f)
			original, err := s.Records.Text(
				records.Items,
				1,
				"use_description_id",
			)
			if err != nil || !original.Editable ||
				original.Content != "リ[ToggleRed]ム[.]" {
				t.Fatalf(
					"raw Shift-JIS glyphs and commands did not retain their boundaries: %v",
					err,
				)
			}
			const content = " リABｱ[ToggleRed]ム[.] \n"
			edit, err := s.Records.PlanTextEdit(
				records.Items,
				1,
				"use_description_id",
				content,
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Texts.Apply(edit); err != nil {
				t.Fatal(err)
			}
			value, err := s.Records.Text(records.Items, 1, "use_description_id")
			if err != nil || value.Content != content ||
				!slices.Equal(value.ControlCodes(), original.ControlCodes()) ||
				gba.Uint32(
					s.Document.Snapshot().Data,
					testutil.NameTable+24,
				) >= 0x88000000 {
				t.Fatalf(
					"mixed Japanese/ASCII text, whitespace or raw-input conversion changed the content: %v",
					err,
				)
			}
			before := s.Document.Snapshot()
			for _, invalid := range []string{
				strings.Replace(content, "リ", "🙂", 1),
				strings.Replace(content, "リ", "¥", 1),
				strings.Replace(content, "[ToggleRed]", "[Item]", 1),
				content + string([]byte{
					0xFF,
				}),
				content + "\t",
				content + strings.Repeat("リ", 2049),
			} {
				if _, err := s.Records.PlanTextEdit(
					records.Items,
					1,
					"use_description_id",
					invalid,
				); !errors.Is(
					err,
					text.ErrTextEncoding,
				) {
					t.Fatalf(
						"accepted a lossy or invalid Japanese edit: %v",
						err,
					)
				}
			}
			large := strings.Repeat("リ", 1400) + "[ToggleRed]ム[.]"
			if _, err := s.Records.PlanTextEdit(
				records.Items,
				1,
				"use_description_id",
				large,
			); err != nil {
				t.Fatalf(
					"applied the byte bound to UTF-8 instead of game data: %v",
					err,
				)
			}
			if s.Document.State().Revision != before.Revision ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("planning or rejected input changed the document")
			}
			f = testutil.DescriptionFixtureFor(version)
			f.WriteU32(
				testutil.NameTree+16*4,
				0x80007F83,
			) // An invalid Shift-JIS trail byte.
			broken := testutil.Open(t, f)
			value, err = broken.Records.Text(records.Units, 1, "description_id")
			if err != nil || value.Editable ||
				!strings.Contains(value.Content, "[0x0083]") {
				t.Fatalf(
					"invalid Shift-JIS bytes were not preserved read-only: %v",
					err,
				)
			}
			if _, err := broken.Records.PlanTextEdit(
				records.Units,
				1,
				"description_id",
				value.Content+"\n",
			); fault.CodeOf(err) != fault.CodeOf(value.ReadOnlyReason) ||
				broken.Document.State().Dirty {
				t.Fatalf(
					"invalid source bytes were silently rewritten: %v",
					err,
				)
			}
		})
	}
}

func TestJapaneseDescriptionCompactGlyphs(t *testing.T) {
	for _, sample := range []struct {
		version testutil.TextVersion
		glyphs  []uint16
		want    []byte
	}{
		{testutil.TextVersions[1], []uint16{
			0x7084,
			0x7184,
			0x7284,
			0x7384,
		}, []byte{
			0xA0,
			0x1C,
			0,
			0,
			0,
			0,
		}},
		{testutil.TextVersions[3], []uint16{
			0x4087,
			0x4187,
			0x4287,
			0x4387,
			0x4487,
			0x4587,
			0x4687,
		}, []byte{
			0xA0,
			0x9C,
			0xEE,
			0,
			0,
			0,
			0,
		}},
		{testutil.TextVersions[4], []uint16{
			0x4A87,
			0x4B87,
			0x4C87,
			0x4D87,
			0x4E87,
			0x4F87,
			0x5087,
		}, []byte{
			0xA0,
			0x9C,
			0xEE,
			0,
			0,
			0,
			0,
		}},
	} {
		t.Run(sample.version.ID, func(t *testing.T) {
			f := testutil.DescriptionFixtureFor(sample.version)
			for i := range 7 {
				f.WriteU16(testutil.NameTree+i*4, uint16(i*2+1))
				f.WriteU16(testutil.NameTree+i*4+2, uint16(i*2+2))
			}
			for i := range 8 {
				word := uint32(0x80000000)
				if i < len(sample.glyphs) {
					word |= uint32(sample.glyphs[i])
				}
				f.WriteU32(testutil.NameTree+(i+7)*4, word)
			}
			f.WriteAt(
				testutil.DescriptionStream,
				[]byte{
					7,
					0,
				},
			) // An end leaf makes the existing description empty.
			s := testutil.Open(t, f)
			const content = "(ﾄﾞﾗｺﾞﾝﾏｽﾀｰ)"
			edit, err := s.Records.PlanTextEdit(
				records.Classes,
				0,
				"description_id",
				content,
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Texts.Apply(edit); err != nil {
				t.Fatal(err)
			}
			value, err := s.Records.Text(records.Classes, 0, "description_id")
			if err != nil || value.Content != content ||
				len(value.ControlCodes()) != 0 ||
				!bytes.Equal(
					s.Document.Snapshot().Data[edit.Destination():],
					sample.want,
				) {
				t.Fatalf(
					"description glyphs were split into raw controls or lost the compact mapping: %v",
					err,
				)
			}
		})
	}
}
