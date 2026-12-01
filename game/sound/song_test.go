package sound_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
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

// TestVoiceGroupReadsTones covers the type byte the pinned editor classifies and the
// three parameter bytes it shows for every type.
func TestVoiceGroupReadsTones(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	data := session.Document.Snapshot().Data
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	group, err := draft.Group(0)
	if err != nil {
		t.Fatal(err)
	}
	if group.Address != 0x08186000 {
		t.Fatalf("address = %#x", group.Address)
	}
	if len(group.Tones) != sound.MaxTones {
		t.Fatalf("tones = %d", len(group.Tones))
	}
	kinds := []sound.ToneKind{
		sound.ToneDirectSound,
		sound.ToneSquare,
		sound.ToneKeysplit,
		sound.ToneDrum,
		sound.ToneUnknown,
	}
	for index, kind := range kinds {
		if tone := group.Tones[index]; tone.Kind != kind {
			t.Fatalf("tone %d kind = %v, want %v", index, tone.Kind, kind)
		}
	}
	first := group.Tones[0]
	if first.Key != 0x3C || first.Length != 0x80 || first.Pan != 0x40 {
		t.Fatalf("first tone = %+v", first)
	}
	if !first.Pointed(data, 0) || first.Err != nil {
		t.Fatal("a resolvable wave pointer was reported as damage")
	}
	if !group.Tones[2].Pointed(data, 1) {
		t.Fatal("the keysplit's second word did not resolve")
	}
	// Song 2 names a group whose wave pointer is zero.
	broken, err := draft.Group(2)
	if err != nil {
		t.Fatal(err)
	}
	if broken.Tones[0].Err == nil {
		t.Fatal("an unresolvable wave pointer was accepted")
	}
}

// TestToneEditWritesTheParameterBytes covers the only tone bytes a draft owns.
func TestToneEditWritesTheParameterBytes(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, f)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := draft.Group(0); err != nil {
		t.Fatal(err)
	}
	for field, value := range map[sound.ToneField]int{
		sound.ToneKey:    0x41,
		sound.ToneLength: 0x20,
		sound.TonePan:    0x7F,
	} {
		if err := draft.SetTone(0, 0, field, value); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := session.Songs.Plan(draft)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot()
	tone := f.GetPosition("voice_group_first")
	if after.Data[tone+1] != 0x41 || after.Data[tone+2] != 0x20 ||
		after.Data[tone+3] != 0x7F {
		t.Fatalf("parameters = %x %x %x",
			after.Data[tone+1], after.Data[tone+2], after.Data[tone+3])
	}
	if after.Data[tone] != 0x00 || after.Data[tone+4] != 0x00 {
		t.Fatal("the type byte or the pointer moved")
	}
}

func TestToneEditRefusesWhatItCannotPlace(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := draft.Group(0); err != nil {
		t.Fatal(err)
	}
	// Song 1 is a reserved row, so its group was never read.
	for _, tc := range []struct {
		name  string
		song  int
		index int
		field sound.ToneField
		value int
	}{
		{"reserved song", 1, 0, sound.ToneKey, 1},
		{"tone without a group read", 2, 0, sound.ToneKey, 1},
		{"index past the table", 0, sound.MaxTones, sound.ToneKey, 1},
		{"unknown type", 0, 4, sound.ToneKey, 1},
		{"value over a byte", 0, 0, sound.ToneKey, 256},
		{"negative value", 0, 0, sound.TonePan, -1},
	} {
		if err := draft.SetTone(
			tc.song,
			tc.index,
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
		t.Fatal("a refused tone value changed the draft")
	}
	broken, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := broken.Group(2); err != nil {
		t.Fatal(err)
	}
	if err := broken.SetTone(
		2,
		0,
		sound.ToneKey,
		5,
	); !errors.Is(
		err,
		sound.ErrValue,
	) {
		t.Fatalf("tone with an unresolvable pointer: %v", err)
	}
}

// TestVoiceGroupClaimsAreShared covers the sharing retail tables do: two songs that
// name one group must not claim each other's bytes.
func TestVoiceGroupClaimsAreShared(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, f)
	data := session.Document.Snapshot().Data
	claims := session.SongFormat().Claims(data)
	var owners map[int]romwrite.Owner
	for _, claim := range claims {
		if claim.Owner.Resource != "voicegroup" {
			continue
		}
		if owners == nil {
			owners = make(map[int]romwrite.Owner)
		}
		if existing, ok := owners[claim.Start]; ok && existing != claim.Owner {
			t.Fatalf(
				"%#x claimed twice by %v and %v",
				claim.Start,
				existing,
				claim.Owner,
			)
		}
		owners[claim.Start] = claim.Owner
	}
	at, ok := sound.Resolves(data, 0x08186000)
	if !ok {
		t.Fatal("the fixture's voice group does not resolve")
	}
	if _, ok := owners[at]; !ok {
		t.Fatalf("voice group %#x is not claimed", at)
	}
}

