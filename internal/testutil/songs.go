package testutil

// NewSongFixture writes a song table at the version's confirmed song-table slot:
// one song with two tracks, one whose header declares no tracks (a reserved row),
// and a sound room naming both. The room names the first song with a text ID and,
// where the version writes names inline, the second with a Shift-JIS string.
//
// Addresses come from the version files, not from production format wiring, so a
// wrong slot is a fixture bug rather than a passing test.
func NewSongFixture(version string) *FixtureBuilder {
	var f *FixtureBuilder
	var table, room, roomSize, roomName int
	switch version {
	case versionFE8U:
		f = NewMinimalFE8U()
		table, room, roomSize, roomName = 0x28BC, 0x1BC14, 16, 12
	case versionFE8J:
		f = NewMinimalFE8J()
		table, room, roomSize, roomName = 0xD5024, 0xB5044, 16, 12
	case versionFE7U:
		f = NewMinimalFE7U()
		table, room, roomSize, roomName = 0x3F50, 0x1B468, 16, 12
	case versionFE7J:
		f = NewMinimalFE7J()
		table, room, roomSize, roomName = 0x3E2C, 0x1B844, 16, 12
	case versionFE6:
		f = NewMinimalFE6()
		table, room, roomSize, roomName = 0x3748, 0x8B9C4, 12, 4
	default:
		panic("unsupported song fixture")
	}
	// The payloads live above the tables the minimal fixtures define, leaving their
	// bytes untouched.
	tableAt := 0x180000
	firstHeader := 0x181000
	reservedHeader := 0x182000
	secondHeader := 0x183000
	roomAt := 0x184000
	inlineName := 0x185000
	f.MarkPosition("song_table", table)
	f.MarkPosition("song_rows", tableAt)
	f.MarkPosition("song_room", room)
	f.MarkPosition("song_first", firstHeader)
	f.MarkPosition("song_second", secondHeader)
	f.MarkPosition("song_reserved", reservedHeader)
	f.MarkPosition("song_inline_name", inlineName)

	f.WritePointer(table, tableAt)
	f.WritePointer(tableAt, firstHeader)
	f.WritePointer(tableAt+4, 0)
	f.WritePointer(tableAt+8, reservedHeader)
	f.WritePointer(tableAt+12, 0)
	f.WritePointer(tableAt+16, secondHeader)
	f.WritePointer(tableAt+20, 0)

	// The voice groups both songs name: song 0's holds one tone of each kind the
	// reader classifies, song 2's holds a single direct sound tone.
	f.MarkPosition("voice_group_first", 0x186000)
	f.MarkPosition("voice_group_second", 0x189000)
	f.WriteU8(0x186000, 0x00) // direct sound
	f.WriteU8(0x186001, 0x3C)
	f.WriteU8(0x186002, 0x80)
	f.WriteU8(0x186003, 0x40)
	f.WritePointer(0x186004, 0x18B000)
	f.WritePointer(0x186008, 0x18C000)
	f.WriteU8(0x18600C, 0x09) // square, no sample
	f.WriteU8(0x18600D, 0x24)
	f.WriteU8(0x18600E, 0x10)
	f.WriteU8(0x18600F, 0x00)
	f.WriteU8(0x186018, 0x40) // keysplit
	f.WriteU8(0x186019, 0x40)
	f.WriteU8(0x18601A, 0x20)
	f.WriteU8(0x18601B, 0x00)
	f.WritePointer(0x18601C, 0x18D000)
	f.WritePointer(0x186020, 0x18E000)
	f.WriteU8(0x186024, 0x80) // drum set
	f.WriteU8(0x186025, 0x30)
	f.WriteU8(0x186026, 0x00)
	f.WriteU8(0x186027, 0x00)
	f.WritePointer(0x186028, 0x18F000)
	f.WriteU8(0x186030, 0x7F) // a type the reader does not classify
	f.WriteU8(0x186031, 0x11)
	f.WriteU8(0x186032, 0x22)
	f.WriteU8(0x186033, 0x33)
	f.WriteU8(0x189000, 0x18) // direct sound, unreadable wave pointer
	f.WriteU8(0x189001, 0x20)
	f.WriteU8(0x189002, 0x40)
	f.WriteU8(0x189003, 0x00)
	f.WriteU32(0x189004, 0x00000000)

	// The three tracks the songs name, as command streams: one note and a FINE, a
	// wait before the note, and an empty track.
	f.MarkPosition("track_first", 0x187000)
	f.MarkPosition("track_waiting", 0x188000)
	f.MarkPosition("track_empty", 0x18A000)
	f.WriteAt(0x187000, []byte{0xD2, 0x30, 0x64, 0x80, 0xB1})
	f.WriteAt(0x188000, []byte{0x80, 0xD2, 0x30, 0x64, 0x8A, 0xB1})
	f.WriteAt(0x18A000, []byte{0xB1})

	// Song 0: two tracks, priority 10, reverb 100, voice group at 0x186000.
	f.WriteU8(firstHeader, 2)
	f.WriteU8(firstHeader+1, 0)
	f.WriteU8(firstHeader+2, 10)
	f.WriteU8(firstHeader+3, 100)
	f.WritePointer(firstHeader+4, 0x186000)
	f.WritePointer(firstHeader+8, 0x187000)
	f.WritePointer(firstHeader+12, 0x188000)

	// Song 1: a reserved row the version never filled.
	f.WriteU8(reservedHeader, 0)

	// Song 2: one track, distinct field values.
	f.WriteU8(secondHeader, 1)
	f.WriteU8(secondHeader+1, 0)
	f.WriteU8(secondHeader+2, 20)
	f.WriteU8(secondHeader+3, 50)
	f.WritePointer(secondHeader+4, 0x189000)
	f.WritePointer(secondHeader+8, 0x18A000)

	f.WritePointer(room, roomAt)
	f.WriteU32(roomAt, 0)
	if roomName == 4 {
		// FE6 writes the name id in the second word of a twelve-byte row.
		f.WriteU32(roomAt+4, 0x21)
	} else {
		f.WriteU32(roomAt+roomName, 0x21)
	}
	second := roomAt + roomSize
	f.WriteU32(second, 2)
	switch {
	case version == versionFE7J:
		// The Japanese release writes the name where the localization keeps an id:
		// a pointer to a NUL-terminated Shift-JIS string.
		f.WriteAt(inlineName, []byte{0x83, 0x65, 0x83, 0x58, 0x83, 0x67, 0})
		f.WritePointer(second+roomName, inlineName)
	case roomName == 4:
		f.WriteU32(second+4, 0x22)
	default:
		f.WriteU32(second+roomName, 0x22)
	}
	return f
}
