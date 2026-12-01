package sound_test

import (
	"encoding/binary"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
)

// midiEvent is one parsed event, enough to check what the export produced.
type midiEvent struct {
	Tick     int
	Status   byte
	Key      byte
	Velocity byte
}

// parseMIDI reads the events of every track, in file order per track.
func parseMIDI(
	t *testing.T,
	file []byte,
) (format, division int, tracks [][]midiEvent) {
	t.Helper()
	if len(file) < 14 || string(file[:4]) != "MThd" {
		t.Fatal("missing header")
	}
	format = int(binary.BigEndian.Uint16(file[8:]))
	division = int(binary.BigEndian.Uint16(file[12:]))
	count := int(binary.BigEndian.Uint16(file[10:]))
	pos := 14
	for range count {
		if pos+8 > len(file) || string(file[pos:pos+4]) != "MTrk" {
			t.Fatal("missing track chunk")
		}
		length := int(binary.BigEndian.Uint32(file[pos+4:]))
		events := parseBody(t, file[pos+8:pos+8+length])
		tracks = append(tracks, events)
		pos += 8 + length
	}
	return format, division, tracks
}

func parseBody(t *testing.T, body []byte) []midiEvent {
	t.Helper()
	events := make([]midiEvent, 0, len(body)/4)
	tick := 0
	status := byte(0)
	index := 0
	for index < len(body) {
		delta := 0
		for index < len(body) {
			b := body[index]
			index++
			delta = delta<<7 | int(b&0x7F)
			if b&0x80 == 0 {
				break
			}
		}
		tick += delta
		if index >= len(body) {
			break
		}
		if body[index]&0x80 != 0 {
			status = body[index]
			index++
		}
		switch status & 0xF0 {
		case 0x80, 0x90, 0xA0, 0xB0, 0xE0:
			if index+1 >= len(body) {
				t.Fatal("truncated event")
			}
			events = append(events, midiEvent{
				Tick:     tick,
				Status:   status,
				Key:      body[index],
				Velocity: body[index+1],
			})
			index += 2
		case 0xC0, 0xD0:
			events = append(
				events,
				midiEvent{
					Tick:   tick,
					Status: status,
					Key:    body[index],
				},
			)
			index++
		case 0xF0:
			kind := body[index]
			index++
			size := int(body[index])
			index++
			if kind == 0x2F {
				return events
			}
			events = append(
				events,
				midiEvent{
					Tick:   tick,
					Status: status,
					Key:    kind,
				},
			)
			index += size
		default:
			t.Fatalf("unexpected status %#x", status)
		}
	}
	return events
}

// TestMIDIExportRendersTheFixtureSong covers the file's shape and the note pair a
// command becomes.
func TestMIDIExportRendersTheFixtureSong(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	data := session.Document.Snapshot().Data
	table, err := session.SongTable(data)
	if err != nil {
		t.Fatal(err)
	}
	song := table.Songs[0]
	file, err := sound.ExportMIDI(data, song)
	if err != nil {
		t.Fatal(err)
	}
	format, division, tracks := parseMIDI(t, file)
	if format != 1 || division != 24 {
		t.Fatalf("format=%d division=%d", format, division)
	}
	if len(tracks) != 3 {
		t.Fatalf("tracks = %d, want conductor plus two", len(tracks))
	}
	for index, want := range []byte{0x90, 0x91} {
		events := tracks[index+1]
		var ons, offs []midiEvent
		for _, event := range events {
			switch event.Status & 0xF0 {
			case 0x90:
				ons = append(ons, event)
			case 0x80:
				offs = append(offs, event)
			}
		}
		if len(ons) != 1 || len(offs) != 1 {
			t.Fatalf("track %d: %d on, %d off", index, len(ons), len(offs))
		}
		if ons[0].Status != want || ons[0].Key != 0x30 ||
			ons[0].Velocity != 0x64 {
			t.Fatalf("track %d note on = %+v", index, ons[0])
		}
		// The note's own type byte carries its length: three ticks here.
		if offs[0].Tick-ons[0].Tick != 3 {
			t.Fatalf("track %d length = %d", index, offs[0].Tick-ons[0].Tick)
		}
	}
}

// TestMIDIExportPlacesAReplayedPattern covers the shift a pattern call introduces:
// the replayed note belongs where it is heard, not where its bytes sit.
func TestMIDIExportPlacesAReplayedPattern(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	at := f.GetPosition("track_first")
	f.WriteAt(at, []byte{
		0xD2,
		0x30,
		0x64,
		0x80, // the pattern: one note at tick 0
		0xB4, // PEND ends the pattern
		0x96, // wait twenty-two ticks
		0xB3,
		0x00,
		0x00,
		0x00, // a call to the pattern, patched to its address below
		0x8A, // wait ten ticks
		0xB1, // FINE
	})
	f.WriteU32(at+7, testutil.PointerWord(at))
	session := testutil.Open(t, f)
	data := session.Document.Snapshot().Data
	table, err := session.SongTable(data)
	if err != nil {
		t.Fatal(err)
	}
	song := table.Songs[0]
	file, err := sound.ExportMIDI(data, song)
	if err != nil {
		t.Fatal(err)
	}
	_, _, tracks := parseMIDI(t, file)
	var ons []midiEvent
	for _, event := range tracks[1] {
		if event.Status&0xF0 == 0x90 {
			ons = append(ons, event)
		}
	}
	if len(ons) != 2 {
		t.Fatalf("notes = %d, want the pattern played twice", len(ons))
	}
	if ons[0].Tick != 0 || ons[1].Tick != 22 {
		t.Fatalf("ticks = %d and %d, want 0 and 22", ons[0].Tick, ons[1].Tick)
	}
}
