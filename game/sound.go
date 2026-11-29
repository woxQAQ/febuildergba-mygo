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
