package sound_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// firstTrack is the stream NewSongFixture writes for song 0's first track: a note
// with a seven-bit velocity, a wait, and the end of the track.
var firstTrack = []byte{
	0xD2,
	0x30,
	0x64,
	0x80,
	0xB1,
}

func trackDraft(t *testing.T, session *game.Session) *sound.Draft {
	t.Helper()
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	return draft
}

// TestTrackOperandEditPatchesOnlyTheBytesItChanges covers the cheap path: a value the
// command already carries is rewritten where it lies, so nothing moves and no other
// byte of the image changes.
func TestTrackOperandEditPatchesOnlyTheBytesItChanges(t *testing.T) {
	for _, version := range testutil.Games() {
		t.Run(version.Name, func(t *testing.T) {
			f := testutil.NewSongFixture(version.Name)
			session := testutil.Open(t, f)
			before := bytes.Clone(session.Document.Snapshot().Data)
			draft := trackDraft(t, session)
			tracks, err := draft.Tracks(0)
			if err != nil {
				t.Fatal(err)
			}
			if len(tracks) != 2 {
				t.Fatalf("tracks = %d, want 2", len(tracks))
			}
			if len(tracks[0].Commands) != 3 || tracks[0].Notes != 1 {
				t.Fatalf("first track = %+v", tracks[0])
			}
			if err := draft.SetOperand(0, 0, 0, 0, 0x40); err != nil {
				t.Fatal(err)
			}
			if err := draft.SetType(0, 0, 0, 0xD6); err != nil {
				t.Fatal(err)
			}
			if !draft.Modified() {
				t.Fatal("the draft does not report the edit")
			}
			plan, err := session.Songs.Plan(draft)
			if err != nil {
				t.Fatal(err)
			}
			if changes := plan.TrackChanges(); len(changes) != 1 ||
				changes[0].Relocated || changes[0].Before != 3 ||
				changes[0].After != 3 {
				t.Fatalf("changes = %+v", changes)
			}
			if err := session.Songs.Apply(plan); err != nil {
				t.Fatal(err)
			}
			after := session.Document.Snapshot().Data
			if len(after) != len(before) {
				t.Fatalf("size = %d, want %d", len(after), len(before))
			}
			want := []byte{0xD6, 0x40, 0x64}
			at := f.GetPosition("track_first")
			if !bytes.Equal(after[at:at+len(want)], want) {
				t.Fatalf("stream = %x", after[at:at+len(want)])
			}
			if moved := differing(after, before); !slices.Equal(
				moved,
				[]int{
					at,
					at + 1,
				},
			) {
				t.Fatalf("bytes changed outside the note: %v", moved)
			}
			if !session.Document.Undo() {
				t.Fatal("the edit is not undoable")
			}
			if !bytes.Equal(session.Document.Snapshot().Data, before) {
				t.Fatal("undo did not restore the stream")
			}
		})
	}
}

// differing lists the offsets two images disagree on, which is how the test states
// that an edit wrote nothing else.
func differing(a, b []byte) []int {
	var found []int
	for index := range a {
		if a[index] != b[index] {
			found = append(found, index)
		}
	}
	return found
}

// TestTrackOperandEditKeepsTheCommandWidth covers the range each operand accepts: the
// form the image wrote decides it, because a wider value would consume the byte after
// the command and shift every command that follows.
func TestTrackOperandEditKeepsTheCommandWidth(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, f)
	draft := trackDraft(t, session)
	// A velocity of 0x80 would turn the three-byte note into a two-byte one.
	if err := draft.SetOperand(
		0,
		0,
		0,
		1,
		0x80,
	); !errors.Is(
		err,
		sound.ErrTrackEdit,
	) {
		t.Fatalf("widening the velocity = %v", err)
	}
	// A key above 127 ends the command, so the form cannot carry it.
	if err := draft.SetOperand(
		0,
		0,
		0,
		0,
		0x90,
	); !errors.Is(
		err,
		sound.ErrTrackEdit,
	) {
		t.Fatalf("widening the key = %v", err)
	}
	if err := draft.SetType(
		0,
		0,
		2,
		0xB2,
	); !errors.Is(
		err,
		sound.ErrTrackEdit,
	) {
		t.Fatalf("retyping the end of the track = %v", err)
	}
	if draft.Modified() {
		t.Fatal("a refused edit changed the draft")
	}
}

