package sound

import (
	"encoding/binary"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// An import turns one track of a Standard MIDI File into a command stream. The two
// formats do not describe the same thing: a MIDI track is a timed list of events,
// while a track here is a sequence of commands whose notes carry their own length and
// whose waits advance the engine's clock. What this import can express is therefore
// narrower than what a file can hold, and the parts it cannot express are refused
// rather than approximated.
var (
	// ErrMidiPolyphony reports notes that sound at the same time. One track plays one
	// note at a time, so a chord is not a wider command here: it is several parts.
	ErrMidiPolyphony = fault.Code{
		ID:   "game.midi_polyphonic",
		Kind: fault.Unsupported,
	}
	// ErrMidiTiming reports a file whose note lengths round to nothing at the engine's
	// resolution, or one whose timing is not in ticks per quarter note.
	ErrMidiTiming = fault.Code{
		ID:   "game.midi_timing_unusable",
		Kind: fault.Unsupported,
	}
)

// midiQuarter is the engine's resolution: one quarter note is 24 ticks, so a bar of
// four quarters is the 96 ticks a loop command restates.
const midiQuarter = 24

// MidiNote is one sounded interval of a track, in the file's own ticks.
type MidiNote struct {
	Start    int
	Length   int
	Key      int
	Velocity int
}

// MidiTrack is one MTrk chunk as far as an import reads it. Events the engine has no
// command for (controllers, program changes, aftertouch) are not kept: this is not a
// general MIDI reader.
type MidiTrack struct {
	Notes []MidiNote
}

// MidiFile is a parsed Standard MIDI File.
type MidiFile struct {
	// Division is ticks per quarter note.
	Division int
	Tracks   []MidiTrack
}

// Scored reports the first track that holds notes, which is the track an import takes:
// the conductor track of a format 1 file holds tempo and markers, not music.
func (f MidiFile) Scored() (int, bool) {
	for index, track := range f.Tracks {
		if len(track.Notes) > 0 {
			return index, true
		}
	}
	return 0, false
}

// ReadMIDI parses a Standard MIDI File far enough to convert one track. Running status
// is followed because an exporter may use it; system exclusive and meta events are
// skipped, since nothing here writes them.
func ReadMIDI(file []byte) (MidiFile, error) {
	result := MidiFile{}
	if len(file) < 14 || string(file[0:4]) != "MThd" {
		return result, ErrMidi
	}
	length := int(binary.BigEndian.Uint32(file[4:]))
	if length < 6 || length > len(file)-8 {
		return result, ErrMidi
	}
	division := int(binary.BigEndian.Uint16(file[12:]))
	if division&0x8000 != 0 || division == 0 {
		// SMPTE timing counts frames, not ticks per quarter note, so the engine's
		// resolution cannot be reached from it.
		return result, ErrMidiTiming
	}
	result.Division = division
	at := 8 + length
	for at+8 <= len(file) {
		id := string(file[at : at+4])
		size := int(binary.BigEndian.Uint32(file[at+4:]))
		start := at + 8
		if size < 0 || size > len(file)-start {
			return result, ErrMidi
		}
		if id == "MTrk" {
			track, err := readMidiTrack(file[start : start+size])
			if err != nil {
				return result, err
			}
			result.Tracks = append(result.Tracks, track)
		}
		at = start + size
	}
	if len(result.Tracks) == 0 {
		return result, ErrMidi
	}
	return result, nil
}

// readMidiTrack collects the sounded intervals of one chunk. A note on that another
// note has not ended yet, a note that never ends, or a length that rounds to nothing
// all stop the import: the stream it would become would not play what the file says.
func readMidiTrack(body []byte) (MidiTrack, error) {
	track := MidiTrack{}
	type sounding struct {
		start    int
		key      int
		velocity int
		open     bool
	}
	var current sounding
	status := 0
	at, tick := 0, 0
	for at < len(body) {
		delta, size, ok := readVarint(body[at:])
		if !ok {
			return track, ErrMidi
		}
		at += size
		tick += delta
		if at >= len(body) {
			return track, ErrMidi
		}
		first := body[at]
		if first&0x80 != 0 {
			status = int(first)
			at++
		} else if status == 0 {
			return track, ErrMidi
		}
		switch status & 0xF0 {
		case 0x80, 0x90:
			if at+2 > len(body) {
				return track, ErrMidi
			}
			key, velocity := int(body[at]), int(body[at+1])
			if key > 0x7F || velocity > 0x7F {
				return track, ErrMidi
			}
			at += 2
			on := status&0xF0 == 0x90 && velocity > 0
			if !on {
				if !current.open || current.key != key {
					// A note off for a note this track never started is damage, not a
					// boundary an import can express.
					if current.open {
						return track, ErrMidi
					}
					continue
				}
				length := tick - current.start
				if length <= 0 {
					return track, ErrMidiTiming
				}
				track.Notes = append(track.Notes, MidiNote{
					Start:    current.start,
					Length:   length,
					Key:      current.key,
					Velocity: current.velocity,
				})
				current = sounding{}
				continue
			}
			if current.open {
				return track, ErrMidiPolyphony
			}
			current = sounding{
				start:    tick,
				key:      key,
				velocity: velocity,
				open:     true,
			}
		case 0xA0, 0xB0, 0xE0:
			at += 2
			if at > len(body) {
				return track, ErrMidi
			}
		case 0xC0, 0xD0:
			at++
			if at > len(body) {
				return track, ErrMidi
			}
		case 0xF0:
			switch status {
			case 0xFF:
				if at >= len(body) {
					return track, ErrMidi
				}
				kind := body[at]
				at++
				size, bytes, ok := readVarint(body[at:])
				if !ok {
					return track, ErrMidi
				}
				at += bytes
				if size > len(body)-at {
					return track, ErrMidi
				}
				at += size
				if kind == 0x2F {
					// End of track: anything after it is not this track's music.
					if current.open {
						return track, ErrMidi
					}
					return track, nil
				}
			default:
				// System exclusive carries a length-prefixed payload.
				size, bytes, ok := readVarint(body[at:])
				if !ok {
					return track, ErrMidi
				}
				at += bytes
				if size > len(body)-at {
					return track, ErrMidi
				}
				at += size
			}
		default:
			return track, ErrMidi
		}
	}
	if current.open {
		return track, ErrMidi
	}
	return track, nil
}

// readVarint reads the length-prefixed integer MIDI uses for deltas and lengths.
func readVarint(body []byte) (value, size int, ok bool) {
	for index := range min(4, len(body)) {
		b := body[index]
		value = value<<7 | int(b&0x7F)
		if b&0x80 == 0 {
			return value, index + 1, true
		}
	}
	return 0, 0, false
}

// MIDIImport describes a planned import: the track it replaces, the commands it writes,
// and the notes they came from.
type MIDIImport struct {
	Song     int
	Track    int
	Source   int
	Division int
	Notes    int
	Commands int
	Ticks    int
}

// PlanMIDITrack replaces one song track with the first scored track of a MIDI file. The
// replacement is a draft edit like any other, so the plan appends the stream, redirects
// this song's track word and reads the result back before anything is written.
func (e *Editor) PlanMIDITrack(
	d *Draft,
	songID, track int,
	file []byte,
) (plan *Plan, imported MIDIImport, err error) {
	defer func() {
		err = fault.Wrap(err, "midi.import", fault.Context{
			Resource: "song",
		})
	}()
	if d == nil {
		return nil, imported, rom.ErrStale
	}
	parsed, err := ReadMIDI(file)
	if err != nil {
		return nil, imported, err
	}
	source, ok := parsed.Scored()
	if !ok {
		return nil, imported, ErrMidi
	}
	commands, ticks, err := parsed.Tracks[source].Commands(parsed.Division)
	if err != nil {
		return nil, imported, err
	}
	if err = d.ReplaceTrack(songID, track, commands); err != nil {
		return nil, imported, err
	}
	imported = MIDIImport{
		Song:     songID,
		Track:    track,
		Source:   source,
		Division: parsed.Division,
		Notes:    len(parsed.Tracks[source].Notes),
		Commands: len(commands),
		Ticks:    ticks,
	}
	plan, err = e.Plan(d)
	if err != nil {
		return nil, imported, err
	}
	if plan.midi == nil {
		plan.midi = &imported
	}
	return plan, imported, nil
}

// Commands converts a track's notes into the command values an import writes: each note
// becomes a note command whose type byte is the longest length that fits the interval,
// and the waits between notes advance the clock to the next start.
func (t MidiTrack) Commands(division int) ([]CommandValue, int, error) {
	if division <= 0 {
		return nil, 0, ErrMidiTiming
	}
	values := make([]CommandValue, 0, len(t.Notes)*2)
	position := 0
	previousEnd := 0
	for _, note := range t.Notes {
		start := engineTick(note.Start, division)
		length := engineTick(note.Start+note.Length, division) - start
		if length < 1 || start < previousEnd {
			return nil, 0, ErrMidiTiming
		}
		waits, err := waitValues(start - position)
		if err != nil {
			return nil, 0, err
		}
		values = append(values, waits...)
		position = start
		values = append(values, noteValue(note, length))
		previousEnd = start + length
	}
	return values, position, nil
}

// engineTick converts a file tick to the engine's resolution, rounding to the nearest
// tick. Positions are converted absolutely so rounding cannot accumulate across notes.
func engineTick(tick, division int) int {
	return (tick*midiQuarter + division/2) / division
}

// noteValue picks the type byte whose own length is the longest that fits length, and
// keeps the note's key and velocity. A note is written in its three-byte form: the gate
// byte is not part of an import.
func noteValue(note MidiNote, length int) CommandValue {
	offset := 0
	for index := 1; index < len(waitTicks); index++ {
		if waitTicks[index] <= length {
			offset = index
		}
	}
	if offset == 0 {
		offset = 1
	}
	key := min(max(note.Key, 0), 0x7F)
	velocity := min(max(note.Velocity, 1), 0x7F)
	return CommandValue{
		Type:     byte(int(tie) + offset), // #nosec G115 -- the offset is bounded by the table.
		Operands: []int{key, velocity},
	}
}

// waitValues splits a gap into wait commands. The engine's wait byte is an index into
// its table rather than a tick count, so a gap is covered by the longest waits that fit.
func waitValues(gap int) ([]CommandValue, error) {
	if gap < 0 {
		return nil, ErrMidiTiming
	}
	var values []CommandValue
	for gap > 0 {
		index := 0
		for candidate := 1; candidate < len(waitTicks); candidate++ {
			if waitTicks[candidate] <= gap {
				index = candidate
			}
		}
		if index == 0 {
			// The table has no value this small, which cannot happen for a gap of one or
			// more because index 1 waits a single tick.
			return nil, ErrMidiTiming
		}
		values = append(values, CommandValue{
			Type: byte(waitStart + index), // #nosec G115 -- the index is bounded by the table.
		})
		gap -= waitTicks[index]
	}
	return values, nil
}
