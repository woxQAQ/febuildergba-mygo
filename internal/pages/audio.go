package pages

import (
	"time"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
)

// AudioStatus is a point-in-time snapshot of the window's built-in m4a player.
type AudioStatus struct {
	Active    bool
	Playing   bool
	IsTone    bool
	SongID    int
	Position  time.Duration
	Duration  time.Duration
	HasLoop   bool
	LoopStart time.Duration
	Loop      bool
	Volume    float64
	TrackMask uint64
}

// AudioActions connects the sound page's built-in player controls to the window's
// native audio backend.
type AudioActions struct {
	PlaySong      func(data []byte, song sound.Song) error
	PlayTone      func(data []byte, tone sound.Tone, key int) error
	TogglePause   func() error
	Stop          func()
	Seek          func(position time.Duration)
	SetLoop       func(enabled bool)
	SetVolume     func(volume float64)
	SetTrackMuted func(track int, muted bool)
	Status        func() AudioStatus
}