// TestTrackWaitIndexEditChangesTheTicks covers the command whose own byte is a value:
// the wait index, not a tick count.
func TestTrackWaitIndexEditChangesTheTicks(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, f)
	draft := trackDraft(t, session)
	tracks, err := draft.Tracks(0)
	if err != nil {
		t.Fatal(err)
	}
	// The fixture's second track waits once for ten ticks: index 10 of the table.
	if tracks[1].Ticks != 10 {
		t.Fatalf("wait ticks = %d, want 10", tracks[1].Ticks)
	}
	if err := draft.SetType(0, 1, 0, 0x85); err != nil {
		t.Fatal(err)
	}
	tracks, err = draft.Tracks(0)
	if err != nil {
		t.Fatal(err)
	}
	if tracks[1].Ticks != 15 {
		t.Fatalf("wait ticks after edit = %d, want 15", tracks[1].Ticks)
	}
	plan, err := session.Songs.Plan(draft)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Size() != len(session.Document.Snapshot().Data) {
		t.Fatalf("plan size = %d", plan.Size())
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	if got := session.Document.Snapshot().Data[f.GetPosition("track_waiting")]; got != 0x85 {
		t.Fatalf("wait byte = %#x", got)
	}
}

// TestTrackInsertMovesTheStreamAndKeepsTheOldBytes covers the structural path: the
// rewritten stream is appended and the header's track word points at it, so a caller
// that still names the old bytes keeps playing them.
func TestTrackInsertMovesTheStreamAndKeepsTheOldBytes(t *testing.T) {
	for _, version := range testutil.Games() {
		t.Run(version.Name, func(t *testing.T) {
			f := testutil.NewSongFixture(version.Name)
			session := testutil.Open(t, f)
			sizeBefore := len(session.Document.Snapshot().Data)
			draft := trackDraft(t, session)
			if err := draft.InsertCommand(
				0,
				0,
				1,
				sound.CommandValue{
					Type: 0x85,
				},
			); err != nil {
				t.Fatal(err)
			}
			tracks, err := draft.Tracks(0)
			if err != nil {
				t.Fatal(err)
			}
			if len(tracks[0].Commands) != 4 || !tracks[0].Relocated {
				t.Fatalf("draft track = %+v", tracks[0])
			}
			plan, err := session.Songs.Plan(draft)
			if err != nil {
				t.Fatal(err)
			}
			changes := plan.TrackChanges()
			if len(changes) != 1 || !changes[0].Relocated ||
				changes[0].After != 4 {
				t.Fatalf("changes = %+v", changes)
			}
			if err := session.Songs.Apply(plan); err != nil {
				t.Fatal(err)
			}
			after := session.Document.Snapshot().Data
			if len(after) <= sizeBefore {
				t.Fatalf("the copy did not grow the image")
			}
			// The old stream stays where it was, byte for byte.
			at := f.GetPosition("track_first")
			if !bytes.Equal(after[at:at+len(firstTrack)], firstTrack) {
				t.Fatalf("old stream = %x", after[at:at+len(firstTrack)])
			}
			table, err := session.SongTable(after)
			if err != nil {
				t.Fatal(err)
			}
			moved := table.Songs[0].TrackList(after)
			want := []byte{
				0xD2,
				0x30,
				0x64,
				0x85,
				0x80,
				0xB1,
			}
			if moved[0].Length() != len(want) ||
				!bytes.Equal(after[moved[0].At:moved[0].End], want) {
				t.Fatalf("moved stream = %x", after[moved[0].At:moved[0].End])
			}
			if moved[1].Address != table.Songs[0].TrackAddresses(after)[1] {
				t.Fatal("the second track moved")
			}
			if !session.Document.Undo() {
				t.Fatal("the insert is not undoable")
			}
			restored := session.Document.Snapshot().Data
			if len(restored) != sizeBefore {
				t.Fatalf("undo left the copy behind: %d", len(restored))
			}
			if !bytes.Equal(restored, firstImage(t, session, f)) {
				t.Fatal("undo did not restore the header word")
			}
		})
	}
}