// TestTrackWalkFindsTheEndOfTheStream covers the width rules that decide where a
// track stops: a note whose third byte decides whether a fourth follows, a wait, and
// the FINE command.
func TestTrackWalkFindsTheEndOfTheStream(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	data := session.Document.Snapshot().Data
	table, err := session.SongTable(data)
	if err != nil {
		t.Fatal(err)
	}
	first := table.Songs[0].TrackList(data)
	if len(first) != 2 {
		t.Fatalf("tracks = %d", len(first))
	}
	track := first[0]
	if !track.Terminated || track.Err != nil {
		t.Fatalf("terminated=%v err=%v", track.Terminated, track.Err)
	}
	if track.At != 0x187000 || track.Length() != 5 {
		t.Fatalf("extent = %#x..%#x", track.At, track.End)
	}
	if track.Notes != 1 || track.Ticks != 0 {
		t.Fatalf("notes/ticks = %d/%d", track.Notes, track.Ticks)
	}
	// One note command, a wait and the FINE.
	if len(track.Commands) != 3 {
		t.Fatalf("commands = %+v", track.Commands)
	}
	if note := track.Commands[0]; len(note.Operands) != 2 ||
		note.Operands[0] != 0x30 || note.Operands[1] != 0x64 {
		t.Fatalf("note = %+v", note)
	}
	// The waiting track reads its wait before the note: 0x8A is ten ticks.
	waiting := first[1]
	if waiting.Ticks != 10 || waiting.Notes != 1 {
		t.Fatalf("waiting track = %+v", waiting)
	}
	// Song 2's single track is an empty stream.
	empty := table.Songs[2].TrackList(data)
	if len(empty) != 1 || !empty[0].Terminated || empty[0].Notes != 0 {
		t.Fatalf("empty track = %+v", empty)
	}
}

// TestTrackWalkReportsWhatLeavesTheImage covers a stream with no FINE: the walk keeps
// what it read and says the end was not found, instead of inventing a length.
func TestTrackWalkReportsWhatLeavesTheImage(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	// One wait and nothing else: the stream runs into the end of the image because no
	// FINE command ends it. The track starts near the end so the walk stays short.
	slot := f.GetPosition("song_first") + 8
	end := len(f.Bytes()) - 4
	f.WritePointer(slot, end-1)
	f.WriteAt(end-1, []byte{0x81, 0x81})
	session := testutil.Open(t, f)
	data := session.Document.Snapshot().Data
	table, err := session.SongTable(data)
	if err != nil {
		t.Fatal(err)
	}
	track := table.Songs[0].TrackList(data)[0]
	if track.Terminated || !errors.Is(track.Err, sound.ErrTrack) {
		t.Fatalf("terminated=%v err=%v", track.Terminated, track.Err)
	}
	// The walk stops at the command it cannot finish, so the end is at most the image
	// size and the bytes it did read are kept.
	if track.Length() == 0 || track.End > len(data) || track.End < end-2 {
		t.Fatalf("end=%#x image=%#x", track.End, len(data))
	}
}

// TestTrackClaimsCoverTheWalkedBytes covers the claim a walked track buys: the word
// is a pointer position and what it names is declared, so neither a dangling
// reference nor an unclaimed payload is reported for it.
func TestTrackClaimsCoverTheWalkedBytes(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, f)
	data := session.Document.Snapshot().Data
	claims := session.SongFormat().Claims(data)
	at := f.GetPosition("track_first")
	var sites, payloads bool
	for _, claim := range claims {
		if claim.Site && claim.Start == f.GetPosition("song_first")+8 {
			sites = true
		}
		if !claim.Site && claim.Start == at && claim.End == at+5 {
			payloads = true
		}
	}
	if !sites || !payloads {
		t.Fatalf("track word site=%v payload=%v", sites, payloads)
	}
}

