//go:build integration

package integration

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// editTrack changes one command's own byte on the first editable track the input
// offers: a wait index or a note's length byte, which keeps the command's width. The
// write must land on that byte and nowhere else, and reopening must read it back.
func editTrack(t *testing.T, s *game.Session) {
	initial := s.Document.Snapshot()
	table, err := s.SongTable(initial.Data)
	if err != nil {
		t.Skipf("no song table: %v", err)
	}
	for _, song := range table.Songs {
		if song.Empty || song.Err != nil {
			continue
		}
		draft, draftErr := s.Songs.NewDraft()
		if draftErr != nil {
			t.Fatal(draftErr)
		}
		tracks, trackErr := draft.Tracks(song.ID)
		if trackErr != nil {
			continue
		}
		for _, track := range tracks {
			if !track.Editable {
				continue
			}
			for index, command := range track.Commands {
				limit := command.TypeLimit()
				if limit.Max <= limit.Min {
					continue
				}
				value := limit.Max
				if int(command.Type) == limit.Max {
					value = limit.Min
				}
				if draft.SetType(
					song.ID,
					track.Index,
					index,
					byte(value), // #nosec G115 -- the limit bounds the value to one byte.
				) != nil {
					continue
				}
				before := s.Document.Snapshot()
				plan, planErr := s.Songs.Plan(draft)
				if errors.Is(planErr, romwrite.ErrClaim) {
					t.Skipf("track %d is shared: %v", track.Index, planErr)
				}
				checkPlan(t, s, before, planErr)
				changes := plan.TrackChanges()
				if len(changes) != 1 || changes[0].Relocated {
					t.Fatalf("changes = %+v", changes)
				}
				if err := s.Songs.Apply(plan); err != nil {
					t.Fatal(err)
				}
				after := s.Document.Snapshot()
				if len(after.Data) != len(before.Data) {
					t.Fatal("an in-place edit changed the image length")
				}
				changed := differingOffsets(before.Data, after.Data)
				if len(changed) != 1 || changed[0] != command.At {
					t.Fatalf("bytes changed at %v, want %d", changed, command.At)
				}
				reopened := historyAndReopen(t, s, before)
				reloaded, err := reopened.Songs.NewDraft()
				if err != nil {
					t.Fatal(err)
				}
				read, err := reloaded.Tracks(song.ID)
				if err != nil {
					t.Fatal(err)
				}
				if got := read[track.Index].Commands[index].Type; int(got) != value {
					t.Fatalf("reopened type = %#x, want %#x", got, value)
				}
				t.Logf(
					"song=%d track=%d command=%d %#x→%#x",
					song.ID,
					track.Index,
					index,
					command.Type,
					value,
				)
				return
			}
		}
	}
	t.Skip("no editable track command in this input")
}

// differingOffsets lists where two images disagree, so a test can state that a write
// touched one byte rather than a region.
func differingOffsets(before, after []byte) []int {
	var found []int
	for index := range min(len(before), len(after)) {
		if before[index] != after[index] {
			found = append(found, index)
		}
	}
	return found
}

// importMIDITrack replaces one track with a two-note file built here, so the input is
// the file bytes rather than anything the ROM holds. The stream moves to a new offset
// and the reopened image plays the same commands.
func importMIDITrack(t *testing.T, s *game.Session) {
	initial := s.Document.Snapshot()
	table, err := s.SongTable(initial.Data)
	if err != nil {
		t.Skipf("no song table: %v", err)
	}
	file := twoNoteMIDI()
	for _, song := range table.Songs {
		if song.Empty || song.Err != nil {
			continue
		}
		draft, draftErr := s.Songs.NewDraft()
		if draftErr != nil {
			t.Fatal(draftErr)
		}
		tracks, trackErr := draft.Tracks(song.ID)
		if trackErr != nil {
			continue
		}
		for _, track := range tracks {
			if !track.Editable {
				continue
			}
			before := s.Document.Snapshot()
			plan, imported, planErr := s.Songs.PlanMIDITrack(
				draft,
				song.ID,
				track.Index,
				file,
			)
			if errors.Is(planErr, sound.ErrTrackShared) {
				t.Skipf("song %d moves tracks on each other: %v", song.ID, planErr)
			}
			checkPlan(t, s, before, planErr)
			if imported.Notes != 2 || imported.Commands != 3 {
				t.Fatalf("import = %+v", imported)
			}
			if err := s.Songs.Apply(plan); err != nil {
				t.Fatal(err)
			}
			after := s.Document.Snapshot()
			if len(after.Data) <= len(before.Data) {
				t.Fatal("the imported stream was not appended")
			}
			if !bytes.Equal(
				before.Data[track.At:track.End],
				after.Data[track.At:track.End],
			) {
				t.Fatal("the replaced stream's bytes changed")
			}
			reopened := historyAndReopen(t, s, before)
			reloaded, err := reopened.Songs.NewDraft()
			if err != nil {
				t.Fatal(err)
			}
			read, err := reloaded.Tracks(song.ID)
			if err != nil {
				t.Fatal(err)
			}
			moved := read[track.Index]
			if !moved.Terminated || moved.Notes != 2 || len(moved.Commands) != 4 {
				t.Fatalf("reopened track = %+v", moved)
			}
			t.Logf(
				"song=%d track=%d notes=%d ticks=%d",
				song.ID,
				track.Index,
				moved.Notes,
				moved.Ticks,
			)
			return
		}
	}
	t.Skip("no editable track in this input")
}