// firstImage re-reads the fixture's own bytes through a second session, which is what
// the undone document must match.
func firstImage(
	t *testing.T,
	session *game.Session,
	f *testutil.FixtureBuilder,
) []byte {
	t.Helper()
	return testutil.Open(t, f).Document.Snapshot().Data
}

// TestTrackInsertRefusesAStreamThatWouldReadBackDifferently covers the check that makes
// structural edits safe: an abbreviated repeat names what the command before it wrote,
// so removing that command changes what the byte means.
func TestTrackInsertRefusesAStreamThatWouldReadBackDifferently(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	// A volume, then a one-byte repeat of it: the pinned reader only accepts the second
	// byte as a repeat because the volume command came first.
	f.WriteAt(0x187000, []byte{
		0xBE,
		0x50,
		0x40,
		0x90,
		0xB1,
	})
	session := testutil.Open(t, f)
	draft := trackDraft(t, session)
	tracks, err := draft.Tracks(0)
	if err != nil {
		t.Fatal(err)
	}
	if !tracks[0].Commands[1].Abbreviated {
		t.Fatalf("stream = %+v", tracks[0].Commands)
	}
	if err := draft.DeleteCommand(0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Songs.Plan(
		draft,
	); !errors.Is(
		err,
		sound.ErrTrackReadback,
	) {
		t.Fatalf("read-back = %v", err)
	}
	// A command placed after the end of the track is unreachable, so the same check
	// refuses it rather than writing bytes nothing plays.
	reset := trackDraft(t, session)
	if err := reset.InsertCommand(
		0,
		0,
		4,
		sound.CommandValue{
			Type: 0xB1,
		},
	); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Songs.Plan(
		reset,
	); !errors.Is(
		err,
		sound.ErrTrackReadback,
	) {
		t.Fatalf("command after the end = %v", err)
	}
}

// TestTrackStructureRefusesCrossTrackJumps covers the boundary of this slice: a song
// whose tracks jump into each other cannot move one of them, because the moved copy
// would no longer be the stream the other track plays.
func TestTrackStructureRefusesCrossTrackJumps(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	loop := []byte{
		0xB3,
		0x00,
		0x80,
		0x18,
		0x08,
		0xB1,
	}
	f.WriteAt(0x187000, loop)
	session := testutil.Open(t, f)
	draft := trackDraft(t, session)
	tracks, err := draft.Tracks(0)
	if err != nil {
		t.Fatal(err)
	}
	if tracks[0].Commands[0].Kind() != sound.CommandCall {
		t.Fatalf("first command = %+v", tracks[0].Commands[0])
	}
	if err := draft.DeleteCommand(0, 1, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Songs.Plan(
		draft,
	); !errors.Is(
		err,
		sound.ErrTrackShared,
	) {
		t.Fatalf("cross-track move = %v", err)
	}
}

// TestTrackValueEditIsRefusedWhenAnotherSongNamesTheBytes covers sharing: the same
// track bytes named by two songs cannot be rewritten in place, but a rewrite that
// appends its own copy only takes the one row it belongs to.
func TestTrackValueEditIsRefusedWhenAnotherSongNamesTheBytes(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	// Song 2 names song 0's first track as its own.
	f.WritePointer(f.GetPosition("song_second")+8, f.GetPosition("track_first"))
	session := testutil.Open(t, f)
	draft := trackDraft(t, session)
	if err := draft.SetOperand(0, 0, 0, 1, 0x60); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Songs.Plan(draft); !errors.Is(err, romwrite.ErrClaim) {
		t.Fatalf("in-place edit of a shared track = %v", err)
	}
	moved := trackDraft(t, session)
	if err := moved.InsertCommand(
		0,
		0,
		1,
		sound.CommandValue{
			Type: 0x85,
		},
	); err != nil {
		t.Fatal(err)
	}
	plan, err := session.Songs.Plan(moved)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot().Data
	table, err := session.SongTable(after)
	if err != nil {
		t.Fatal(err)
	}
	if table.Songs[2].TrackList(after)[0].At != f.GetPosition("track_first") {
		t.Fatal("the other song's track moved with the copy")
	}
	if table.Songs[0].TrackList(after)[0].At == f.GetPosition("track_first") {
		t.Fatal("the edited song kept the old stream")
	}
}

// TestTrackLoopTargetEditKeepsTheStreamInsideItself covers a jump operand the operator
// retargets: the word is rewritten as an address, and a target outside the image is
// refused rather than encoded.
func TestTrackLoopTargetEditKeepsTheStreamInsideIt(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	// A loop to the note at the start of the same track.
	f.WriteAt(
		0x187000,
		[]byte{
			0xD2,
			0x30,
			0x64,
			0xB2,
			0x00,
			0x70,
			0x18,
			0x08,
			0xB1,
		},
	)
	session := testutil.Open(t, f)
	draft := trackDraft(t, session)
	tracks, err := draft.Tracks(0)
	if err != nil {
		t.Fatal(err)
	}
	if tracks[0].Commands[1].Kind() != sound.CommandLoop ||
		tracks[0].Commands[1].Operands[0] != 0x187000 {
		t.Fatalf("loop = %+v", tracks[0].Commands[1])
	}
	if err := draft.SetOperand(0, 0, 1, 0, 0x07FFFFF0); !errors.Is(
		err,
		sound.ErrTrackTarget,
	) {
		t.Fatalf("unresolved target = %v", err)
	}
	target := f.GetPosition("track_waiting")
	if err := draft.SetOperand(0, 0, 1, 0, target); err != nil {
		t.Fatal(err)
	}
	plan, err := session.Songs.Plan(draft)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot().Data
	word := after[0x187004:0x187008]
	want := make([]byte, 4)
	binary.LittleEndian.PutUint32(
		want,
		uint32(0x08000000+target),
	) // #nosec G115 -- the address is inside the image.
	if !slices.Equal(word, want) {
		t.Fatalf("loop word = %x, want %x", word, want)
	}
}

// TestTrackResetKeepsTheDraftButDropsTheEdit covers the cancel path a page offers: the
// commands go back to what the image holds without closing the draft.
func TestTrackResetKeepsTheDraftButDropsTheEdit(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, f)
	draft := trackDraft(t, session)
	if err := draft.InsertCommand(0, 0, 0, sound.CommandValue{
		Type: 0xD0,
		Operands: []int{
			0x30,
			0x60,
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := draft.SetOperand(0, 1, 1, 0, 0x40); err != nil {
		t.Fatal(err)
	}
	if !draft.Modified() {
		t.Fatal("the draft holds no edit")
	}
	if err := draft.ResetTrack(0, 0); err != nil {
		t.Fatal(err)
	}
	if err := draft.ResetTrack(0, 1); err != nil {
		t.Fatal(err)
	}
	if draft.Modified() {
		t.Fatal("reset kept an edit")
	}
	tracks, err := draft.Tracks(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks[0].Commands) != 3 || tracks[0].Relocated {
		t.Fatalf("first track after reset = %+v", tracks[0])
	}
}
