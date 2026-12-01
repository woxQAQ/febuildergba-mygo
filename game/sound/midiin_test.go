package sound_test

import (
	"encoding/binary"
	"errors"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
)

// delta encodes the variable-length integer MIDI uses for a delta time.
func delta(value int) []byte {
	encoded := []byte{byte(value & 0x7F)} // #nosec G115 -- a test's own delta.
	for value >>= 7; value > 0; value >>= 7 {
		encoded = append(
			[]byte{byte(value&0x7F) | 0x80}, // #nosec G115 -- a test's own delta.
			encoded...,
		)
	}
	return encoded
}

// midiFile wraps one track body in the header and chunk a MIDI file needs.
func midiFile(division int, body []byte) []byte {
	file := []byte("MThd")
	file = binary.BigEndian.AppendUint32(file, 6)
	file = binary.BigEndian.AppendUint16(file, 0) // format 0
	file = binary.BigEndian.AppendUint16(file, 1) // one track
	// #nosec G115 -- a test's own division.
	file = binary.BigEndian.AppendUint16(file, uint16(division))
	file = append(file, "MTrk"...)
	// #nosec G115 -- a test's own body length.
	file = binary.BigEndian.AppendUint32(file, uint32(len(body)))
	return append(file, body...)
}

func midiNoteOn(wait, key, velocity int) []byte {
	return append(
		append(delta(wait), 0x90), // #nosec G115 -- a test's own key.
		byte(key),                 // #nosec G115 -- a test's own key.
		byte(velocity),            // #nosec G115 -- a test's own velocity.
	)
}

func midiNoteOff(wait, key int) []byte {
	return append(
		append(delta(wait), 0x80), // #nosec G115 -- a test's own key.
		byte(key),                 // #nosec G115 -- a test's own key.
		0,
	)
}

func midiEnd(wait int) []byte {
	return append(delta(wait), 0xFF, 0x2F, 0x00)
}

// TestMIDIImportRewritesTheSelectedTrack covers the workflow: a two-note file becomes a
// stream of waits and note commands at the engine's resolution, the track moves to a new
// offset, and the old bytes stay where they were.
func TestMIDIImportRewritesTheSelectedTrack(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	session := testutil.Open(t, f)
	sizeBefore := len(session.Document.Snapshot().Data)
	// 96 ticks per quarter note, so a file tick is a quarter of an engine tick: the
	// first note lasts 48 file ticks (12 engine ticks) and starts at 0, the second
	// starts at 96 (24) and lasts 24 (6).
	body := append(
		append(
			append(midiNoteOn(0, 60, 100), midiNoteOff(48, 60)...),
			midiNoteOn(48, 62, 90)...,
		),
		append(midiNoteOff(24, 62), midiEnd(0)...)...,
	)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	plan, imported, err := session.Songs.PlanMIDITrack(
		draft,
		0,
		0,
		midiFile(96, body),
	)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Notes != 2 || imported.Commands != 3 ||
		imported.Ticks != 24 || imported.Source != 0 {
		t.Fatalf("import = %+v", imported)
	}
	if reported := plan.MIDI(); reported == nil || *reported != imported {
		t.Fatalf("plan midi = %v", reported)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	data := session.Document.Snapshot().Data
	if len(data) <= sizeBefore {
		t.Fatal("the stream was not appended")
	}
	before := f.GetPosition("track_first")
	if string(data[before:before+len(firstTrack)]) != string(firstTrack) {
		t.Fatal("the old stream changed")
	}
	table, err := session.SongTable(data)
	if err != nil {
		t.Fatal(err)
	}
	moved := table.Songs[0].TrackList(data)[0]
	want := []byte{0xDB, 0x3C, 0x64, 0x98, 0xD5, 0x3E, 0x5A, 0xB1}
	if moved.Length() != len(want) ||
		string(data[moved.At:moved.End]) != string(want) {
		t.Fatalf("stream = % x", data[moved.At:moved.End])
	}
	if !session.Document.Undo() {
		t.Fatal("the import is not undoable")
	}
	if len(session.Document.Snapshot().Data) != sizeBefore {
		t.Fatal("undo left the stream behind")
	}
}

// TestMIDIImportFollowsRunningStatus covers the shorthand an exporter may use: a data
// byte without a status byte repeats the last status, and a note on with velocity zero
// ends the note.
func TestMIDIImportFollowsRunningStatus(t *testing.T) {
	body := []byte{0x00, 0x90, 0x3C, 0x64}
	body = append(body, delta(48)...)
	body = append(body, 0x3C, 0x00) // running status, velocity zero
	body = append(body, midiEnd(0)...)
	parsed, err := sound.ReadMIDI(midiFile(96, body))
	if err != nil {
		t.Fatal(err)
	}
	notes := parsed.Tracks[0].Notes
	if len(notes) != 1 || notes[0].Key != 0x3C || notes[0].Length != 48 ||
		notes[0].Velocity != 0x64 {
		t.Fatalf("notes = %+v", notes)
	}
}

// TestMIDIImportRefusesWhatOneTrackCannotPlay covers the boundary: a chord, a note that
// never ends, and a file with no music are refused instead of becoming a stream that
// plays something else.
func TestMIDIImportRefusesWhatOneTrackCannotPlay(t *testing.T) {
	chord := append(
		append(midiNoteOn(0, 60, 100), midiNoteOn(0, 64, 90)...),
		append(midiNoteOff(48, 64), midiNoteOff(0, 60)...)...,
	)
	chord = append(chord, midiEnd(0)...)
	if _, err := sound.ReadMIDI(midiFile(96, chord)); !errors.Is(
		err,
		sound.ErrMidiPolyphony,
	) {
		t.Fatalf("chord = %v", err)
	}
	dangling := append(midiNoteOn(0, 60, 100), midiEnd(48)...)
	if _, err := sound.ReadMIDI(midiFile(96, dangling)); !errors.Is(
		err,
		sound.ErrMidi,
	) {
		t.Fatalf("dangling note = %v", err)
	}
	conductor := midiEnd(0)
	parsed, err := sound.ReadMIDI(midiFile(96, conductor))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := parsed.Scored(); ok {
		t.Fatal("a track without notes was taken as music")
	}
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := session.Songs.PlanMIDITrack(
		draft,
		0,
		0,
		midiFile(96, conductor),
	); !errors.Is(err, sound.ErrMidi) {
		t.Fatalf("conductor only = %v", err)
	}
}

// TestMIDIImportRefusesTimingItCannotExpress covers the two files whose timing does not
// survive the engine's resolution: SMPTE timing counts frames rather than quarters, and
// a note shorter than a fifth of an engine tick rounds to nothing.
func TestMIDIImportRefusesTimingItCannotExpress(t *testing.T) {
	smpte := midiFile(96, midiEnd(0))
	// Set the SMPTE bit in the division word.
	binary.BigEndian.PutUint16(smpte[12:], 0xE728)
	if _, err := sound.ReadMIDI(smpte); !errors.Is(
		err,
		sound.ErrMidiTiming,
	) {
		t.Fatalf("smpte = %v", err)
	}
	tiny := append(
		append(midiNoteOn(0, 60, 100), midiNoteOff(1, 60)...),
		midiEnd(0)...,
	)
	parsed, err := sound.ReadMIDI(midiFile(960, tiny))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := parsed.Tracks[0].Commands(parsed.Division); !errors.Is(
		err,
		sound.ErrMidiTiming,
	) {
		t.Fatalf("note shorter than a tick = %v", err)
	}
}
