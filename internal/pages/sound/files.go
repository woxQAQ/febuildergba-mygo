package sound

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// exportSample decodes the tone's wave and hands the file to the window. A tone whose
// word names no decodable header reports the domain error instead of writing a file.
func (p *Page) exportSample(tone sound.Tone) {
	if p.ExportWave == nil || len(tone.Pointers) == 0 {
		return
	}
	data := p.state.Session.Document.Snapshot().Data
	wave, err := sound.ReadWave(data, int(tone.Words[0]))
	if err != nil {
		p.state.Report("editor.operation", err)
		return
	}
	file := wave.WAV()
	if len(file) == 0 {
		p.state.Report("editor.operation", sound.ErrWave)
		return
	}
	p.ExportWave(fmt.Sprintf("tone %03d.wav", tone.Index), file)
}

// importSample asks for a WAV file and freezes it as the selected tone's sample: the
// record is appended and the row is pointed at it, so the review names both before
// any byte is written.
func (p *Page) importSample(current *entry, tone sound.Tone) {
	if p.ChooseSample == nil || p.state.Busy {
		return
	}
	session := p.state.Session
	song := current.song
	p.ChooseSample(func(file []byte, name string, err error) {
		// The dialog outlives the frame that opened it: a result that arrives after the
		// operator moved to another song or another reading is not this row's plan.
		if p.state.Session != session || p.entry != current ||
			current.song != song {
			return
		}
		if err != nil || len(file) == 0 {
			current.err = err
			p.state.Report("editor.operation", err)
			return
		}
		plan, _, planErr := p.state.Session.Songs.PlanSampleImport(
			current.draft,
			song,
			tone.Index,
			file,
		)
		current.plan = plan
		current.err = planErr
		if planErr == nil {
			p.applyAction.Focus()
		}
		p.state.Report("editor.operation", planErr)
	})
}

// sampleReview spells what an import appends and the row it repoints, so the operator
// sees the record it allocates before any byte is written.
func sampleReview(plan *sound.Plan) string {
	imported := plan.Sample()
	if imported == nil {
		return ""
	}
	if imported.Reused {
		return locales.SongSampleRewriteReview(
			fmt.Sprintf("%08X", imported.Record),
			imported.Length,
			imported.PreviousLength,
			imported.Samples,
			imported.Rate,
		)
	}
	return locales.SongSampleImportReview(
		fmt.Sprintf("%08X", imported.Record),
		strconv.Itoa(imported.Length),
		strconv.Itoa(imported.Samples),
		strconv.Itoa(imported.Rate),
		fmt.Sprintf("%08X", imported.Previous),
	)
}

// importMIDI replaces the selected track with the first scored track of a MIDI file. The
// file is read off the UI thread; a result that arrives after the operator moved on is
// dropped, like the other imports.
func (p *Page) importMIDI(current *entry) {
	if p.ChooseMIDI == nil || p.state.Busy {
		return
	}
	session := p.state.Session
	draft, song, track := current.draft, current.song, current.track
	p.ChooseMIDI(func(file []byte, name string, err error) {
		if p.state.Session != session || p.entry != current ||
			current.draft != draft || current.song != song {
			return
		}
		if err != nil || len(file) == 0 {
			current.err = err
			current.plan = nil
			p.state.Report("editor.operation", err)
			return
		}
		plan, _, planErr := p.state.Session.Songs.PlanMIDITrack(
			draft,
			song,
			track,
			file,
		)
		current.midiName = name
		current.plan = plan
		current.err = planErr
		if planErr == nil {
			p.applyAction.Focus()
		}
		p.state.Report("editor.operation", planErr)
	})
}

// midiReview spells what an import replaces and how much music it brings, so the score
// that lands on the selected track is read before it is written.
func midiReview(plan *sound.Plan) string {
	imported := plan.MIDI()
	if imported == nil {
		return ""
	}
	return locales.SongImportMidiReview(
		imported.Source,
		imported.Track,
		imported.Notes,
		imported.Commands,
		imported.Ticks,
	)
}

// chooseSource asks for another image and remembers it; the import itself is a plan the
// operator applies like any other.
func (p *Page) chooseSource(current *entry) {
	if p.ChooseSource == nil || p.state.Busy {
		return
	}
	session := p.state.Session
	p.ChooseSource(func(source []byte, name string, err error) {
		if p.state.Session != session || p.entry != current {
			return
		}
		if err != nil || len(source) == 0 {
			current.err = err
			p.state.Report("editor.operation", err)
			return
		}
		p.source, p.sourceName = source, name
		p.importSong.Focus()
		p.state.Report("editor.operation", nil)
	})
}