// TestDuplicateCopiesIntoTheReservedRow covers the copy this domain can make safely: a
// song's header, tracks and voice group into free space, with the table row its own
// row of the copy.
func TestDuplicateCopiesIntoTheReservedRow(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	at := f.GetPosition("track_first")
	// A loop at the end of the track, so the copy has an address to rewrite.
	f.WriteAt(at, []byte{
		0xD2, 0x30, 0x64, 0x80,
		0xB2, 0x00, 0x00, 0x00, 0x00,
		0xB1,
	})
	f.WriteU32(at+5, testutil.PointerWord(at))
	session := testutil.Open(t, f)
	before := session.Document.Snapshot()
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	plan, copy, err := session.Songs.PlanDuplicate(draft, 0)
	if err != nil {
		t.Fatal(err)
	}
	if copy.Target != 1 || len(copy.Tracks) != 2 || copy.Header <= 0 {
		t.Fatalf("copy = %+v", copy)
	}
	if copy.VoiceGroup <= 0 {
		t.Fatal("the voice group was not copied")
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot()
	table, err := session.SongTable(after.Data)
	if err != nil {
		t.Fatal(err)
	}
	origin := table.Songs[0]
	clone := table.Songs[1]
	if clone.Empty || clone.Err != nil {
		t.Fatalf("copy row = %+v", clone)
	}
	if clone.Tracks != origin.Tracks || clone.Priority != origin.Priority ||
		clone.Reverb != origin.Reverb {
		t.Fatalf("copy header = %+v", clone)
	}
	if clone.HeaderAt == origin.HeaderAt {
		t.Fatal("the copy shares the source header")
	}
	if clone.VoiceGroup == origin.VoiceGroup {
		t.Fatal("the copy shares the source voice group")
	}
	// The original keeps playing the same bytes it did.
	if string(after.Data[origin.TrackSlots[0]:origin.TrackSlots[0]+4]) !=
		string(before.Data[origin.TrackSlots[0]:origin.TrackSlots[0]+4]) {
		t.Fatal("the source track was repointed")
	}
	source := origin.TrackList(after.Data)[0]
	copied := clone.TrackList(after.Data)[0]
	if copied.Err != nil || !copied.Terminated {
		t.Fatalf("copied track = %+v", copied)
	}
	if copied.Length() != source.Length() {
		t.Fatalf("copied %d bytes of %d", copied.Length(), source.Length())
	}
	// The loop inside the copied track targets the copy, not the source.
	var rewritten, original int
	for _, command := range copied.Commands {
		if command.Type == 0xB2 {
			rewritten = command.Operands[0]
		}
	}
	for _, command := range source.Commands {
		if command.Type == 0xB2 {
			original = command.Operands[0]
		}
	}
	if rewritten != copied.At || original != source.At {
		t.Fatalf("loop target = %#x (want %#x), source %#x (want %#x)",
			rewritten, copied.At, original, source.At)
	}
}

// TestDuplicateDuplicationCarriesTheVoiceGroupPointers covers what the copy shares: a
// voice group's sample words still name the data the source plays, so the copy reports
// them rather than moving them.
func TestDuplicateDuplicationCarriesTheVoiceGroupPointers(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	_, copy, err := session.Songs.PlanDuplicate(draft, 0)
	if err != nil {
		t.Fatal(err)
	}
	if copy.VoiceGroupPtrs == 0 {
		t.Fatal("the voice group's sample words were not reported")
	}
}

func TestDuplicateRefusesWhatItCannotCopy(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	// Row 1 is reserved, so there is nothing to copy from it.
	if _, _, err := session.Songs.PlanDuplicate(
		draft,
		1,
	); !errors.Is(
		err,
		sound.ErrCopy,
	) {
		t.Fatalf("copying a reserved row: %v", err)
	}
	// Filling the last reserved row leaves no destination.
	filled := testutil.NewSongFixture("FE8U")
	row := filled.GetPosition("song_rows") + 8
	filled.WritePointer(row, 0x181000)
	session = testutil.Open(t, filled)
	draft, err = session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := session.Songs.PlanDuplicate(
		draft,
		0,
	); !errors.Is(
		err,
		sound.ErrNoFreeRow,
	) {
		t.Fatalf("no free row: %v", err)
	}
}

// TestImportCopiesFromAnotherImage covers the cross-image case: the song's own payloads
// move, and the samples its voice group names are checked to exist unchanged.
func TestImportCopiesFromAnotherImage(t *testing.T) {
	source := testutil.NewSongFixture("FE8U")
	source.WriteU8(source.GetPosition("song_first")+2, 77)
	foreign := source.Bytes()
	target := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, target)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	plan, copy, err := session.Songs.PlanImport(draft, foreign, 0)
	if err != nil {
		t.Fatal(err)
	}
	if copy.Target != 1 || copy.Header <= 0 || len(copy.Tracks) != 2 {
		t.Fatalf("copy = %+v", copy)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot()
	table, err := session.SongTable(after.Data)
	if err != nil {
		t.Fatal(err)
	}
	imported := table.Songs[1]
	if imported.Empty || imported.Err != nil {
		t.Fatalf("imported row = %+v", imported)
	}
	if imported.Priority != 77 {
		t.Fatalf("priority = %d, want the source's 77", imported.Priority)
	}
	// The track bytes are the source's, not the target's.
	copied := imported.TrackList(after.Data)[0]
	if copied.Err != nil || !copied.Terminated || copied.Length() != 5 {
		t.Fatalf("copied track = %+v", copied)
	}
	sourceTrack := foreign[source.GetPosition("track_first"):]
	if string(after.Data[copied.At:copied.End]) != string(sourceTrack[:5]) {
		t.Fatal("the copied track is not the source's bytes")
	}
}

// TestImportCarriesSamplesTheImageDoesNotHold covers the cross-image case with different
// sample data: the record the source names is appended and the copy's own row is pointed
// at it, while the bytes this image held under that address stay as they were.
func TestImportCarriesSamplesTheImageDoesNotHold(t *testing.T) {
	source := testutil.NewSongFixture("FE8U")
	record := []byte{
		0x00, 0x00, 0x00, 0x00,
		0x00, 0x40, 0x1F, 0x00, // 8000 << 10
		0x00, 0x00, 0x00, 0x00,
		0x04, 0x00, 0x00, 0x00, // four samples declared
		0x11, 0x22, 0x33, 0x44,
	}
	source.WriteAt(0x18B000, record)
	foreign := source.Bytes()
	target := testutil.NewSongFixture("FE8U")
	target.WriteAt(0x18B000, []byte{0x01, 0x02, 0x03, 0x04})
	session := testutil.Open(t, target)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	sizeBefore := len(session.Document.Snapshot().Data)
	plan, copy, err := session.Songs.PlanImport(draft, foreign, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The direct sound row is carried; the keysplit and drum rows already hold zero bytes
	// here, which is what their tables happen to be in this fixture.
	if !copy.Foreign || copy.Samples != 1 || copy.SampleBytes != len(record) ||
		copy.SharedSamples != 2 {
		t.Fatalf("copy = %+v", copy)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	data := session.Document.Snapshot().Data
	table, err := session.SongTable(data)
	if err != nil {
		t.Fatal(err)
	}
	imported := table.Songs[copy.Target]
	group, err := sound.ReadGroup(data, imported.VoiceGroup)
	if err != nil {
		t.Fatal(err)
	}
	carried := int(group.Tones[0].Words[0])
	if carried == 0x0818B000 || carried < 0x08000000+sizeBefore-4 {
		t.Fatalf("tone 0 names %#x", carried)
	}
	at, ok := sound.Resolves(data, carried)
	if !ok || string(data[at:at+len(record)]) != string(record) {
		t.Fatal("the carried record is not the source's bytes")
	}
	if string(
		data[0x18B000:0x18B004],
	) != string(
		[]byte{0x01, 0x02, 0x03, 0x04},
	) {
		t.Fatal("the import overwrote the record this image held")
	}
	if !session.Document.Undo() {
		t.Fatal("the import is not undoable")
	}
	if len(session.Document.Snapshot().Data) != sizeBefore {
		t.Fatal("undo left the carried record behind")
	}
}

// TestImportSharesSamplesTheImageAlreadyHolds covers the cheap case: a record this image
// holds byte for byte stays where it is, so the copy costs one group and one header.
func TestImportSharesSamplesTheImageAlreadyHolds(t *testing.T) {
	source := testutil.NewSongFixture("FE8U")
	record := []byte{
		0x00, 0x00, 0x00, 0x00,
		0x00, 0x40, 0x1F, 0x00,
		0x00, 0x00, 0x00, 0x00,
		0x02, 0x00, 0x00, 0x00,
		0x11, 0x22,
	}
	source.WriteAt(0x18B000, record)
	target := testutil.NewSongFixture("FE8U")
	target.WriteAt(0x18B000, record)
	session := testutil.Open(t, target)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	plan, copy, err := session.Songs.PlanImport(draft, source.Bytes(), 0)
	if err != nil {
		t.Fatal(err)
	}
	// Three rows name records this image holds: the direct sound one and the two tables.
	if copy.Samples != 0 || copy.SampleBytes != 0 || copy.SharedSamples != 3 {
		t.Fatalf("copy = %+v", copy)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	data := session.Document.Snapshot().Data
	table, err := session.SongTable(data)
	if err != nil {
		t.Fatal(err)
	}
	group, err := sound.ReadGroup(data, table.Songs[copy.Target].VoiceGroup)
	if err != nil {
		t.Fatal(err)
	}
	if group.Tones[0].Words[0] != 0x0818B000 {
		t.Fatalf("tone 0 names %#x", group.Tones[0].Words[0])
	}
}

// TestImportCarriesOneRecordForRowsThatNameIt covers the sharing inside one image: two
// rows naming the same record cost one copy, and both rows end up naming it.
func TestImportCarriesOneRecordForRowsThatNameIt(t *testing.T) {
	source := testutil.NewSongFixture("FE8U")
	record := []byte{
		0x00, 0x00, 0x00, 0x00,
		0x00, 0x40, 0x1F, 0x00,
		0x00, 0x00, 0x00, 0x00,
		0x01, 0x00, 0x00, 0x00,
		0x7F,
	}
	source.WriteAt(0x18B000, record)
	// The second row becomes another direct sound row naming the same record.
	source.WriteU8(0x18600C, 0x00)
	source.WritePointer(0x186010, 0x18B000)
	target := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, target)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	plan, copy, err := session.Songs.PlanImport(draft, source.Bytes(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if copy.Samples != 1 || copy.SampleBytes != len(record) {
		t.Fatalf("copy = %+v", copy)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	data := session.Document.Snapshot().Data
	table, err := session.SongTable(data)
	if err != nil {
		t.Fatal(err)
	}
	group, err := sound.ReadGroup(data, table.Songs[copy.Target].VoiceGroup)
	if err != nil {
		t.Fatal(err)
	}
	first, second := group.Tones[0].Words[0], group.Tones[1].Words[0]
	if first != second || first == 0x0818B000 {
		t.Fatalf("rows name %#x and %#x", first, second)
	}
}

// TestImportRefusesASampleItCannotSize covers the record whose header does not establish
// its extent: nothing is planned, so the image keeps every byte it had.
func TestImportRefusesASampleItCannotSize(t *testing.T) {
	source := testutil.NewSongFixture("FE8U")
	// A declared count that runs past the end of the image.
	source.WriteAt(
		0x18B000,
		[]byte{
			0x00,
			0x00,
			0x00,
			0x00,
			0x00,
			0x40,
			0x1F,
			0x00,
			0x00,
			0x00,
			0x00,
			0x00,
			0x00,
			0x00,
			0xE8,
			0x00,
		},
	)
	target := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, target)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := session.Songs.PlanImport(
		draft,
		source.Bytes(),
		0,
	); !errors.Is(
		err,
		sound.ErrShared,
	) {
		t.Fatalf("import with an unsized sample: %v", err)
	}
	if len(session.Document.Snapshot().Data) != len(target.Bytes()) {
		t.Fatal("a refused import changed the image")
	}
}
