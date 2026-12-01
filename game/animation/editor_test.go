package animation_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
)

func editorDraft(t *testing.T, session *game.Session) *animation.Draft {
	t.Helper()
	draft, err := session.Animations.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	return draft
}

// TestAnimationNameIsWrittenWhereTheRecordHoldsIt covers the first write path: the twelve
// byte field at the start of a row, padded with zeroes, with nothing else moved.
func TestAnimationNameIsWrittenWhereTheRecordHoldsIt(t *testing.T) {
	session := testutil.Open(t, testutil.NewAnimationFixture("FE8U"))
	before := bytes.Clone(session.Document.Snapshot().Data)
	draft := editorDraft(t, session)
	if err := draft.SetName(0, "lorm_sw2"); err != nil {
		t.Fatal(err)
	}
	if err := draft.SetName(1, "lorf_lance"); err != nil {
		t.Fatal(err)
	}
	plan, err := session.Animations.Plan(draft)
	if err != nil {
		t.Fatal(err)
	}
	changes := plan.Changes()
	if len(changes) != 2 || changes[0].Before != "lorm_sp1" ||
		changes[0].After != "lorm_sw2" {
		t.Fatalf("changes = %+v", changes)
	}
	if err := session.Animations.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot().Data
	list, err := session.AnimationList(after)
	if err != nil {
		t.Fatal(err)
	}
	if list.Records[0].Name != "lorm_sw2" || list.Records[1].Name != "lorf_lance" {
		t.Fatalf("names = %q, %q", list.Records[0].Name, list.Records[1].Name)
	}
	if len(after) != len(before) {
		t.Fatalf("the image grew by %d bytes", len(after)-len(before))
	}
	// Only the two name fields move.
	moved := 0
	for index := range min(len(before), len(after)) {
		if before[index] != after[index] {
			moved++
		}
	}
	if moved > 2*animation.NameSize {
		t.Fatalf("%d bytes changed", moved)
	}
	if !session.Document.Undo() {
		t.Fatal("the rename is not undoable")
	}
	if !bytes.Equal(session.Document.Snapshot().Data, before) {
		t.Fatal("undo did not restore the names")
	}
}