// twoNoteMIDI is a format 0 file at 96 ticks per quarter note: a first note of 48 file
// ticks (12 engine ticks) and a second starting at 96.
func twoNoteMIDI() []byte {
	body := []byte{0x00, 0x90, 0x3C, 0x64}
	body = append(body, 0x30, 0x80, 0x3C, 0x00)
	body = append(body, 0x30, 0x90, 0x3E, 0x5A)
	body = append(body, 0x18, 0x80, 0x3E, 0x00)
	body = append(body, 0x00, 0xFF, 0x2F, 0x00)
	file := []byte("MThd")
	file = binary.BigEndian.AppendUint32(file, 6)
	file = binary.BigEndian.AppendUint16(file, 0)
	file = binary.BigEndian.AppendUint16(file, 1)
	file = binary.BigEndian.AppendUint16(file, 96)
	file = append(file, "MTrk"...)
	// #nosec G115 -- the body is this test's own bytes.
	file = binary.BigEndian.AppendUint32(file, uint32(len(body)))
	return append(file, body...)
}

// importSample writes a wave into the first tone row that carries a sample, so the row
// and the record it names are checked on an input that shares its voice groups with the
// rest of the game.
func importSample(t *testing.T, s *game.Session) {
	initial := s.Document.Snapshot()
	table, err := s.SongTable(initial.Data)
	if err != nil {
		t.Skipf("no song table: %v", err)
	}
	file := waveFile([]byte{0x00, 0x40, 0x80, 0xC0, 0xFF})
	for _, song := range table.Songs {
		if song.Empty || song.Err != nil || song.VoiceGroup == 0 {
			continue
		}
		draft, draftErr := s.Songs.NewDraft()
		if draftErr != nil {
			t.Fatal(draftErr)
		}
		group, groupErr := draft.Group(song.ID)
		if groupErr != nil {
			continue
		}
		for _, tone := range group.Tones {
			if tone.At < 0 || tone.Err != nil {
				continue
			}
			if tone.Kind != sound.ToneDirectSound && tone.Kind != sound.ToneWave {
				continue
			}
			before := s.Document.Snapshot()
			plan, imported, planErr := s.Songs.PlanSampleImport(
				draft,
				song.ID,
				tone.Index,
				file,
			)
			if errors.Is(planErr, romwrite.ErrClaim) {
				t.Skipf("sample bytes are declared elsewhere: %v", planErr)
			}
			checkPlan(t, s, before, planErr)
			if err := s.Songs.Apply(plan); err != nil {
				t.Fatal(err)
			}
			after := s.Document.Snapshot()
			// The tone's first type word is the one a sample row names.
			word := binary.LittleEndian.Uint32(
				after.Data[tone.At+tone.Pointers[0]:],
			)
			address, ok := gbaOffset(after.Data, word)
			if !ok || address != imported.Record {
				t.Fatalf("row names %#x, record at %d", word, imported.Record)
			}
			wave, err := sound.ReadWave(after.Data, int(word))
			if err != nil {
				t.Fatal(err)
			}
			if string(wave.Samples) != string([]byte{0x40, 0x80, 0xC0, 0xFF}) {
				t.Fatalf("record bytes = % x", wave.Samples)
			}
			reopened := historyAndReopen(t, s, before)
			reloaded, err := reopened.Songs.NewDraft()
			if err != nil {
				t.Fatal(err)
			}
			read, err := reloaded.Group(song.ID)
			if err != nil {
				t.Fatal(err)
			}
			if read.Tones[tone.Index].Words[0] != word {
				t.Fatal("reopened row names another record")
			}
			t.Logf(
				"song=%d tone=%d reused=%v bytes=%d",
				song.ID,
				tone.Index,
				imported.Reused,
				imported.Length,
			)
			return
		}
	}
	t.Skip("no tone row with a sample in this input")
}

// gbaOffset converts a pointer word to a file offset the way the domain does.
func gbaOffset(data []byte, word uint32) (int, bool) {
	if word < 0x08000000 || word >= 0x0A000000 {
		return 0, false
	}
	// #nosec G115 -- the difference is below the image size once checked.
	offset := int(word - 0x08000000)
	if offset >= len(data) {
		return 0, false
	}
	return offset, true
}

