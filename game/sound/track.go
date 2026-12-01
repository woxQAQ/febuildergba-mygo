package sound

import (
	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// A track is a command stream: one byte for a wait or a FINE, two to five for
// everything else, and one command whose width depends on its operands. Walking it
// is the only way to learn where a track ends, which is why the header's track words
// are not declared as payload extents.
const (
	// waitStart..waitEnd wait n ticks: the tick count is the index into waitTicks.
	waitStart = 0x80
	waitEnd   = 0x80 + 48
	// eot ends a sustained note, tie sustains it.
	eot = 0xCE
	tie = 0xCF
	// noteStart..noteEnd start a note with the key as the low five bits.
	noteStart = 0xD0
	noteEnd   = 0xFF
	// fine ends the track.
	fine = 0xB1
	// memAcc writes four bytes of engine memory and is the only four-byte operand.
	memAcc = 0xB9
)

// waitTicks is the pinned engine's wait table: the byte is an index, not the tick
// count, and the upper entries jump by more than one.
var waitTicks = [waitEnd - waitStart + 1]int{
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
	24, 28, 30, 32, 36, 40, 42, 44, 48, 52, 54, 56, 60, 64, 66, 68, 72, 76, 78, 80, 84,
	88, 90, 92, 96,
}

// oneByteOperands are the commands that take exactly one operand byte.
func oneByteOperand(b byte) bool {
	switch b {
	case 0xBB, 0xBC, 0xBD, 0xBE, 0xBF,
		0xC0, 0xC1, 0xC2, 0xC3, 0xC4, 0xC5, 0xC8:
		return true
	}
	return false
}

// Command is one step of a track. Operands holds the operand bytes in order and is
// empty for a wait, a tie, an end-of-track or an unclassified byte.
type Command struct {
	At       int // offset in the image
	Type     byte
	Wait     int // ticks elapsed before this command
	Operands []int
	// Abbreviated marks a note written without its type byte, which the engine reads
	// as a repeat of the previous two-byte command's value.
	Abbreviated bool
}

// Track is one command stream as the image holds it.
type Track struct {
	Index int
	// Slot is the position of the pointer word that names the track.
	Slot     int
	Address  int // cartridge address the word holds
	At       int // first command offset, -1 when the track could not be read
	End      int // offset one past the last byte the walk read
	Commands []Command
	// Notes counts the commands that start a note, and Ticks is the length the walk
	// saw. Both are read-only summaries of the stream.
	Notes int
	Ticks int
	// Terminated reports whether the walk reached a FINE command.
	Terminated bool
	Err        error
}

var ErrTrack = fault.Code{
	ID:   "game.track_unreadable",
	Kind: fault.InvalidData,
}

// Length is the number of bytes the track occupies.
func (t Track) Length() int {
	if t.At < 0 || t.End < t.At {
		return 0
	}
	return t.End - t.At
}

// TrackList walks every track the song's header names, in track order. A header that
// declares more tracks than it can point at keeps the unreadable rows, because the
// count is part of what the header claims.
func (s Song) TrackList(data []byte) []Track {
	tracks := make([]Track, 0, len(s.TrackSlots))
	for index, slot := range s.TrackSlots {
		tracks = append(tracks, ReadTrack(data, index, slot))
	}
	return tracks
}

// ReadTrack walks the track a header's pointer word names. A stream that leaves the
// image before a FINE command keeps the commands it read and reports ErrTrack.
func ReadTrack(data []byte, index, slot int) Track {
	track := Track{
		Index: index,
		Slot:  slot,
		At:    -1,
		End:   -1,
	}
	if !gba.Within(data, slot, 4) {
		track.Err = ErrTrack
		return track
	}
	at, ok := gba.Pointer(data, slot)
	if !ok {
		track.Err = ErrTrack
		return track
	}
	track.Address = int(gba.Uint32(data, slot))
	track.At = at
	walk(data, &track)
	return track
}

// walk reads commands until a FINE command or the end of the image. The width rules
// follow the pinned parser, including the note form whose third byte decides whether
// a fourth follows.
func walk(data []byte, track *Track) {
	lastCommand := 0
	wait := 0
	for at := track.At; at < len(data); {
		b := data[at]
		switch {
		case b == fine:
			track.Commands = append(
				track.Commands,
				Command{
					At:   at,
					Type: b,
					Wait: wait,
				},
			)
			track.End = at + 1
			track.Ticks = wait
			track.Terminated = true
			return
		case b == 0xB2 || b == 0xB3:
			if !gba.Within(data, at, 5) {
				track.Err = ErrTrack
				track.End = at
				return
			}
			// The operand is the address playback jumps to. It is stored resolved, so a
			// consumer compares it with the command offsets it already holds; a word that
			// does not resolve keeps its raw value.
			target := int(gba.Uint32(data, at+1))
			if offset, ok := gba.Pointer(data, at+1); ok {
				target = offset
			}
			track.Commands = append(track.Commands, Command{
				At:       at,
				Type:     b,
				Wait:     wait,
				Operands: []int{target},
			})
			at += 5
			wait += 96 // a loop restates one bar of wait in the pinned reader
			lastCommand = 0
		case b == eot || b == tie:
			track.Commands = append(
				track.Commands,
				Command{
					At:   at,
					Type: b,
					Wait: wait,
				},
			)
			at++
			lastCommand = 0
		case oneByteOperand(b):
			if !gba.Within(data, at, 2) {
				track.Err = ErrTrack
				track.End = at
				return
			}
			track.Commands = append(track.Commands, Command{
				At:       at,
				Type:     b,
				Wait:     wait,
				Operands: []int{int(data[at+1])},
			})
			at += 2
			if b >= 0xBE && b <= 0xC8 {
				lastCommand = int(b)
			} else {
				lastCommand = 0
			}
		case b == memAcc:
			if !gba.Within(data, at, 4) {
				track.Err = ErrTrack
				track.End = at
				return
			}
			track.Commands = append(track.Commands, Command{
				At:       at,
				Type:     b,
				Wait:     wait,
				Operands: []int{int(data[at+1]), int(data[at+2]), int(data[at+3])},
			})
			at += 4
			lastCommand = 0
		case b >= waitStart && b <= waitEnd:
			track.Commands = append(
				track.Commands,
				Command{
					At:   at,
					Type: b,
					Wait: wait,
				},
			)
			wait += waitTicks[b-waitStart]
			at++
		case b >= tie && b <= noteEnd:
			operands, ok := noteOperands(data, at)
			if !ok {
				track.Err = ErrTrack
				track.End = at
				return
			}
			width := len(operands) + 1
			track.Commands = append(track.Commands, Command{
				At:       at,
				Type:     b,
				Wait:     wait,
				Operands: operands,
			})
			at += width
			track.Notes++
			lastCommand = 0
		case b <= 127:
			if !gba.Within(data, at, 2) {
				track.Err = ErrTrack
				track.End = at
				return
			}
			key := int(b)
			velocity := int(data[at+1])
			if velocity <= 127 {
				track.Commands = append(track.Commands, Command{
					At:       at,
					Type:     b,
					Wait:     wait,
					Operands: []int{velocity},
				})
				at += 2
				track.Notes++
			} else if lastCommand != 0 {
				track.Commands = append(track.Commands, Command{
					At:          at,
					Type:        byte(lastCommand),
					Wait:        wait,
					Operands:    []int{key},
					Abbreviated: true,
				})
				at++
			} else {
				track.Commands = append(track.Commands, Command{
					At:   at,
					Type: b,
					Wait: wait,
				})
				at++
			}
		default:
			track.Commands = append(
				track.Commands,
				Command{
					At:   at,
					Type: b,
					Wait: wait,
				},
			)
			at++
			lastCommand = 0
		}
	}
	// The stream left the image without a FINE command.
	track.Err = ErrTrack
	track.End = len(data)
	track.Ticks = wait
}

// noteOperands reads the operand bytes of a note command whose width the pinned
// parser decides from the operands themselves: a key above 127 ends the command, as
// does a velocity above 127, and a third operand is present only when the byte that
// follows is a valid gate time.
func noteOperands(data []byte, at int) ([]int, bool) {
	operands := make([]int, 0, 3)
	if !gba.Within(data, at+1, 1) {
		return nil, false
	}
	key := int(data[at+1])
	operands = append(operands, key)
	if key > 127 {
		return operands, true
	}
	if !gba.Within(data, at+2, 1) {
		return nil, false
	}
	velocity := int(data[at+2])
	operands = append(operands, velocity)
	if velocity > 127 {
		return operands, true
	}
	if !gba.Within(data, at+3, 1) {
		return nil, false
	}
	gate := int(data[at+3])
	if gate >= 1 && gate <= 3 {
		operands = append(operands, gate)
	}
	return operands, true
}
