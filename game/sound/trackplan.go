package sound

import (
	"bytes"
	"encoding/binary"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// TrackChange is one track's edit as a review sees it: how many commands the stream
// held, how many it will hold, and whether its bytes move.
type TrackChange struct {
	Song      int
	Index     int
	Before    int
	After     int
	Relocated bool
}

// TrackChanges lists the track edits a plan commits.
func (p *Plan) TrackChanges() []TrackChange {
	if p == nil {
		return nil
	}
	return slices.Clone(p.tracks)
}

// planTracks schedules the draft's track edits. A value edit patches the operand bytes
// where they are; a sequence edit appends the rewritten stream and points the header's
// track word at the copy, which leaves the old bytes for whoever still names them.
func (e *Editor) planTracks(
	plan *Plan,
	builder *romwrite.Builder,
	d *Draft,
	image []byte,
) error {
	keys := make([]trackKey, 0, len(d.tracks))
	for key, track := range d.tracks {
		if track.modified() {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	slices.SortFunc(keys, func(a, b trackKey) int {
		if a.song != b.song {
			return a.song - b.song
		}
		return a.index - b.index
	})
	// A sequence edit appends a copy, so every jump that crosses a track boundary in
	// this song would keep pointing at bytes the copy replaced. Reading each track
	// once establishes whether the song can move a track at all.
	for _, key := range keys {
		if !d.tracks[key].restructured {
			continue
		}
		if err := e.checkTrackIndependence(d, image, key.song); err != nil {
			return err
		}
	}
	// Value edits are verified against one prospective image, so a plan that edits two
	// tracks sees both.
	inPlace := make([]*trackDraft, 0, len(keys))
	prospective := image
	for _, key := range keys {
		track := d.tracks[key]
		if track.restructured {
			continue
		}
		if len(inPlace) == 0 {
			prospective = bytes.Clone(image)
		}
		inPlace = append(inPlace, track)
		for index := range track.commands {
			command := &track.commands[index]
			command.writeOperands(0)
			copy(prospective[command.At:], command.raw)
		}
	}
	for _, track := range inPlace {
		if err := track.verify(prospective, 0); err != nil {
			return err
		}
	}
	for _, track := range inPlace {
		if err := e.patchTrackValues(
			builder,
			track,
			e.format.owner(track.key.song),
		); err != nil {
			return err
		}
	}
	for _, key := range keys {
		track := d.tracks[key]
		if !track.restructured {
			continue
		}
		relocated, err := e.patchTrackStream(
			builder,
			track,
			e.format.owner(key.song),
			image,
		)
		if err != nil {
			return err
		}
		plan.tracks = append(plan.tracks, TrackChange{
			Song:      key.song,
			Index:     key.index,
			Before:    len(track.original),
			After:     len(track.commands),
			Relocated: relocated,
		})
	}
	for _, track := range inPlace {
		plan.tracks = append(plan.tracks, TrackChange{
			Song:   track.key.song,
			Index:  track.key.index,
			Before: len(track.original),
			After:  len(track.commands),
		})
	}
	slices.SortFunc(plan.tracks, func(a, b TrackChange) int {
		if a.Song != b.Song {
			return a.Song - b.Song
		}
		return a.Index - b.Index
	})
	return nil
}

// checkTrackIndependence refuses a sequence edit in a song whose tracks jump into each
// other: the moved copy would no longer be the stream every track plays, and the old
// bytes would keep playing for the callers that still name them.
func (e *Editor) checkTrackIndependence(
	d *Draft,
	image []byte,
	songID int,
) error {
	song, ok := d.table.Song(songID)
	if !ok {
		return ErrTrackEdit
	}
	tracks := make([]Track, len(song.TrackSlots))
	for index, slot := range song.TrackSlots {
		tracks[index] = ReadTrack(image, index, slot)
		if tracks[index].Err != nil || !tracks[index].Terminated {
			// An unreadable sibling hides the jumps it makes, so a rewrite cannot be
			// proved independent of it.
			return ErrTrackShared
		}
	}
	for _, track := range tracks {
		for _, command := range track.Commands {
			if command.Kind() != CommandLoop && command.Kind() != CommandCall {
				continue
			}
			if len(command.Operands) != 1 {
				continue
			}
			for _, other := range tracks {
				if other.Index == track.Index {
					continue
				}
				if other.Length() <= 0 {
					continue
				}
				if command.Operands[0] >= other.At &&
					command.Operands[0] < other.End {
					return faultTrackShared(songID, track.Slot)
				}
			}
		}
	}
	return nil
}

// patchTrackValues patches the operand bytes a value edit changed. The range patched
// is the run between the first and the last differing byte, so authorization is asked
// for the bytes that actually move.
func (e *Editor) patchTrackValues(
	builder *romwrite.Builder,
	track *trackDraft,
	owner romwrite.Owner,
) error {
	for index := range track.commands {
		before := track.original[index]
		after := &track.commands[index]
		after.writeOperands(0)
		start, length := differSpan(before.raw, after.raw)
		if length == 0 {
			continue
		}
		if err := builder.Patch(
			owner,
			after.At+start,
			after.raw[start:start+length],
		); err != nil {
			return err
		}
	}
	return nil
}

// patchTrackStream appends the rewritten stream and redirects the one track word that
// names it. The copy is read back from a prospective image before the write is
// scheduled, so a stream that would mean something else stops here.
func (e *Editor) patchTrackStream(
	builder *romwrite.Builder,
	track *trackDraft,
	owner romwrite.Owner,
	image []byte,
) (bool, error) {
	if e.source.ProtectPointer == nil {
		return false, edit.ErrLayout
	}
	if !gba.Within(image, track.slot, 4) {
		return false, ErrTrackEdit
	}
	_, err := builder.ReplaceEncoded(func(at int) ([]byte, error) {
		delta := at - track.at
		content := track.content(delta)
		prospective := make([]byte, max(len(image), at+len(content)))
		copy(prospective, image)
		copy(prospective[at:], content)
		binary.LittleEndian.PutUint32(
			prospective[track.slot:],
			uint32(0x08000000+at),
		) // #nosec G115 -- planAppend bounds the address by ROM MaxSize.
		if err := track.verify(prospective, delta); err != nil {
			return nil, err
		}
		return content, nil
	}, romwrite.PointerSite{
		Owner:        owner,
		Address:      track.slot,
		ExpectedWord: gba.Uint32(image, track.slot),
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

// differSpan is the smallest run of bytes that covers what two encodings disagree on.
// Equal encodings report a zero length.
func differSpan(before, after []byte) (start, length int) {
	if len(before) != len(after) {
		return 0, 0
	}
	first, last := -1, -1
	for index := range before {
		if before[index] == after[index] {
			continue
		}
		if first < 0 {
			first = index
		}
		last = index
	}
	if first < 0 {
		return 0, 0
	}
	return first, last - first + 1
}

// faultTrackShared names the jump word that crosses a track boundary, so the operator
// can see which track keeps the song from moving one.
func faultTrackShared(songID, slot int) error {
	return fault.New(
		ErrTrackShared,
		"game.check_track_independence",
		fault.Context{
			Resource:   "song",
			ResourceID: &songID,
			Range: &fault.Range{
				Offset: slot,
				Length: 4,
			},
		},
		nil,
	)
}