// waveFile builds a mono eight-bit wave file around the samples an import encodes.
func waveFile(samples []byte) []byte {
	file := []byte("RIFF")
	// #nosec G115 -- the body is this test's own bytes.
	file = binary.LittleEndian.AppendUint32(file, uint32(36+len(samples)))
	file = append(file, "WAVE"...)
	file = append(file, "fmt "...)
	file = binary.LittleEndian.AppendUint32(file, 16)
	file = binary.LittleEndian.AppendUint16(file, 1)
	file = binary.LittleEndian.AppendUint16(file, 1)
	file = binary.LittleEndian.AppendUint32(file, 8000)
	file = binary.LittleEndian.AppendUint32(file, 8000)
	file = binary.LittleEndian.AppendUint16(file, 1)
	file = binary.LittleEndian.AppendUint16(file, 8)
	file = append(file, "data"...)
	// #nosec G115 -- the body is this test's own bytes.
	file = binary.LittleEndian.AppendUint32(file, uint32(len(samples)))
	return append(file, samples...)
}

// readAnimationList covers the animation chain on the offered image: the list reads, the
// first class that names a row is found through its own item-or-weapon list, and the
// claims cover the rows and the payloads.
func readAnimationList(t *testing.T, s *game.Session) {
	data := s.Document.Snapshot().Data
	list, err := s.AnimationList(data)
	if err != nil {
		t.Skipf("no animation list: %v", err)
	}
	if len(list.Records) < 2 {
		t.Skipf("list holds %d rows", len(list.Records))
	}
	first := list.Records[0]
	if first.Err != nil || first.Name == "" {
		t.Fatalf("first row = %+v", first)
	}
	users := s.AnimationUsers(data, 0)
	if len(users) == 0 {
		t.Skip("no class names the first animation")
	}
	claims := s.AnimationFormat().Claims(data)
	row := romwrite.Range{
		Start: first.At,
		End:   first.At + animation.RecordSize,
	}
	if !slices.ContainsFunc(claims, func(claim romwrite.Claim) bool {
		return claim.Start <= row.Start && row.End <= claim.End
	}) {
		t.Fatal("claims do not cover the first row")
	}
	// Sharing names the bytes another record also uses. Every entry has to name at least one
	// other row and to point inside the image; a record naming its own bytes alone is wrong.
	sharing := list.Sharing(data)
	shared := 0
	for id, entries := range sharing {
		for _, entry := range entries {
			if len(entry.Records) == 0 || entry.At < 0 || entry.At >= len(data) {
				t.Fatalf("record %d shares %+v", id, entry)
			}
			if slices.Contains(entry.Records, id) {
				t.Fatalf("record %d shares with itself: %+v", id, entry)
			}
			shared++
		}
	}
	t.Logf(
		"rows=%d first=%q used-by-class=%d selector=%d shared-payloads=%d",
		len(list.Records),
		first.Name,
		users[0].Class,
		users[0].Entry.Selector,
		shared,
	)
}

// synthSongs synthesizes readable multi-track songs from the input image using the
// built-in GBA m4a mixer and checks that real music renders audible stereo PCM.
func synthSongs(t *testing.T, s *game.Session) {
	data := s.Document.Snapshot().Data
	table, err := s.SongTable(data)
	if err != nil {
		t.Skipf("no song table: %v", err)
	}
	tested := 0
	audible := 0
	looped := 0
	buf := make([]int16, sound.SynthSampleRate*2) // 1s stereo
	for _, song := range table.Songs {
		if song.Empty || song.Err != nil || song.Tracks < 2 {
			continue
		}
		synth, synthErr := sound.NewSynth(data, song, sound.SynthSampleRate)
		if synthErr != nil {
			continue
		}
		tested++
		if synth.HasLoop() {
			looped++
		}
		synth.Render(buf)
		var sum float64
		for _, sample := range buf {
			v := float64(sample) / 32768.0
			sum += v * v
		}
		rms := math.Sqrt(sum / float64(len(buf)))
		if rms > 0.001 {
			audible++
		}
		// Seek to midpoint and render another block without panicking.
		if dur := synth.Duration(); dur > 2*time.Second {
			synth.Seek(dur / 2)
			synth.Render(buf[:sound.SynthSampleRate/4])
		}
		if tested >= 5 {
			break
		}
	}
	if tested == 0 {
		t.Skip("no playable multi-track song in this input")
	}
	if audible == 0 {
		t.Fatalf("synthesized %d multi-track songs, none produced audible signal", tested)
	}
	t.Logf("synthesized=%d audible=%d looped=%d", tested, audible, looped)
}