// TestAnimationSPRowIsPatchedWhenOneClassNamesTheList covers the in-place path: a list only
// one class names is written where it lies, and the image keeps its length.
func TestAnimationSPRowIsPatchedWhenOneClassNamesTheList(t *testing.T) {
	f := testutil.NewAnimationFixture("FE8U")
	session := testutil.Open(t, f)
	sizeBefore := len(session.Document.Snapshot().Data)
	draft := editorDraft(t, session)
	entries, err := draft.SPEntries(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Animation != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	// Select the second animation for item 0x22.
	if err := draft.SetSPEntry(1, 0, 0x22, 0, 2); err != nil {
		t.Fatal(err)
	}
	plan, err := session.Animations.Plan(draft)
	if err != nil {
		t.Fatal(err)
	}
	changes := plan.SPChanges()
	if len(changes) != 1 || changes[0].Copied || changes[0].After.Animation != 2 {
		t.Fatalf("changes = %+v", changes)
	}
	if err := session.Animations.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot().Data
	if len(after) != sizeBefore {
		t.Fatal("an in-place row edit grew the image")
	}
	read, err := session.Animations.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	got, err := read.SPEntries(1)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Animation != 2 || got[0].Value != 0x22 || got[1].Animation != 2 {
		t.Fatalf("list after the edit = %+v", got)
	}
}

// TestAnimationSSPListIsCopiedWhenTwoClassesShareIt covers independence: writing a list two
// classes name appends a copy and redirects only the class that changed, so the other keeps
// selecting what it selected.
func TestAnimationSPListIsCopiedWhenTwoClassesShareIt(t *testing.T) {
	f := testutil.NewAnimationFixture("FE8U")
	// Class 0 names the same list as class 1.
	f.WritePointer(
		f.GetPosition("animation_class0_word"),
		f.GetPosition("animation_sp"),
	)
	session := testutil.Open(t, f)
	sizeBefore := len(session.Document.Snapshot().Data)
	draft := editorDraft(t, session)
	if err := draft.SetSPEntry(1, 1, 0x03, 1, 1); err != nil {
		t.Fatal(err)
	}
	plan, err := session.Animations.Plan(draft)
	if err != nil {
		t.Fatal(err)
	}
	changes := plan.SPChanges()
	if len(changes) != 1 || !changes[0].Copied {
		t.Fatalf("changes = %+v", changes)
	}
	if err := session.Animations.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot().Data
	if len(after) <= sizeBefore {
		t.Fatal("the copy did not grow the image")
	}
	// The old list is unchanged and still named by class 0.
	old := f.GetPosition("animation_sp")
	want := make([]byte, 4)
	// #nosec G115 -- the fixture's own offset plus the cartridge window.
	binary.LittleEndian.PutUint32(want, uint32(0x08000000+old))
	if word := after[f.GetPosition("animation_class0_word"):][:4]; !bytes.Equal(
		word,
		want,
	) {
		t.Fatalf("class 0's word = % x", word)
	}
	entries, err := animation.ReadSP(after, 0x08000000+old)
	if err != nil {
		t.Fatal(err)
	}
	if entries[1].Animation != 2 {
		t.Fatalf("the shared list changed: %+v", entries)
	}
	// Class 1 names the copy, which holds the edit.
	copied, ok := classWordAt(after, f.GetPosition("animation_class1_word"))
	if !ok || int(copied) == 0x08000000+old {
		t.Fatalf("class 1's word = %#x", copied)
	}
	read, err := animation.ReadSP(after, int(copied))
	if err != nil {
		t.Fatal(err)
	}
	if read[1].Animation != 1 || read[0].Animation != 1 {
		t.Fatalf("the copy = %+v", read)
	}
	if !session.Document.Undo() {
		t.Fatal("the copy is not undoable")
	}
	if len(session.Document.Snapshot().Data) != sizeBefore {
		t.Fatal("undo left the copy behind")
	}
}

// classWordAt reads the cartridge address a class word holds.
func classWordAt(data []byte, at int) (uint32, bool) {
	if at < 0 || at+4 > len(data) {
		return 0, false
	}
	word := uint32(data[at]) | uint32(data[at+1])<<8 |
		uint32(data[at+2])<<16 | uint32(data[at+3])<<24
	return word, word != 0
}

// TestAnimationEditRefusesWhatItCannotExpress covers the refusals: a row the list does not
// hold, a selection outside one row's fields, and a name the fixed field cannot carry.
func TestAnimationEditRefusesWhatItCannotExpress(t *testing.T) {
	session := testutil.Open(t, testutil.NewAnimationFixture("FE8U"))
	draft := editorDraft(t, session)
	if err := draft.SetSPEntry(1, 2, 0, 0, 1); !errors.Is(
		err,
		animation.ErrSPEntry,
	) {
		t.Fatalf("missing row = %v", err)
	}
	if err := draft.SetSPEntry(1, 0, 0x100, 0, 1); !errors.Is(
		err,
		animation.ErrSPEntry,
	) {
		t.Fatalf("value out of range = %v", err)
	}
	if err := draft.SetSPEntry(1, 0, 0, 0, 0x10000); !errors.Is(
		err,
		animation.ErrSPEntry,
	) {
		t.Fatalf("animation out of range = %v", err)
	}
	if err := draft.SetName(0, "thirteen_char"); !errors.Is(err, animation.ErrName) {
		t.Fatalf("a name that does not fit = %v", err)
	}
	if err := draft.SetName(0, "曲"); !errors.Is(err, animation.ErrName) {
		t.Fatalf("a name outside the character set = %v", err)
	}
	if draft.Modified() {
		t.Fatal("a refused edit changed the draft")
	}
}
