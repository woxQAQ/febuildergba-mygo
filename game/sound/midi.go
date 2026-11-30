package sound

import (
	"encoding/binary"
	"math"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// A Standard MIDI File renders a walked track so the score can be read and heard
// outside the game. The bytes the engine plays are the source; the file is a
// translation, and the parts that do not translate are listed where they are decided.
const (
	// midiDivision is ticks per quarter note, the same division the pinned exporter
	// writes, so a bar of 96 engine ticks stays a whole note.
	midiDivision = 24
	// midiDefaultTempo is used when the song never sets one.
	midiDefaultTempo = 500000
	// midiMaxSteps bounds the walk that expands a pattern call. A stream whose calls
	// never return is damage, and an unbounded expansion would not terminate.
	midiMaxSteps = 1 << 18
	// midiChannels is how many channels a MIDI file addresses. A song may declare more
	// tracks than that, and a file may carry them: only the channels wrap.
	midiChannels = 16
)

var ErrMidi = fault.Code{
	ID:   "game.midi_unreadable",
	Kind: fault.InvalidData,
}

// midiEvent is one event at an absolute tick.
type midiEvent struct {
	tick int
	// order keeps events at one tick in the order they were produced, which keeps a
	// note-off of the previous note ahead of the next note-on.
	order int
	data  []byte
}

// ExportMIDI renders the song's tracks as a Standard MIDI File with a conductor track
// carrying the tempo and the loop markers. Every engine track becomes one MIDI track
// on its own channel, so two parts do not fight over one instrument.
func ExportMIDI(data []byte, song Song) ([]byte, error) {
	tracks := song.TrackList(data)
	if len(tracks) == 0 {
		return nil, ErrMidi
	}
	var file []byte
	file = append(file, "MThd"...)
	file = binary.BigEndian.AppendUint32(file, 6)
	file = binary.BigEndian.AppendUint16(file, 1)
	count := len(tracks) + 1
	file = binary.BigEndian.AppendUint16(
		file,
		uint16(count),
	) // #nosec G115 -- a header declares at most 255 tracks.
	file = binary.BigEndian.AppendUint16(file, midiDivision)
	file = appendTrack(file, conductorTrack(tracks[0]))
	for index, track := range tracks {
		file = appendTrack(file, engineTrack(track, index, song.Reverb))
	}
	return file, nil
}

// appendTrack writes one MTrk chunk around its event body.
func appendTrack(file, body []byte) []byte {
	file = append(file, "MTrk"...)
	file = binary.BigEndian.AppendUint32(
		file,
		uint32(len(body)),
	) // #nosec G115 -- a track body cannot exceed the image.
	return append(file, body...)
}

// conductorTrack carries the tempo changes and the loop markers. It reads the first
// track because that is where the pinned engine keeps them.
func conductorTrack(track Track) []byte {
	events := make([]midiEvent, 0, 8)
	order := 0
	for _, command := range track.Commands {
		switch {
		case command.Type == 0xBB && len(command.Operands) == 1:
			// The engine's tempo byte is half a beat per minute.
			bpm := command.Operands[0] * 2
			tempo := midiDefaultTempo
			if bpm > 0 {
				tempo = 60_000_000 / bpm
			}
			events = append(events, midiEvent{
				tick:  command.Wait,
				order: order,
				data:  tempoEvent(tempo),
			})
			order++
		case command.Type == 0xB2 && len(command.Operands) == 1:
			// The loop names its target's address; the marker sits where that command
			// is, which is where playback jumps back to.
			start := command.Wait
			if target := indexOfAddress(
				track.Commands,
				command.Operands[0],
			); target >= 0 {
				start = track.Commands[target].Wait
			}
			events = append(events,
				marker(start, order, "loopStart"),
				marker(command.Wait, order+1, "loopEnd"),
			)
			order += 2
		}
	}
	return serialize(events)
}

func marker(tick, order int, text string) midiEvent {
	return midiEvent{
		tick:  tick,
		order: order,
		data: append(
			[]byte{
				0xFF,
				0x06,
				byte(len(text) & 0x7F),
			}, // #nosec G115 -- the markers are literals.
			text...,
		),
	}
}

// engineTrack renders one command stream. Notes are paired with the off event their
// own type byte implies, so a track is a list of sounded intervals rather than of
// commands.
func engineTrack(track Track, index, reverb int) []byte {
	events := make([]midiEvent, 0, len(track.Commands)*2)
	order := 0
	channel := low7(index % midiChannels)
	// Pinned exports set the reverb controller once at the start; the engine's reverb
	// is a song-level field, not a per-track one.
	events = append(events, midiEvent{
		tick:  0,
		order: order,
		data:  []byte{0xB0 | channel, 0x5B, low7(reverb)},
	})
	order++

	keyshift := 0
	key := 0
	velocity := 0
	lastCommand := 0
	steps := 0
	callstack := make([]int, 0, 4)
	// A pattern call replays commands that carry their own absolute ticks, so the
	// shift a call introduces is what keeps the repeat where it is played.
	shift := 0
	shifts := make([]int, 0, 4)
	commands := track.Commands
	for index := 0; index < len(commands); index++ {
		if steps++; steps > midiMaxSteps {
			break
		}
		command := commands[index]
		switch {
		case command.Type == fine:
			index = len(commands)
		case command.Type == 0xB3 && len(command.Operands) == 1:
			// A pattern call jumps to the given address and returns at PEND.
			target := indexOfAddress(commands, command.Operands[0])
			if target < 0 {
				continue
			}
			callstack = append(callstack, index)
			shifts = append(shifts, shift)
			shift += command.Wait - commands[target].Wait
			index = target - 1
		case command.Type == 0xB4:
			if len(callstack) > 0 {
				index = callstack[len(callstack)-1]
				callstack = callstack[:len(callstack)-1]
				shift = shifts[len(shifts)-1]
				shifts = shifts[:len(shifts)-1]
			}
		case command.Type == 0xBC && len(command.Operands) == 1:
			keyshift = int(
				int8(byte(command.Operands[0])),
			) // #nosec G115 -- keyshift is signed.
		case command.Type == 0xBD && len(command.Operands) == 1:
			events = append(events, midiEvent{
				tick:  command.Wait + shift,
				order: order,
				data:  []byte{0xC0 | channel, low7(command.Operands[0])},
			})
			order++
		case command.Type == 0xBE && len(command.Operands) == 1:
			events = append(events, midiEvent{
				tick:  command.Wait + shift,
				order: order,
				data: []byte{
					0xB0 | channel,
					0x07,
					low7(volumeCurve(command.Operands[0])),
				},
			})
			order++
		case command.Type == 0xBF && len(command.Operands) == 1:
			events = append(events, midiEvent{
				tick:  command.Wait + shift,
				order: order,
				data: []byte{
					0xB0 | channel,
					0x0A,
					byte(command.Operands[0] & 0x7F),
				},
			})
			order++
		case command.Type == 0xC0 && len(command.Operands) == 1:
			// The engine's bend is a signed offset; the pinned mapping puts it in the
			// high byte of a 14-bit wheel value and leaves the low byte zero.
			bend := command.Operands[0]
			events = append(events, midiEvent{
				tick:  command.Wait + shift,
				order: order,
				data:  []byte{0xE0 | channel, 0x00, low7(bend)},
			})
			order++
		case command.Type == 0xBB && len(command.Operands) == 1:
			bpm := command.Operands[0] * 2
			tempo := midiDefaultTempo
			if bpm > 0 {
				tempo = 60_000_000 / bpm
			}
			events = append(events, midiEvent{
				tick:  command.Wait + shift,
				order: order,
				data:  tempoEvent(tempo),
			})
			order++
		case command.Type >= tie && command.Type <= noteEnd:
			nextKey, nextVelocity := key, velocity
			if len(command.Operands) > 0 {
				nextKey = command.Operands[0]
			}
			if len(command.Operands) > 1 {
				nextVelocity = command.Operands[1]
			}
			key, velocity = nextKey, nextVelocity
			events, order = note(
				events,
				commandWithWait(command, command.Wait+shift),
				channel,
				key+keyshift,
				velocity,
				order,
			)
		case command.Type <= 127:
			if command.Abbreviated {
				// The byte is the previous command's operand, not a key.
				events, order = controlValue(
					events,
					commandWithWait(command, command.Wait+shift),
					channel,
					lastCommand,
					order,
				)
				continue
			}
			key = int(command.Type)
			if len(command.Operands) > 0 {
				velocity = command.Operands[0]
			}
			events, order = note(
				events,
				commandWithWait(command, command.Wait+shift),
				channel,
				key+keyshift,
				velocity,
				order,
			)
		}
		if command.Type >= 0xBE && command.Type <= 0xC8 &&
			!command.Abbreviated {
			lastCommand = int(command.Type)
		} else if command.Type != 0xB3 &&
			command.Type != 0xB4 {
			lastCommand = 0
		}
	}
	return serialize(events)
}

// controlValue renders an abbreviated command: one byte that repeats the previous
// two-byte command's control number.
func controlValue(
	events []midiEvent,
	command Command,
	channel byte,
	lastCommand, order int,
) ([]midiEvent, int) {
	if lastCommand == 0 || len(command.Operands) == 0 {
		return events, order
	}
	control := map[int]byte{
		0xBE: 0x07,
		0xBF: 0x0A,
		0xC1: 0x14,
		0xC2: 0x15,
		0xC3: 0x1A,
		0xC4: 0x01,
		0xC5: 0x16,
		0xC8: 0x18,
	}[lastCommand]
	if control == 0 {
		return events, order
	}
	value := low7(command.Operands[0])
	if lastCommand == 0xBE {
		value = low7(volumeCurve(command.Operands[0]))
	}
	events = append(events, midiEvent{
		tick:  command.Wait,
		order: order,
		data:  []byte{0xB0 | channel, control, low7(int(value))},
	})
	return events, order + 1
}

// note writes the on and off events a note command implies. The type byte carries the
// duration: the same table the waits use, one entry per note length.
func note(
	events []midiEvent,
	command Command,
	channel byte,
	key, velocity, order int,
) ([]midiEvent, int) {
	if key < 0 {
		key = 0
	}
	key &= 0x7F
	if velocity > 127 {
		velocity = 127
	}
	length := 0
	if command.Type >= noteStart {
		if offset := int(command.Type) - int(tie); offset < len(waitTicks) {
			length = waitTicks[offset]
		}
	}
	if length <= 0 {
		length = 1
	}
	events = append(events,
		midiEvent{
			tick:  command.Wait,
			order: order,
			data:  []byte{0x90 | channel, byte(key), byte(velocity)},
		},
		midiEvent{
			tick:  command.Wait + length,
			order: order + 1,
			data:  []byte{0x80 | channel, byte(key), 0x00},
		},
	)
	return events, order + 2
}

// volumeCurve maps the engine's volume byte onto a MIDI volume: a straight copy would
// make quiet parts inaudible, so the pinned exporter raises the curve.
func volumeCurve(volume int) int {
	if volume <= 0 {
		return 0
	}
	if volume >= 127 {
		return 127
	}
	// The pinned exporter raises the engine's volume to a power of 0.6, because a
	// straight copy makes quiet parts inaudible.
	value := math.Pow(float64(volume)/127, 0.6) * 127
	return int(math.Round(value))
}

// commandWithWait copies a command at a different tick, which is how a replayed
// pattern lands where it is heard rather than where its bytes sit.
func commandWithWait(command Command, wait int) Command {
	command.Wait = wait
	return command
}

// indexOfAddress finds the command starting at an offset, which is what a pattern call
// names.
func indexOfAddress(commands []Command, address int) int {
	for index, command := range commands {
		if command.At == address {
			return index
		}
	}
	return -1
}

// serialize writes the events with variable-length deltas and the end-of-track meta
// event.
func serialize(events []midiEvent) []byte {
	slices.SortStableFunc(events, func(a, b midiEvent) int {
		if a.tick != b.tick {
			return a.tick - b.tick
		}
		return a.order - b.order
	})
	body := make([]byte, 0, len(events)*4+4)
	last := 0
	for _, event := range events {
		body = appendVariable(body, event.tick-last)
		body = append(body, event.data...)
		last = event.tick
	}
	body = appendVariable(body, 0)
	body = append(body, 0xFF, 0x2F, 0x00)
	return body
}

// low7 masks a value to the seven bits a MIDI data byte holds.
func low7(value int) byte {
	return byte(value & 0x7F) // #nosec G115 -- the mask leaves seven bits.
}

// tempoEvent writes a tempo meta event: three bytes of microseconds per quarter note.
func tempoEvent(tempo int) []byte {
	if tempo < 0 {
		tempo = 0
	}
	return []byte{
		0xFF, 0x51, 0x03,
		byte((tempo >> 16) & 0xFF), // #nosec G115 -- masked to one byte.
		byte((tempo >> 8) & 0xFF),  // #nosec G115 -- masked to one byte.
		byte(tempo & 0xFF),         // #nosec G115 -- masked to one byte.
	}
}

// appendVariable writes a MIDI variable-length quantity.
func appendVariable(body []byte, value int) []byte {
	if value < 0 {
		value = 0
	}
	var buffer [4]byte
	index := len(buffer) - 1
	buffer[index] = byte(value & 0x7F)
	for value >>= 7; value > 0; value >>= 7 {
		index--
		buffer[index] = byte(value&0x7F) | 0x80
	}
	return append(body, buffer[index:]...)
}
