package app

import (
	"sync"
	"time"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
)

var errAudioUnavailable = fault.Code{
	ID:   "app.audio_unavailable",
	Kind: fault.Unsupported,
}

type audioStream interface {
	Start() error
	Pause() error
	Close()
}

// songPlayer coordinates one window's built-in GBA m4a synthesizer and OS audio
// output stream. All methods are safe to call from the UI thread while the OS
// audio thread pulls samples concurrently.
type songPlayer struct {
	mu        sync.Mutex
	open      func(sampleRate int, fill func([]int16) int) (audioStream, error)
	onChanged func()

	synth     *sound.Synth
	stream    audioStream
	playing   bool
	isTone    bool
	songID    int
	loop      bool
	volume    float64
	trackMask uint64
}

func newSongPlayer(onChanged func()) *songPlayer {
	return &songPlayer{
		open:      openAudioStream,
		onChanged: onChanged,
		songID:    -1,
		loop:      true,
		volume:    0.85,
	}
}

func (p *songPlayer) PlaySong(data []byte, song sound.Song) error {
	synth, err := sound.NewSynth(data, song, sound.SynthSampleRate)
	if err != nil {
		return fault.Wrap(err, "app.play_song", fault.Context{})
	}
	return p.startSynth(synth, song.ID, false)
}

func (p *songPlayer) PlayTone(data []byte, tone sound.Tone, key int) error {
	synth, err := sound.NewToneSynth(data, tone, key, 112, sound.SynthSampleRate)
	if err != nil {
		return fault.Wrap(err, "app.play_tone", fault.Context{})
	}
	return p.startSynth(synth, -1, true)
}

func (p *songPlayer) startSynth(synth *sound.Synth, songID int, isTone bool) error {
	// Close any previous stream before opening the new one (outside p.mu so an
	// in-flight audio callback can never deadlock on p.mu).
	p.Stop()

	p.mu.Lock()
	synth.SetLoop(p.loop && !isTone)
	synth.SetVolume(p.volume)
	if !isTone {
		for track := range synth.TrackCount() {
			if track < 64 && (p.trackMask&(1<<track)) != 0 {
				synth.SetTrackMuted(track, true)
			}
		}
	}
	p.mu.Unlock()

	stream, err := p.open(sound.SynthSampleRate, func(buf []int16) int {
		frames := synth.Render(buf)
		if synth.Finished() {
			p.finishIfCurrent(synth)
		}
		return frames
	})
	if err != nil {
		return fault.Wrap(err, "app.audio_open", fault.Context{})
	}
	if err := stream.Start(); err != nil {
		stream.Close()
		return fault.Wrap(err, "app.audio_start", fault.Context{})
	}

	p.mu.Lock()
	p.synth = synth
	p.stream = stream
	p.playing = true
	p.isTone = isTone
	p.songID = songID
	p.mu.Unlock()

	p.notify()
	return nil
}

func (p *songPlayer) finishIfCurrent(synth *sound.Synth) {
	p.mu.Lock()
	if p.synth != synth || !p.playing {
		p.mu.Unlock()
		return
	}
	p.playing = false
	stream := p.stream
	p.stream = nil
	p.mu.Unlock()

	if stream != nil {
		// Close asynchronously because this runs from inside the audio callback.
		go stream.Close()
	}
	p.notify()
}

func (p *songPlayer) TogglePause() error {
	p.mu.Lock()
	synth := p.synth
	stream := p.stream
	playing := p.playing
	p.mu.Unlock()

	if synth == nil {
		return nil
	}
	if playing {
		if stream != nil {
			if err := stream.Pause(); err != nil {
				return fault.Wrap(err, "app.audio_pause", fault.Context{})
			}
		}
		p.mu.Lock()
		if p.synth == synth {
			p.playing = false
		}
		p.mu.Unlock()
		p.notify()
		return nil
	}

	// If the stream already closed after natural completion, rewind and open a fresh stream.
	if synth.Finished() {
		synth.Reset()
	}
	if stream == nil {
		var err error
		stream, err = p.open(sound.SynthSampleRate, func(buf []int16) int {
			frames := synth.Render(buf)
			if synth.Finished() {
				p.finishIfCurrent(synth)
			}
			return frames
		})
		if err != nil {
			return fault.Wrap(err, "app.audio_open", fault.Context{})
		}
		p.mu.Lock()
		if p.synth != synth {
			p.mu.Unlock()
			stream.Close()
			return nil
		}
		p.stream = stream
		p.mu.Unlock()
	}
	if err := stream.Start(); err != nil {
		return fault.Wrap(err, "app.audio_start", fault.Context{})
	}
	p.mu.Lock()
	if p.synth == synth {
		p.playing = true
	}
	p.mu.Unlock()
	p.notify()
	return nil
}

func (p *songPlayer) Stop() {
	p.mu.Lock()
	// A finished song still has a synth for replay, even without a stream.
	if p.synth == nil {
		p.mu.Unlock()
		return
	}
	stream := p.stream
	p.stream = nil
	p.synth = nil
	p.playing = false
	p.isTone = false
	p.songID = -1
	p.mu.Unlock()

	if stream != nil {
		stream.Close()
	}
	p.notify()
}

func (p *songPlayer) Seek(position time.Duration) {
	p.mu.Lock()
	synth := p.synth
	p.mu.Unlock()
	if synth != nil {
		synth.Seek(position)
		p.notify()
	}
}

func (p *songPlayer) SetLoop(enabled bool) {
	p.mu.Lock()
	p.loop = enabled
	synth := p.synth
	isTone := p.isTone
	p.mu.Unlock()
	if synth != nil && !isTone {
		synth.SetLoop(enabled)
	}
	p.notify()
}

func (p *songPlayer) SetVolume(volume float64) {
	volume = max(0.0, min(1.0, volume))
	p.mu.Lock()
	p.volume = volume
	synth := p.synth
	p.mu.Unlock()
	if synth != nil {
		synth.SetVolume(volume)
	}
}

func (p *songPlayer) SetTrackMuted(track int, muted bool) {
	if track < 0 || track >= 64 {
		return
	}
	p.mu.Lock()
	if muted {
		p.trackMask |= 1 << track
	} else {
		p.trackMask &^= 1 << track
	}
	synth := p.synth
	isTone := p.isTone
	p.mu.Unlock()
	if synth != nil && !isTone {
		synth.SetTrackMuted(track, muted)
	}
	p.notify()
}

func (p *songPlayer) Status() pages.AudioStatus {
	p.mu.Lock()
	synth := p.synth
	status := pages.AudioStatus{
		Active:    synth != nil,
		Playing:   p.playing,
		IsTone:    p.isTone,
		SongID:    p.songID,
		Loop:      p.loop,
		Volume:    p.volume,
		TrackMask: p.trackMask,
	}
	p.mu.Unlock()

	if synth != nil {
		status.Position = synth.Position()
		status.Duration = synth.Duration()
		status.HasLoop = synth.HasLoop()
		status.LoopStart = synth.LoopStart()
	}
	return status
}

func (p *songPlayer) notify() {
	if p.onChanged != nil {
		p.onChanged()
	}
}

func (p *songPlayer) actions() pages.AudioActions {
	return pages.AudioActions{
		PlaySong:      p.PlaySong,
		PlayTone:      p.PlayTone,
		TogglePause:   p.TogglePause,
		Stop:          p.Stop,
		Seek:          p.Seek,
		SetLoop:       p.SetLoop,
		SetVolume:     p.SetVolume,
		SetTrackMuted: p.SetTrackMuted,
		Status:        p.Status,
	}
}
