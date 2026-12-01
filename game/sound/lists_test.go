package sound_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
)

// openLists reads the three lists of one version's fixture.
func openLists(t *testing.T, version string) (*game.Session, *sound.Lists) {
	t.Helper()
	session := testutil.Open(t, testutil.NewSoundListFixture(version))
	return session, session.SoundLists
}

// TestSoundListsReadTheRowsTheVersionDeclares covers the three scans: the boss music table
// stops at its end mark, the sound room backgrounds stop at a row of FF bytes, and the class
// footstep list has the row count the footstep patch wrote.
func TestSoundListsReadTheRowsTheVersionDeclares(t *testing.T) {
	for _, version := range testutil.Games() {
		t.Run(version.Name, func(t *testing.T) {
			session, lists := openLists(t, version.Name)
			draft, err := lists.NewDraft()
			if err != nil {
				t.Fatal(err)
			}
			format := session.SongFormat()
			boss := draft.Boss()
			rooms := draft.RoomCGs()
			feet := draft.FootSteps()
			if version.Name == "FE6" {
				// FE6 declares none of the three, which is a state rather than damage.
				if len(boss) != 0 || len(rooms) != 0 || len(feet) != 0 {
					t.Fatalf("FE6 lists = %d/%d/%d", len(boss), len(rooms), len(feet))
				}
				return
			}
			if len(boss) != 2 {
				t.Fatalf("boss rows = %+v", boss)
			}
			if boss[0].Character != 1 || boss[0].Song != 2 ||
				boss[1].Character != 5 || boss[1].Song != 3 {
				t.Fatalf("boss rows = %+v", boss)
			}
			if format.RoomCG == 0 {
				if len(rooms) != 0 {
					t.Fatalf("%s has a background list: %+v", version.Name, rooms)
				}
			} else if len(rooms) != 2 || rooms[0].CG != 7 || rooms[1].CG != 9 {
				t.Fatalf("sound room rows = %+v", rooms)
			}
			if format.FootSteps == 0 {
				if len(feet) != 0 {
					t.Fatalf("%s has a footstep list: %+v", version.Name, feet)
				}
				return
			}
			if len(feet) != 3 {
				t.Fatalf("footstep rows = %+v", feet)
			}
			// Row zero is the class the patch's switch statement starts at.
			if feet[0].Class != 25 || feet[2].Class != 27 {
				t.Fatalf("footstep classes = %+v", feet)
			}
			first := 0x08000000 +
				testutil.NewSoundListFixture(version.Name).
					GetPosition("sound_foot_first")
			if feet[0].Address != first || feet[1].Address == first ||
				feet[2].Address != first {
				t.Fatalf("footstep rows = %+v", feet)
			}
			if groups := draft.FootStepGroups(); len(groups) != 2 {
				t.Fatalf("footstep groups = %v", groups)
			}
		})
	}
}

// TestSoundListsWriteOneValuePerRow covers the write path: a song and a footstep group each
// replace the word the row holds, and nothing else in the image moves.
func TestSoundListsWriteOneValuePerRow(t *testing.T) {
	session, lists := openLists(t, "FE8U")
	before := session.Document.Snapshot()
	draft, err := lists.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.SetBossSong(1, 9); err != nil {
		t.Fatal(err)
	}
	group := draft.FootStepGroups()[1]
	if err := draft.SetFootStep(0, group); err != nil {
		t.Fatal(err)
	}
	plan, err := lists.Plan(draft)
	if err != nil {
		t.Fatal(err)
	}
	if changes := plan.Changes(); len(changes) != 2 {
		t.Fatalf("changes = %+v", changes)
	}
	if err := lists.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot()
	if len(after.Data) != len(before.Data) {
		t.Fatal("a list edit changed the file length")
	}
	fixture := testutil.NewSoundListFixture("FE8U")
	bossAt := fixture.GetPosition("sound_boss_rows") + sound.BossRowSize
	if got := binary.LittleEndian.Uint32(after.Data[bossAt+4:]); got != 9 {
		t.Fatalf("boss song = %d", got)
	}
	footAt := fixture.GetPosition("sound_foot_rows")
	if got := int(binary.LittleEndian.Uint32(after.Data[footAt:])); got != group {
		t.Fatalf("footstep address = %#x, want %#x", got, group)
	}
	changed := 0
	for index := range before.Data {
		if before.Data[index] != after.Data[index] {
			changed++
		}
	}
	// The song word and the footstep pointer differ in one byte each: the fixture's two groups
	// share their other bytes.
	if changed != 2 {
		t.Fatalf("bytes changed = %d", changed)
	}
	if !session.Document.Undo() {
		t.Fatal("the edit is not undoable")
	}
	if !bytes.Equal(before.Data, session.Document.Snapshot().Data) {
		t.Fatal("undo did not restore the lists")
	}
}

// TestSoundListsRefuseWhatTheyCannotWrite covers the boundaries: a row the list does not hold,
// a footstep group no row names, an unmodified draft, and an image whose footstep patch is not
// installed.
func TestSoundListsRefuseWhatTheyCannotWrite(t *testing.T) {
	_, lists := openLists(t, "FE8U")
	draft, err := lists.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lists.Plan(draft); err == nil {
		t.Fatal("an unmodified draft planned an edit")
	}
	if err := draft.SetBossSong(99, 1); !errors.Is(err, sound.ErrListValue) {
		t.Fatalf("missing boss row = %v", err)
	}
	if err := draft.SetBossSong(0, -1); !errors.Is(err, sound.ErrListValue) {
		t.Fatalf("negative song = %v", err)
	}
	if err := draft.SetFootStep(0, 0x08000000); !errors.Is(
		err,
		sound.ErrListValue,
	) {
		t.Fatalf("a group no row names = %v", err)
	}
	if draft.Modified() {
		t.Fatal("a refused edit reached the draft")
	}
	// An image without the footstep patch has no list, and no write target either.
	plain, err := testutil.Open(t, testutil.NewSongFixture("FE8U")).SoundLists.
		NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.FootSteps()) != 0 {
		t.Fatalf("footstep rows without the patch = %+v", plain.FootSteps())
	}
	if err := plain.SetFootStep(0, 0x08000000); !errors.Is(
		err,
		sound.ErrListValue,
	) {
		t.Fatalf("footstep write without a list = %v", err)
	}
}
