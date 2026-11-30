package game

import "github.com/woxQAQ/febuildergba-mygo/game/sound"

// SongTable reads the song table of the supplied image. Editing goes through
// Session.Songs, which keeps a draft; this reads without holding one, for
// callers that report or browse.
func (s *Session) SongTable(data []byte) (sound.Table, error) {
	return sound.Read(data, s.format.songs)
}

// SongFormat reports where this version declares its song table and sound room,
// so a caller can tell an absent table from an unreadable one.
func (s *Session) SongFormat() sound.Format {
	return s.format.songs
}

// VoiceGroupAt reports the address an ordinal names, in the order the claims use: the
// distinct addresses the table names, sorted. Callers that hold an ordinal from a claim
// need the address to find the song that names it.
func (s *Session) VoiceGroupAt(data []byte, ordinal int) (int, bool) {
	for address, owner := range s.format.songs.VoiceOwners(data) {
		if owner.ID == ordinal {
			return address, true
		}
	}
	return 0, false
}