// importForm asks which song of the chosen image to copy.
func (p *Page) importForm(current *entry) {
	ui.Column().
		Key("song-import").
		Style(style.Gap(4), style.NoShrink(true)).
		Children(func() {
			source := locales.SongImportSource(p.sourceName)
			ui.Text(source).
				Style(style.FontSize(components.FontCaption), style.SingleLine(true)).
				Tooltip(source)
			ui.Row().
				Style(style.Wrap(true), style.Gap(8), style.Align(style.End)).
				Children(func() {
					label := locales.SongImportId()
					ui.Column().Key("song-import-field").
						Style(style.Width(100), style.Gap(3)).
						Children(func() {
							ui.Text(label).
								Style(style.FontSize(components.FontCaption))
							input := components.TextDraft(
								p.state,
								binding.Text(&current.importID.text, ui.TextInput).
									Ref(&p.importSong).
									Label(label).
									Style(style.FontFeatures("tnum"), style.TextAlign(style.End)).
									Disabled(p.state.Busy),
							)
							if current.importID.invalid {
								input.Style(
									style.TextColor(style.Palette.Danger),
								)
							}
						})
					ui.Button(locales.SongImportGo()).
						Key("song-import-preview").
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							id, err := strconv.Atoi(
								strings.TrimSpace(current.importID.text),
							)
							if err != nil {
								current.importID.invalid = true
								return
							}
							current.importID.invalid = false
							plan, _, planErr := p.state.Session.Songs.PlanImport(
								current.draft,
								p.source,
								id,
							)
							current.plan = plan
							current.err = planErr
							if planErr == nil {
								p.source, p.sourceName = nil, ""
								current.importID = value{}
								p.applyAction.Focus()
							}
							p.state.Report("editor.operation", planErr)
						}))
					ui.Button(locales.Cancel()).Key("song-import-cancel").
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							p.source, p.sourceName = nil, ""
							current.importID = value{}
							p.songActions.Focus()
						}))
				})
		})
}

// duplicate plans a copy of the selected song into the first reserved row.
func (p *Page) duplicate(current *entry, song sound.Song) {
	plan, _, err := p.state.Session.Songs.PlanDuplicate(current.draft, song.ID)
	current.plan = plan
	current.err = err
	if plan != nil {
		p.applyAction.Focus()
	}
	p.state.Report("editor.operation", err)
}

// copyReview spells what a plan allocates, so the operator sees the row it fills before
// any byte is written. A cross-image import carried its samples, so it reports those
// instead of the words that still name the source.
func copyReview(plan *sound.Plan) string {
	copied := plan.Copy()
	if copied == nil {
		return ""
	}
	if copied.Foreign {
		return locales.SongImportReview(
			strconv.Itoa(copied.Target),
			fmt.Sprintf("%08X", copied.Header),
			strconv.Itoa(len(copied.Tracks)),
			fmt.Sprintf("%08X", copied.VoiceGroup),
			strconv.Itoa(copied.Samples),
			strconv.Itoa(copied.SampleBytes),
			strconv.Itoa(copied.SharedSamples),
		)
	}
	return locales.SongDuplicateReview(
		strconv.Itoa(copied.Target),
		fmt.Sprintf("%08X", copied.Header),
		strconv.Itoa(len(copied.Tracks)),
		fmt.Sprintf("%08X", copied.VoiceGroup),
		strconv.Itoa(copied.VoiceGroupPtrs),
	)
}

// audition renders the selected song and hands it to the window, which writes it to the
// cache and asks the desktop to play it. The rendering is the same MIDI file the export
// writes; the instruments are the desktop player's, not the ROM's.
func (p *Page) audition(song sound.Song) {
	if p.Audition == nil || p.state.Busy {
		return
	}
	file, err := renderSong(p.state.Session.Document.Snapshot().Data, song)
	if err != nil {
		p.state.Report("editor.operation", err)
		return
	}
	p.Audition(fmt.Sprintf("song %03d.mid", song.ID), file)
}

// renderSong is the MIDI rendering both the export and the audition hand out.
func renderSong(data []byte, song sound.Song) ([]byte, error) {
	return sound.ExportMIDI(data, song)
}

// export renders the selected song and hands the bytes to the window. The render reads
// the current snapshot, so a draft with pending edits is not what lands in the file.
func (p *Page) export(song sound.Song) {
	if p.Export == nil || p.state.Busy {
		return
	}
	file, err := renderSong(p.state.Session.Document.Snapshot().Data, song)
	if err != nil {
		p.state.Report("editor.operation", err)
		return
	}
	p.Export(fmt.Sprintf("song %03d.mid", song.ID), file)
}
