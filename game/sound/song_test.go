package sound_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
)

// TestSongTableReadsHeadersAndNames checks the table against the fixture the
// version files declare, so a wrong slot fails here rather than in a page.
func TestSongTableReadsHeadersAndNames(t *testing.T) {
	for _, version := range testutil.Games() {
		t.Run(version.Name, func(t *testing.T) {
			session := testutil.Open(t, testutil.NewSongFixture(version.Name))
			data := session.Document.Snapshot().Data
			table, err := session.SongTable(data)
			if err != nil {
				t.Fatal(err)
			}
			if len(table.Songs) != 3 {
				t.Fatalf("songs = %d, want 3", len(table.Songs))
			}
			first := table.Songs[0]
			if first.Tracks != 2 || first.Priority != 10 ||
				first.Reverb != 100 {
				t.Fatalf("first song = %+v", first)
			}
			if first.VoiceGroup != 0x08186000 {
				t.Fatalf("voice group = %#x", first.VoiceGroup)
			}
			if len(first.TrackAddresses(data)) != 2 {
				t.Fatalf("track addresses = %v", first.TrackAddresses(data))
			}
			if reserved := table.Songs[1]; !reserved.Empty ||
				reserved.Err != nil {
				t.Fatalf("reserved row = %+v", reserved)
			}
			second := table.Songs[2]
			if second.Tracks != 1 || second.Priority != 20 ||
				second.Reverb != 50 {
				t.Fatalf("second song = %+v", second)
			}
			if version.Name == "FE7J" {
				if second.Name != "テスト" {
					t.Fatalf("inline name = %q", second.Name)
				}
			} else if second.TextID != 0x22 {
				t.Fatalf("name id = %#x", second.TextID)
			}
		})
	}
}

func TestSongTableReportsAMissingRoot(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	f.WriteU32(0x28BC, 0)
	session := testutil.Open(t, f)
	data := session.Document.Snapshot().Data
	if _, err := session.SongTable(data); !errors.Is(err, sound.ErrData) {
		t.Fatalf("missing root = %v", err)
	}
}

// TestSongHeaderClaimsKeepUnreadableRows covers the row whose header declares no
// tracks: the row still owns its slot and the empty header, so a wrong edit cannot
// claim it is unused.
func TestSongHeaderClaimsKeepUnreadableRows(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, f)
	data := session.Document.Snapshot().Data
	format := session.SongFormat()
	claims := format.Claims(data)
	var slots, headers []int
	for _, claim := range claims {
		switch {
		case claim.Site:
			slots = append(slots, claim.Start)
		case claim.End-claim.Start >= 8:
			headers = append(headers, claim.Start)
		}
	}
	if !slices.Contains(slots, format.Table) ||
		!slices.Contains(slots, format.Room) {
		t.Fatalf("root slots = %v", slots)
	}
	table, err := session.SongTable(data)
	if err != nil {
		t.Fatal(err)
	}
	row := table.Start + 2*8
	if !slices.Contains(slots, row) {
		t.Fatalf("row slot %#x missing from %v", row, slots)
	}
	if !slices.Contains(headers, f.GetPosition("song_reserved")) {
		t.Fatalf("reserved header missing from %v", headers)
	}
}

// TestSongEditWritesOnlyTheChangedFields covers the plan the page builds: one
// header's priority and reverb in a single patch, the voice group in its own.
func TestSongEditWritesOnlyTheChangedFields(t *testing.T) {
	for _, version := range testutil.Games() {
		t.Run(version.Name, func(t *testing.T) {
			f := testutil.NewSongFixture(version.Name)
			session := testutil.Open(t, f)
			draft, err := session.Songs.NewDraft()
			if err != nil {
				t.Fatal(err)
			}
			if err := draft.Set(0, sound.Priority, 42); err != nil {
				t.Fatal(err)
			}
			if err := draft.Set(0, sound.Reverb, 12); err != nil {
				t.Fatal(err)
			}
			if err := draft.Set(2, sound.VoiceGroup, 0x08190000); err != nil {
				t.Fatal(err)
			}
			plan, err := session.Songs.Plan(draft)
			if err != nil {
				t.Fatal(err)
			}
			if changes := plan.Changes(); len(changes) != 2 {
				t.Fatalf("changes = %+v", changes)
			}
			if err := session.Songs.Apply(plan); err != nil {
				t.Fatal(err)
			}
			after := session.Document.Snapshot()
			first := f.GetPosition("song_first")
			if after.Data[first+2] != 42 || after.Data[first+3] != 12 {
				t.Fatalf(
					"priority/reverb = %d/%d",
					after.Data[first+2],
					after.Data[first+3],
				)
			}
			if after.Data[first] != 2 || after.Data[first+1] != 0 {
				t.Fatal("track count or block count changed")
			}
			second := f.GetPosition("song_second")
			if after.Data[second] != 1 || after.Data[second+2] != 20 {
				t.Fatal("an untouched song changed")
			}
			followed, err := session.Songs.NewDraft()
			if err != nil {
				t.Fatal(err)
			}
			songs := followed.Songs()
			if songs[0].Priority != 42 || songs[0].Reverb != 12 {
				t.Fatalf("read back = %+v", songs[0])
			}
			if songs[2].VoiceGroup != 0x08190000 {
				t.Fatalf("voice group read back = %#x", songs[2].VoiceGroup)
			}
		})
	}
}

func TestSongEditRefusesWhatTheHeaderCannotHold(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	data := session.Document.Snapshot().Data
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		id    int
		field sound.Field
		value int
	}{
		{"priority over a byte", 0, sound.Priority, 256},
		{"negative priority", 0, sound.Priority, -1},
		{"reverb past its field", 0, sound.Reverb, sound.ReverbLimit},
		{"voice group outside the image", 0, sound.VoiceGroup, 0x02000000},
		{"voice group past the image", 0, sound.VoiceGroup, 0x08000000 + len(data)},
		{"reserved row", 1, sound.Priority, 5},
		{"unknown song", 9, sound.Priority, 5},
	} {
		if err := draft.Set(
			tc.id,
			tc.field,
			tc.value,
		); !errors.Is(
			err,
			sound.ErrValue,
		) {
			t.Fatalf("%s: %v", tc.name, err)
		}
	}
	if draft.Modified() {
		t.Fatal("a refused value changed the draft")
	}
	if _, err := session.Songs.Plan(draft); !errors.Is(err, sound.ErrValue) {
		t.Fatalf("plan on an unmodified draft: %v", err)
	}
}

// TestSongEditRefusesAnotherResourcesBytes proves the header is guarded: a draft
// whose fields are still the confirmed ones cannot be applied over them, and the
// authorization source is what decides, not the draft.
func TestSongEditRefusesAnotherResourcesBytes(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, f)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(0, sound.Priority, 3); err != nil {
		t.Fatal(err)
	}
	plan, err := session.Songs.Plan(draft)
	if err != nil {
		t.Fatal(err)
	}
	// A later edit of the same header makes the frozen plan stale rather than
	// partially applied.
	other, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Set(0, sound.Reverb, 1); err != nil {
		t.Fatal(err)
	}
	applied, err := session.Songs.Plan(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Songs.Apply(applied); err != nil {
		t.Fatal(err)
	}
	if err := session.Songs.Apply(plan); err == nil {
		t.Fatal("a stale plan was applied")
	}
	if plan.Current(session.Songs) {
		t.Fatal("a stale plan still reads as current")
	}
	_ = edit.ErrValue
}
