package sound

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// PlaybackStatus is a point-in-time snapshot of the built-in m4a player.
type PlaybackStatus struct {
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

// Playback connects the sound page's built-in player controls to the owning
// window's native audio output.
type Playback struct {
	PlaySong      func(data []byte, song sound.Song) error
	PlayTone      func(data []byte, tone sound.Tone, key int) error
	TogglePause   func() error
	Stop          func()
	Seek          func(position time.Duration)
	SetLoop       func(enabled bool)
	SetVolume     func(volume float64)
	SetTrackMuted func(track int, muted bool)
	Status        func() PlaybackStatus
}

// Deactivate stops built-in playback when the operator leaves the Music page.
func (p *Page) Deactivate() {
	p.stopPlayback()
}

func (p *Page) stopPlayback() {
	if p.Playback.Stop != nil {
		p.Playback.Stop()
	}
}

func (p *Page) playbackStatus() PlaybackStatus {
	if p.Playback.Status == nil {
		return PlaybackStatus{
			SongID: -1,
			Loop:   true,
			Volume: 0.85,
		}
	}
	return p.Playback.Status()
}

func (p *Page) playOrToggle(song sound.Song) {
	if p.Playback.PlaySong == nil || p.state.Busy {
		return
	}
	status := p.playbackStatus()
	if status.Active && !status.IsTone && status.SongID == song.ID &&
		p.Playback.TogglePause != nil {
		if err := p.Playback.TogglePause(); err != nil {
			p.state.SetErr(err)
			p.state.Report("editor.operation", err)
		}
		return
	}
	data := p.state.Session.Document.Snapshot().Data
	if err := p.Playback.PlaySong(data, song); err != nil {
		p.state.SetErr(err)
		p.state.Report("editor.operation", err)
	}
}

func (p *Page) previewTone(tone sound.Tone) {
	if p.Playback.PlayTone == nil || p.state.Busy {
		return
	}
	key := 60
	if tone.Key > 0 && tone.Key < 128 &&
		(tone.Kind == sound.ToneDrum || (tone.Type&0x08) != 0) {
		key = int(tone.Key)
	}
	data := p.state.Session.Document.Snapshot().Data
	if err := p.Playback.PlayTone(data, tone, key); err != nil {
		p.state.SetErr(err)
		p.state.Report("editor.operation", err)
	}
}

// playerBar draws the built-in GBA m4a transport strip (play/pause, stop, seek,
// loop and volume) directly inside the song detail pane.
func (p *Page) playerBar(c *ui.Context, song sound.Song, readable bool) {
	if p.Playback.PlaySong == nil {
		return
	}
	status := p.playbackStatus()
	if status.Playing {
		c.After(60 * time.Millisecond)
	}
	isCurrent := status.Active && !status.IsTone && status.SongID == song.ID
	playingCurrent := isCurrent && status.Playing

	playIcon, playLabel := icons.Lucide.Play(), locales.SongPlay()
	if playingCurrent {
		playIcon, playLabel = icons.Lucide.Pause(), locales.SongPause()
	}

	t := c.Theme()
	ui.Row(c.Key("song-player")).
		Wrap().
		Gap(8).
		Padding(6, 10).
		AlignItems(ui.Center).
		Background(components.StageSurface(t)).
		Border(1, t.Border).
		Radius(t.Radius).
		Shrink(0).
		Children(func() {
			playBtn := ui.Button
			if playingCurrent {
				playBtn = ui.PrimaryButton
			}
			playBtn(c.Key("play-toggle"), "").
				Size(30, 26).
				Padding(0).
				Shrink(0).
				Label(playLabel).
				Tooltip(locales.SongPlayHint()).
				Disabled(p.state.Busy || !readable).
				OnClick(func() {
					p.playOrToggle(song)
				}).
				Children(func() {
					ui.Icon(c, playIcon).Size(15, 15)
				})

			components.ActionButton(c.Key("play-stop"), icons.Lucide.Square(), locales.SongStop()).
				Disabled(p.state.Busy || !status.Active).
				OnClick(p.stopPlayback)

			var posSec, durSec float64
			if isCurrent {
				posSec = status.Position.Seconds()
				durSec = status.Duration.Seconds()
			}
			if durSec < 0.1 {
				durSec = 1.0
			}
			if posSec > durSec {
				posSec = durSec
			}
			ui.Slider(c.Key("play-seek"), &posSec, 0, durSec).
				Grow(1).
				MinWidth(110).
				Label(locales.SongSeek()).
				Disabled(p.state.Busy || !isCurrent || p.Playback.Seek == nil).
				OnChange(func() {
					if p.Playback.Seek != nil {
						p.Playback.Seek(time.Duration(posSec * float64(time.Second)))
					}
				})

			timeText := "00:00 / 00:00"
			if isCurrent {
				timeText = fmt.Sprintf(
					"%s / %s",
					formatPlaybackTime(status.Position),
					formatPlaybackTime(status.Duration),
				)
			}
			ui.Text(c, timeText).
				FontSize(components.FontCaption).
				FontFeatures("tnum").
				TextColor(t.TextMuted).
				Shrink(0)

			components.ToolbarDivider(c)

			loopOn := status.Loop
			components.ActionToggle(
				c.Key("play-loop"),
				&loopOn,
				icons.Lucide.Repeat(),
				locales.SongLoop(),
			).
				Tooltip(locales.SongLoopHint()).
				Disabled(p.state.Busy || p.Playback.SetLoop == nil).
				OnChange(func() {
					if p.Playback.SetLoop != nil {
						p.Playback.SetLoop(loopOn)
					}
				})

			vol := status.Volume * 100
			muted := status.Volume <= 0.001
			volIcon, volLabel := icons.Lucide.Volume2(), locales.SongMute()
			if muted {
				volIcon, volLabel = icons.Lucide.VolumeX(), locales.SongUnmute()
			}
			components.ActionButton(c.Key("play-mute"), volIcon, volLabel).
				Disabled(p.state.Busy || p.Playback.SetVolume == nil).
				OnClick(func() {
					if p.Playback.SetVolume == nil {
						return
					}
					if muted {
						restore := p.prevVolume
						if restore <= 0.05 {
							restore = 0.85
						}
						p.Playback.SetVolume(restore)
					} else {
						p.prevVolume = status.Volume
						p.Playback.SetVolume(0)
					}
				})

			ui.Slider(c.Key("play-volume"), &vol, 0, 100).
				Width(76).
				Shrink(0).
				Label(locales.SongVolume()).
				Tooltip(fmt.Sprintf("%s %d%%", locales.SongVolume(), int(vol+0.5))).
				Disabled(p.state.Busy || p.Playback.SetVolume == nil).
				OnChange(func() {
					if p.Playback.SetVolume != nil {
						p.Playback.SetVolume(vol / 100.0)
					}
				})
		})
}

func formatPlaybackTime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}
