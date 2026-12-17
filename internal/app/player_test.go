package app

import (
	"encoding/binary"
	"sync"
	"testing"
	"time"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
)

type fakeAudioStream struct {
	mu      sync.Mutex
	fill    func([]int16) int
	started bool
	paused  bool
	closed  bool
}

func (f *fakeAudioStream) Start() error {
	f.mu.Lock()
	f.started = true
	f.paused = false
	f.mu.Unlock()
	return nil
}

func (f *fakeAudioStream) Pause() error {
	f.mu.Lock()
	f.paused = true
	f.mu.Unlock()
	return nil
}

func (f *fakeAudioStream) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

func (f *fakeAudioStream) pull(frames int) []int16 {
	buf := make([]int16, frames*2)
	f.fill(buf)
	return buf
}

func syntheticPlayerSong() ([]byte, sound.Song) {
	const romBase = 0x08000000
	data := make([]byte, 0x2000)

	// Square wave voice 0 in voicegroup at 0x0400.
	const groupAt = 0x0400
	data[groupAt+0] = 0x01
	data[groupAt+1] = 60
	binary.LittleEndian.PutUint32(data[groupAt+4:], 2)
	binary.LittleEndian.PutUint32(data[groupAt+8:], 0x010C0100)

	// Track 0 at 0x0800: 120 BPM, voice 0, one 24-tick note, wait 24, FINE.
	const trackAt = 0x0800
	copy(data[trackAt:], []byte{0xBB, 60, 0xBD, 0, 0xBE, 100, 0xE7, 60, 100, 0x98, 0xB1})

	// Song header at 0x0200.
	const headerAt = 0x0200
	data[headerAt+0] = 1
	binary.LittleEndian.PutUint32(data[headerAt+4:], romBase+groupAt)
	binary.LittleEndian.PutUint32(data[headerAt+8:], romBase+trackAt)

	return data, sound.Song{
		ID:         7,
		Header:     romBase + headerAt,
		Tracks:     1,
		VoiceGroup: romBase + groupAt,
		TrackSlots: []int{headerAt + 8},
	}
}

func TestSongPlayerLifecyclePauseSeekMuteAndFinish(t *testing.T) {
	data, song := syntheticPlayerSong()
	var streams []*fakeAudioStream
	changes := 0

	player := newSongPlayer(func() {
		changes++
	})
	player.open = func(_ int, fill func([]int16) int) (audioStream, error) {
		st := &fakeAudioStream{
			fill: fill,
		}
		streams = append(streams, st)
		return st, nil
	}

	if err := player.PlaySong(data, song); err != nil {
		t.Fatalf("PlaySong failed: %v", err)
	}
	if changes != 1 {
		t.Fatalf("starting from idle sent %d changes, want 1", changes)
	}
	st := player.Status()
	if !st.Active || !st.Playing || st.SongID != 7 {
		t.Fatalf("unexpected status after play: %+v", st)
	}
	if len(streams) != 1 || !streams[0].started {
		t.Fatalf("expected 1 started stream")
	}

	// Pause and resume.
	if err := player.TogglePause(); err != nil {
		t.Fatalf("pause failed: %v", err)
	}
	if player.Status().Playing {
		t.Fatalf("expected paused")
	}
	if err := player.TogglePause(); err != nil {
		t.Fatalf("resume failed: %v", err)
	}
	if !player.Status().Playing {
		t.Fatalf("expected playing after resume")
	}

	// Volume, mute, loop, seek.
	player.SetVolume(0.5)
	player.SetTrackMuted(0, true)
	player.SetLoop(false)
	player.Seek(200 * time.Millisecond)
	st = player.Status()
	if st.Volume != 0.5 || st.TrackMask != 1 || st.Loop {
		t.Fatalf("unexpected settings status: %+v", st)
	}
	if st.Position < 150*time.Millisecond {
		t.Fatalf("expected seeked position, got %v", st.Position)
	}

	// Pull samples until natural completion -> Playing turns false cleanly.
	for range 40 {
		streams[0].pull(2048)
		if !player.Status().Playing {
			break
		}
	}
	if player.Status().Playing {
		t.Fatalf("expected song to finish naturally")
	}

	// Natural completion leaves a song available to replay without a stream.
	beforeStop := changes
	player.Stop()
	st = player.Status()
	if st.Active || st.Playing || st.SongID != -1 {
		t.Fatalf("expected inactive status after Stop, got %+v", st)
	}
	if changes != beforeStop+1 {
		t.Fatalf("stopping a finished song sent %d changes, want 1", changes-beforeStop)
	}
	player.Stop()
	if changes != beforeStop+1 {
		t.Fatal("stopping an idle player requested another window refresh")
	}
}
