// Package sound reads the native song table: one row per song, each naming a
// header that carries the track count, playback priority, reverb level and the
// voice group every note of the song is played with.
package sound

import (
	"bytes"
	"math"
	"slices"

	"golang.org/x/text/encoding/japanese"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

const (
	// MaxSongs bounds the table scan. The pinned reader walks consecutive
	// pointers without a limit; an image that names more songs than this is
	// damaged, and a bound keeps a stray pointer run from being read as a table.
	MaxSongs = 2048
	// entrySize is one table row: the header pointer, then a word nothing in
	// the engine reads.
	entrySize = 8
	// headerPrefix is the part of a header that is fixed: track count, block
	// count, priority, reverb and the voice group pointer. Track pointers follow.
	headerPrefix = 8
	// ReverbLimit is the engine's seven-bit reverb field.
	ReverbLimit = 128
	// TextLimit is the highest value the text table can index; the pinned reader
	// uses the same bound before it treats a name word as an address instead.
	TextLimit = 0x7FFF
	// emptyRoomMark ends a sound room table.
	emptyRoomMark = math.MaxUint32
	// roomLookahead is how many empty entries end the sound room scan, matching
	// the pinned reader's ten-entry run.
	roomLookahead = 10
)

var (
	ErrData = fault.Code{
		ID:   "game.invalid_song_table",
		Kind: fault.InvalidData,
	}
	ErrHeader = fault.Code{
		ID:   "game.song_header_unreadable",
		Kind: fault.InvalidData,
	}
	ErrValue = fault.Code{
		ID:   "game.invalid_song_value",
		Kind: fault.InvalidInput,
	}
)

// Format locates the song table and, where the version names its songs, the
// sound room rows that carry those names.
type Format struct {
	// Table is the position of the word holding the song table's address.
	Table int
	// Room is the position of the word holding the sound room table's address;
	// zero when the version has no sound room.
	Room int
	// RoomSize, RoomSong and RoomName describe a sound room row: its stride, and
	// the offsets of the song ID and of the name's text ID.
	RoomSize int
	RoomSong int
	RoomName int
	// Boss, RoomCG and FootSteps are the slots of the three lists beside the song
	// table: the boss music table, the sound room background list, and the class
	// footstep list. Zero means the version has no such table.
	Boss      int
	RoomCG    int
	FootSteps int
	// Switch2 is the slot the class footstep patch keeps its row count in, so the
	// list's length can be read only where the patch wrote it.
	Switch2 int
}

// Song is one table row and the header it names. A header that cannot be read
// keeps its ID and slot, so the row is still visible and still protected.
type Song struct {
	ID           int
	Slot         int // table row position
	Header       int // cartridge address of the header
	HeaderAt     int // header offset in the image, -1 when unreadable
	Tracks       int
	Blocks       int
	Priority     int
	Reverb       int
	VoiceGroup   int // cartridge address of the voice group
	VoiceGroupAt int
	TrackSlots   []int // positions of the track pointer words
	// TextID is the sound room's name as a text ID, and Name is that name when
	// the sound room writes it as an inline Shift-JIS string instead. The
	// Japanese releases do the latter, the localizations the former.
	TextID int
	Name   string
	// Empty marks a row the version reserved but never filled: a header with no
	// tracks. It is not damage, so it carries no error.
	Empty bool
	Err   error
}

// Length is the header span the song declares: the prefix and one pointer per
// track.
func (s Song) Length() int {
	return headerPrefix + s.Tracks*4
}

// Names reports whether the sound room gave this song a name.
func (s Song) Names() bool {
	return s.TextID != 0 || s.Name != ""
}

// Table is the song table as one image declares it.
type Table struct {
	Start int // table offset, -1 when the table pointer does not resolve
	Songs []Song
}

func (t Table) Song(id int) (Song, bool) {
	if id < 0 || id >= len(t.Songs) {
		return Song{}, false
	}
	return t.Songs[id], true
}

// owner names a song in resource claims; ID -1 is the table's declared root.
func (f Format) owner(id int) romwrite.Owner {
	return romwrite.Owner{
		Resource: "song",
		ID:       id,
	}
}

// Read resolves the table and every header it names. A table whose root pointer
// does not resolve is reported rather than returned empty: the declaration is
// wrong, which is not the same as a ROM without songs.
func Read(data []byte, format Format) (Table, error) {
	table := Table{
		Start: -1,
	}
	start, ok := gba.Pointer(data, format.Table)
	if !ok {
		return table, ErrData
	}
	table.Start = start
	names := format.names(data)
	for id := range MaxSongs {
		slot := start + id*entrySize
		header, valid := gba.Pointer(data, slot)
		if !valid {
			break
		}
		table.Songs = append(
			table.Songs,
			format.song(data, id, slot, header, names[id]),
		)
	}
	return table, nil
}

// song reads one header. Values up to the first unreadable field stay, so a
// damaged header still shows what it did declare.
func (f Format) song(data []byte, id, slot, header int, name nameRef) Song {
	song := Song{
		ID:       id,
		Slot:     slot,
		Header:   header,
		HeaderAt: header,
		TextID:   name.textID,
	}
	if name.inline > 0 {
		song.Name = inlineName(data, name.inline)
	}
	if !gba.Within(data, header, headerPrefix) {
		song.Err = ErrHeader
		song.HeaderAt = -1
		return song
	}
	song.Tracks = int(data[header])
	song.Blocks = int(data[header+1])
	song.Priority = int(data[header+2])
	song.Reverb = int(data[header+3])
	song.VoiceGroupAt = header + 4
	song.VoiceGroup = int(gba.Uint32(data, header+4))
	if song.Tracks == 0 {
		song.Empty = true
		return song
	}
	for index := range song.Tracks {
		at := header + headerPrefix + index*4
		if !gba.Within(data, at, 4) {
			song.Err = ErrHeader
			return song
		}
		song.TrackSlots = append(song.TrackSlots, at)
	}
	if !gba.Within(data, header, song.Length()) {
		song.Err = ErrHeader
	}
	return song
}

// nameRef is what a sound room row says about a song's name: either a text ID or
// the address of an inline string.
type nameRef struct {
	textID int
	inline int
}

// names maps a song ID to what its sound room row says about the name. A version
// without a sound room, or one whose table is unreadable, names nothing.
func (f Format) names(data []byte) map[int]nameRef {
	if f.Room <= 0 || f.RoomSize < 8 {
		return nil
	}
	start, ok := gba.Pointer(data, f.Room)
	if !ok {
		return nil
	}
	result := make(map[int]nameRef)
	empty := 0
	for index := range MaxSongs {
		at := start + index*f.RoomSize
		if !gba.Within(data, at, f.RoomSize) {
			break
		}
		first := gba.Uint32(data, at)
		if first == emptyRoomMark {
			break
		}
		if emptyRun(data, at, f.RoomSize) {
			empty++
			if empty > roomLookahead {
				break
			}
			continue
		}
		empty = 0
		if f.RoomName+4 > f.RoomSize {
			break
		}
		song := int(first)
		if _, seen := result[song]; seen {
			continue
		}
		word := int(gba.Uint32(data, at+f.RoomName))
		ref := nameRef{}
		switch inline, ok := gba.Pointer(data, at+f.RoomName); {
		case ok && inline < len(data):
			ref.inline = inline
		case word > 0 && word < TextLimit:
			ref.textID = word
		}
		result[song] = ref
	}
	return result
}

// inlineName decodes a NUL-terminated Shift-JIS name, the form the Japanese
// releases use for sound room entries.
func inlineName(data []byte, at int) string {
	if at < 0 || at >= len(data) {
		return ""
	}
	end := bytes.IndexByte(data[at:], 0)
	if end < 0 {
		return ""
	}
	decoded, err := japanese.ShiftJIS.NewDecoder().Bytes(data[at : at+end])
	if err != nil {
		return ""
	}
	return string(decoded)
}

// emptyRun reports whether the next roomLookahead rows from at hold no data, the
// pinned reader's end condition for a table with trailing slack.
func emptyRun(data []byte, at, size int) bool {
	end := at + size*roomLookahead
	if !gba.Within(data, at, size*roomLookahead) {
		end = len(data)
	}
	row := data[at:min(at+size, end)]
	if !emptyRow(row) {
		return false
	}
	for next := at + size; next < end; next += size {
		if !emptyRow(data[next:min(next+size, end)]) {
			return false
		}
	}
	return true
}

func emptyRow(row []byte) bool {
	for _, b := range row {
		if b != 0 && b != 0xFF {
			return false
		}
	}
	return true
}

// Claims protects the root pointers, every table row, and the headers and track
// pointers each row declares. A row whose header is unreadable still owns its
// own slot: the pointer was read there, whatever it led to.
func (f Format) Claims(data []byte) []romwrite.Claim {
	var claims []romwrite.Claim
	root := f.owner(-1)
	for _, site := range []int{f.Table, f.Room} {
		if site >= 0xC0 && gba.Within(data, site, 4) {
			claims = append(claims, romwrite.Claim{
				Start: site,
				End:   site + 4,
				Owner: root,
				Site:  true,
			})
		}
	}
	table, err := Read(data, f)
	if err != nil {
		return claims
	}
	for _, song := range table.Songs {
		owner := f.owner(song.ID)
		claims = append(claims, romwrite.Claim{
			Start: song.Slot,
			End:   song.Slot + 4,
			Owner: owner,
			Site:  true,
		})
		if song.HeaderAt < 0 {
			continue
		}
		length := song.Length()
		if !gba.Within(data, song.HeaderAt, length) {
			length = len(data) - song.HeaderAt
		}
		if length <= 0 {
			continue
		}
		claims = append(claims, romwrite.Claim{
			Start: song.HeaderAt,
			End:   song.HeaderAt + length,
			Owner: owner,
		})
		// The voice group word is a pointer position: a song names a group, and the
		// reverse answer should say so rather than leaving the group unattributed.
		if _, ok := resolve(data, song.VoiceGroup); ok {
			claims = append(claims, romwrite.Claim{
				Start: song.VoiceGroupAt,
				End:   song.VoiceGroupAt + 4,
				Owner: owner,
				Host:  owner,
				Site:  true,
			})
		}
		for index, site := range song.TrackSlots {
			track := ReadTrack(data, index, site)
			if !gba.Within(data, site, 4) {
				continue
			}
			claims = append(claims, romwrite.Claim{
				Start: site,
				End:   site + 4,
				Owner: owner,
				// The header is the record this word sits in, so the song may
				// redirect its own track without asking the header's owner.
				Host: owner,
				Site: true,
			})
			// A walked track has an extent, so the word can be a pointer position
			// without reporting a dangling reference: what it names is claimed.
			if track.Length() <= 0 ||
				!gba.Within(data, track.At, track.Length()) {
				continue
			}
			claims = append(claims, romwrite.Claim{
				Start: track.At,
				End:   track.At + track.Length(),
				Owner: owner,
			})
		}
	}
	return groupClaims(
		data,
		f.voiceOwners(table.Songs),
		claims,
		romwrite.Range{
			Start: table.Start,
			End:   table.Start + len(table.Songs)*entrySize,
		},
	)
}

// TrackAddresses lists the cartridge addresses a song names as its tracks, for
// callers that report what a header reaches.
func (s Song) TrackAddresses(data []byte) []int {
	addresses := make([]int, 0, len(s.TrackSlots))
	for _, site := range s.TrackSlots {
		if gba.Within(data, site, 4) {
			addresses = append(addresses, int(gba.Uint32(data, site)))
		}
	}
	return slices.Clip(addresses)
}
