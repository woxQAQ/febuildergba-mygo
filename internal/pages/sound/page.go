// Package sound browses the song table and edits the header fields a draft owns.
package sound

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// value is one header field as it was typed. The draft holds the value that was
// read; the text is what it has to parse back to.
type value struct {
	text    string
	invalid bool
}

type entry struct {
	draft *sound.Draft
	plan  *sound.Plan
	err   error
	// song is the selected row, and loaded records which row the three fields
	// were filled from, so a value typed for one song never reaches another.
	song   int
	loaded int
	list   ui.ListState
	// tone is the selected tone of the song's voice group, and toneLoaded records
	// which tone the three inputs were filled from.
	trackList  ui.ListState
	tone       int
	toneLoaded int
	tones      ui.ListState
	// detail switches the lower pane between the read-only track list and the tone
	// table.
	detail   int
	key      value
	length   value
	pan      value
	priority value
	reverb   value
	group    value
	focus    ui.Handle
	// importID is the song number to copy from the chosen image.
	importID value
}

func (e *entry) invalid() bool {
	return e.priority.invalid || e.reverb.invalid || e.group.invalid
}

type Page struct {
	state *editor.State
	entry *entry
	// split holds the navigation width the operator dragged to.
	split components.Sidebar
	// Export hands the rendered file to the window, which owns the save dialog.
	Export func(name string, content []byte)
	// ExportWave hands a decoded sample to the same dialog.
	ExportWave func(name string, content []byte)
	// openSong is a row a reference asked for, applied once the table is read.
	openSong int
	// openGroup is a voice group address to reveal through the song that names it.
	openGroup int
	// ChooseSource asks the window for another image to import from. The bytes arrive on
	// the UI thread; the dialog and the file read happen off it.
	ChooseSource func(done func(source []byte, name string, err error))
	// source is the image the operator chose, kept until the page resets.
	source     []byte
	sourceName string
}

func New(state *editor.State) *Page {
	return &Page{state: state, openSong: -1}
}

// Open selects a song, so a claim on that row lands where it is edited.
func (p *Page) Open(id int) {
	p.openSong = max(id, 0)
	p.entry = nil
}

// OpenVoiceGroup selects the first song that names a voice group, which is what a claim
// on that table can land on: the table has no editor of its own.
func (p *Page) OpenVoiceGroup(address int) {
	p.openSong = -1
	p.entry = nil
	p.openGroup = address
}

// Reset forgets the reading on screen; the next frame reads the image again.
func (p *Page) Reset() {
	*p = *New(p.state)
}

// draft reuses the reading already on screen. A reading that no longer applies and
// holds no edit is dropped; one that holds an edit is kept so the operator does not
// lose work without saying so.
func (p *Page) draft() *entry {
	current := p.entry
	if current != nil && current.draft != nil &&
		!current.draft.Current(p.state.Session.Songs) &&
		!current.draft.Modified() {
		current = nil
	}
	if current == nil {
		current = &entry{loaded: -1, toneLoaded: -1}
		current.draft, current.err = p.state.Session.Songs.NewDraft()
		p.entry = current
	}
	return current
}

func (p *Page) View(c *ui.Context) {
	ui.Column(c).Fill().MinHeight(0).Gap(8).Padding(12).Children(func() {
		ui.Text(c, locales.SongHelp()).TextColor(c.Theme().TextMuted)
		current := p.draft()
		if current.draft == nil {
			ui.Text(c, components.ErrorText(current.err)).
				Padding(10, 12).
				TextColor(c.Theme().Danger)
			return
		}
		songs := current.draft.Songs()
		if p.openSong >= 0 {
			current.song = min(p.openSong, len(songs)-1)
			p.openSong = -1
			p.entry = current
		}
		if p.openGroup != 0 {
			for _, song := range songs {
				if song.VoiceGroup == p.openGroup {
					current.song = song.ID
					break
				}
			}
			p.openGroup = 0
		}
		if current.song >= len(songs) {
			current.song = 0
		}
		// Stretch gives the row's height to its panes; without it each pane takes its
		// intrinsic height and a thousand-row table leaves the page.
		// A split gives both sides the window's height, which is what keeps a
		// thousand-row table inside the page instead of growing past it.
		p.split.Render(
			c,
			420,
			func() { p.table(c, current, songs) },
			func() {
				ui.Column(c).Fill().MinHeight(0).Padding(0, 12, 0, 0).Gap(8).
					Children(func() {
						p.form(c, current, songs)
						ui.Row(c).Shrink(0).Children(func() {
							ui.Tabs(
								c,
								&current.detail,
								locales.SongDetailTracks(),
								locales.SongDetailTones(),
							).Shrink(0)
						})
						if current.detail == 0 {
							p.tracks(c, current, songs)
							return
						}
						p.tones(c, current, songs)
					})
			},
		)
	})
}

func (p *Page) table(c *ui.Context, current *entry, songs []sound.Song) {
	muted := c.Theme().TextMuted
	columns := []ui.TableColumn{
		{Title: locales.SongId(), Width: 64},
		{Title: locales.SongName()},
		{Title: locales.SongTracks(), Width: 64},
		{Title: locales.SongPriority(), Width: 80},
		{Title: locales.SongReverb(), Width: 80},
		{Title: locales.SongVoiceGroup(), Width: 120},
	}
	current.list.Selected = &current.song
	table := ui.Table(c.Key("songs"), &current.list, columns, len(songs),
		func(row, column int) {
			song := songs[row]
			switch column {
			case 0:
				ui.Textf(c, "%d", song.ID).FontFeatures("tnum")
			case 1:
				name := p.name(song)
				element := ui.Text(c, name).SingleLine().Tooltip(name)
				if song.Empty || song.Err != nil {
					element.TextColor(muted)
				}
			case 2:
				ui.Textf(c, "%d", song.Tracks).FontFeatures("tnum")
			case 3:
				ui.Textf(c, "%d", song.Priority).FontFeatures("tnum")
			case 4:
				ui.Textf(c, "%d", song.Reverb).FontFeatures("tnum")
			case 5:
				address := fmt.Sprintf("0x%08X", song.VoiceGroup)
				ui.Text(c, address).
					Font("monospace").
					SingleLine().
					Tooltip(address)
			}
		})
	table.Grow(1).Bind(&current.focus)
}

// name reads the sound room's name: the Japanese releases write it inline, the
// localizations name a text entry.
func (p *Page) name(song sound.Song) string {
	if song.Name != "" {
		return song.Name
	}
	if song.TextID > 0 && song.TextID <= 0xFFFF {
		text, err := p.state.Session.Texts.Value(uint16(song.TextID))
		if err == nil && strings.TrimSpace(text.Plain) != "" {
			return text.Plain
		}
	}
	return locales.SongUnnamed()
}

func (p *Page) form(c *ui.Context, current *entry, songs []sound.Song) {
	song := songs[current.song]
	if current.loaded != current.song {
		current.loaded = current.song
		current.plan = nil
		current.priority = value{text: strconv.Itoa(song.Priority)}
		current.reverb = value{text: strconv.Itoa(song.Reverb)}
		current.group = value{text: fmt.Sprintf("0x%08X", song.VoiceGroup)}
	}
	editable := song.Err == nil && !song.Empty && !p.state.Busy
	name := p.name(song)
	ui.Column(c.Key("song-form")).Shrink(0).Gap(8).Children(func() {
		ui.Text(c, fmt.Sprintf("0x%08X", song.Header)).
			Font("monospace").
			SingleLine().
			TextColor(c.Theme().TextMuted)
		ui.Text(c, name).SingleLine().Tooltip(name)
		p.field(c, current, sound.Priority, &current.priority, editable)
		p.field(c, current, sound.Reverb, &current.reverb, editable)
		p.field(c, current, sound.VoiceGroup, &current.group, editable)
		if current.err != nil {
			ui.Text(c, components.ErrorText(current.err)).
				TextColor(c.Theme().Danger)
		}
		ui.Row(c).Wrap().Gap(8).Children(func() {
			ui.Button(c, locales.SongExportMidi()).
				Tooltip(locales.SongExportHint()).
				Disabled(p.state.Busy || p.Export == nil).
				OnClick(func() { p.export(song) })
			ui.Button(c, locales.SongPreview()).
				Disabled(p.state.Busy || current.invalid() ||
					!current.draft.Modified()).
				OnClick(func() { p.preview(current) })
			ui.Button(c, locales.SongImport()).
				Tooltip(locales.SongImportHint()).
				Disabled(p.state.Busy || p.ChooseSource == nil).
				OnClick(func() { p.chooseSource(current) })
			ui.Button(c, locales.SongDuplicate()).
				Tooltip(locales.SongDuplicateHint()).
				Disabled(p.state.Busy || song.Empty || song.Err != nil).
				OnClick(func() { p.duplicate(current, song) })
			ui.PrimaryButton(c, locales.SongApply()).
				Disabled(p.state.Busy || current.plan == nil ||
					!current.plan.Current(p.state.Session.Songs)).
				OnClick(func() {
					if plan := current.plan; plan != nil {
						p.apply(current, plan)
					}
				})
		})
		if p.source != nil {
			p.importForm(c, current)
		}
		if copied := copyReview(current.plan); copied != "" {
			ui.Text(c, copied).
				FontSize(components.FontCaption).
				SingleLine().
				Tooltip(copied)
		}
		for _, change := range changes(current.plan) {
			ui.Text(c, changeText(change)).
				FontSize(components.FontCaption).
				SingleLine().
				Tooltip(changeText(change))
		}
	})
}

// field renders one header field and turns typed text into a draft value. The
// draft is the authority: a value it refuses is shown as invalid rather than
// silently dropped.
func (p *Page) field(
	c *ui.Context,
	current *entry,
	field sound.Field,
	state *value,
	editable bool,
) {
	label := fieldTitle(field)
	input := ui.TextInput(c.Key(label), &state.text).
		Label(label).
		Disabled(!editable)
	if state.invalid {
		input.TextColor(c.Theme().Danger)
	}
	input.OnChange(func() {
		state.invalid = false
		parsed, err := parseField(field, state.text)
		if err != nil {
			state.invalid = true
		} else if err := current.draft.Set(current.song, field, parsed); err != nil {
			state.invalid = true
		}
		current.plan = nil
	})
}

// parseField reads a field the way it is documented: a decimal number for the
// one-byte fields, a cartridge address for the voice group.
func parseField(field sound.Field, text string) (int, error) {
	text = strings.TrimSpace(text)
	if field == sound.VoiceGroup {
		digits := strings.TrimPrefix(strings.TrimPrefix(text, "0x"), "0X")
		value, err := strconv.ParseUint(digits, 16, 32)
		return int(value), err
	}
	return strconv.Atoi(text)
}

// fieldTitle names a field with the range it accepts, so the limit is visible
// before a value is refused.
func fieldTitle(field sound.Field) string {
	switch field {
	case sound.Priority:
		return locales.SongPriorityField()
	case sound.Reverb:
		return locales.SongReverbField()
	default:
		return locales.SongVoiceGroupField()
	}
}

func changes(plan *sound.Plan) []sound.Change {
	if plan == nil {
		return nil
	}
	return plan.Changes()
}

func changeText(change sound.Change) string {
	return locales.SongChange(
		strconv.Itoa(change.ID),
		strconv.Itoa(change.Before.Priority),
		strconv.Itoa(change.Before.Reverb),
		fmt.Sprintf("0x%08X", change.Before.VoiceGroup),
		strconv.Itoa(change.After.Priority),
		strconv.Itoa(change.After.Reverb),
		fmt.Sprintf("0x%08X", change.After.VoiceGroup),
	)
}

// tracks lists what each declared track reaches: the walk is the only way to know a
// track's extent, so the list is read only and reports a stream that does not end.
func (p *Page) tracks(c *ui.Context, current *entry, songs []sound.Song) {
	song := songs[current.song]
	data := p.state.Session.Document.Snapshot().Data
	tracks := song.TrackList(data)
	ui.Column(c.Key("tracks")).Grow(1).MinHeight(0).Children(func() {
		columns := []ui.TableColumn{
			{Title: locales.SongTrackIndex(), Width: 60},
			{Title: locales.SongTrackNotes(), Width: 70},
			{Title: locales.SongTrackTicks(), Width: 70},
			{Title: locales.SongTrackBytes(), Width: 70},
			{Title: locales.SongTrackAddress()},
		}
		ui.Table(c.Key("track-rows"), &current.trackList, columns, len(tracks),
			func(row, column int) {
				track := tracks[row]
				switch column {
				case 0:
					ui.Textf(c, "%d", track.Index).FontFeatures("tnum")
				case 1:
					ui.Textf(c, "%d", track.Notes).FontFeatures("tnum")
				case 2:
					ui.Textf(c, "%d", track.Ticks).FontFeatures("tnum")
				case 3:
					ui.Textf(c, "%d", track.Length()).FontFeatures("tnum")
				case 4:
					address := fmt.Sprintf("0x%08X", track.Address)
					element := ui.Text(c, address).
						Font("monospace").
						SingleLine().
						Tooltip(address)
					if track.Err != nil {
						element.TextColor(c.Theme().Danger).
							Tooltip(locales.SongTrackUnreadable())
					}
				}
			}).Grow(1).MinHeight(0)
	})
}

// tones shows the voice group the selected song names. The type byte decides what
// the rest of the row means, so only the three parameter bytes are editable.
func (p *Page) tones(c *ui.Context, current *entry, songs []sound.Song) {
	group, err := current.draft.Group(current.song)
	if err != nil || group == nil {
		ui.Column(c.Key("tones")).Grow(1).Gap(8).Children(func() {
			ui.Text(c, locales.SongNoVoiceGroup()).
				TextColor(c.Theme().TextMuted)
			if err != nil {
				ui.Text(c, components.ErrorText(err)).
					FontSize(components.FontCaption).
					TextColor(c.Theme().Danger)
			}
		})
		return
	}
	if current.tone >= len(group.Tones) {
		current.tone = 0
	}
	ui.Column(c.Key("tones")).Grow(1).MinHeight(0).Gap(6).Children(func() {
		ui.Text(c, fmt.Sprintf("%s 0x%08X · %d",
			locales.SongVoiceGroup(), group.Address, len(group.Tones))).
			Font("monospace").
			FontSize(components.FontCaption).
			SingleLine()
		columns := []ui.TableColumn{
			{Title: "#", Width: 44},
			{Title: locales.SongToneType(), Width: 100},
			{Title: locales.SongToneKey(), Width: 60},
			{Title: locales.SongToneLength(), Width: 60},
			{Title: locales.SongTonePan(), Width: 60},
		}
		current.tones.Selected = &current.tone
		ui.Table(c.Key("tone-rows"), &current.tones, columns, len(group.Tones),
			func(row, column int) {
				tone := group.Tones[row]
				switch column {
				case 0:
					ui.Textf(c, "%d", tone.Index).FontFeatures("tnum")
				case 1:
					label := toneKindLabel(tone.Kind)
					element := ui.Text(c, label).SingleLine().Tooltip(label)
					if tone.Err != nil {
						element.TextColor(c.Theme().Danger)
					}
				case 2:
					ui.Textf(c, "%d", tone.Key).FontFeatures("tnum")
				case 3:
					ui.Textf(c, "%d", tone.Length).FontFeatures("tnum")
				case 4:
					ui.Textf(c, "%d", tone.Pan).FontFeatures("tnum")
				}
			}).Grow(1).MinHeight(0)
		p.toneForm(c, current, group)
	})
}

func (p *Page) toneForm(c *ui.Context, current *entry, group *sound.Group) {
	tone := group.Tones[current.tone]
	if current.toneLoaded != current.tone {
		current.toneLoaded = current.tone
		current.plan = nil
		current.key = value{text: strconv.Itoa(int(tone.Key))}
		current.length = value{text: strconv.Itoa(int(tone.Length))}
		current.pan = value{text: strconv.Itoa(int(tone.Pan))}
	}
	editable := tone.Err == nil && tone.Kind != sound.ToneUnknown &&
		!p.state.Busy
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		p.toneField(c, current, tone, sound.ToneKey, &current.key, editable)
		p.toneField(
			c,
			current,
			tone,
			sound.ToneLength,
			&current.length,
			editable,
		)
		p.toneField(c, current, tone, sound.TonePan, &current.pan, editable)
		ui.Button(c, locales.SongExportSample()).
			Tooltip(locales.SongExportSampleHint()).
			Disabled(p.state.Busy || p.ExportWave == nil ||
				tone.Kind != sound.ToneDirectSound &&
					tone.Kind != sound.ToneWave).
			OnClick(func() { p.exportSample(tone) })
	})
	if !editable {
		ui.Text(c, locales.SongToneReadOnly()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
	}
}

func (p *Page) toneField(
	c *ui.Context,
	current *entry,
	tone sound.Tone,
	field sound.ToneField,
	state *value,
	editable bool,
) {
	label := toneFieldTitle(field)
	input := ui.TextInput(c.Key(label), &state.text).
		Label(label).
		Width(96).
		Disabled(!editable)
	if state.invalid {
		input.TextColor(c.Theme().Danger)
	}
	input.OnChange(func() {
		state.invalid = false
		parsed, err := strconv.Atoi(strings.TrimSpace(state.text))
		if err != nil {
			state.invalid = true
			return
		}
		if err := current.draft.SetTone(
			current.song,
			tone.Index,
			field,
			parsed,
		); err != nil {
			state.invalid = true
		}
		current.plan = nil
	})
}

func toneFieldTitle(field sound.ToneField) string {
	switch field {
	case sound.ToneKey:
		return locales.SongToneKeyField()
	case sound.ToneLength:
		return locales.SongToneLengthField()
	default:
		return locales.SongTonePanField()
	}
}

// toneKindLabel names the type byte. An unclassified type keeps its number, since
// guessing a name would invite editing bytes we cannot describe.
func toneKindLabel(kind sound.ToneKind) string {
	switch kind {
	case sound.ToneDirectSound:
		return locales.SongToneDirectSound()
	case sound.ToneWave:
		return locales.SongToneWave()
	case sound.ToneSquare:
		return locales.SongToneSquare()
	case sound.ToneNoise:
		return locales.SongToneNoise()
	case sound.ToneKeysplit:
		return locales.SongToneKeysplit()
	case sound.ToneDrum:
		return locales.SongToneDrum()
	default:
		return locales.SongToneUnknown()
	}
}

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

// chooseSource asks for another image and remembers it; the import itself is a plan the
// operator applies like any other.
func (p *Page) chooseSource(current *entry) {
	if p.ChooseSource == nil || p.state.Busy {
		return
	}
	p.ChooseSource(func(source []byte, name string, err error) {
		if err != nil || len(source) == 0 {
			current.err = err
			p.state.Report("editor.operation", err)
			return
		}
		p.source, p.sourceName = source, name
		p.state.Report("editor.operation", nil)
	})
}

// importForm asks which song of the chosen image to copy.
func (p *Page) importForm(c *ui.Context, current *entry) {
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.SongImportSource(p.sourceName)).
			FontSize(components.FontCaption).
			SingleLine().
			Tooltip(p.sourceName)
		input := ui.TextInput(c.Key("song-import-id"), &current.importID.text).
			Label(locales.SongImportId()).
			Width(96).
			Disabled(p.state.Busy)
		if current.importID.invalid {
			input.TextColor(c.Theme().Danger)
		}
		ui.Button(c, locales.SongImportGo()).
			Disabled(p.state.Busy).
			OnClick(func() {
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
				p.state.Report("editor.operation", planErr)
			})
	})
}

// duplicate plans a copy of the selected song into the first reserved row.
func (p *Page) duplicate(current *entry, song sound.Song) {
	plan, _, err := p.state.Session.Songs.PlanDuplicate(current.draft, song.ID)
	current.plan = plan
	current.err = err
	p.state.Report("editor.operation", err)
}

// copyReview spells what a duplication plan allocates, so the operator sees the row it
// fills before any byte is written.
func copyReview(plan *sound.Plan) string {
	copied := plan.Copy()
	if copied == nil {
		return ""
	}
	return locales.SongDuplicateReview(
		strconv.Itoa(copied.Target),
		fmt.Sprintf("%08X", copied.Header),
		strconv.Itoa(len(copied.Tracks)),
		fmt.Sprintf("%08X", copied.VoiceGroup),
		strconv.Itoa(copied.VoiceGroupPtrs),
	)
}

// export renders the selected song and hands the bytes to the window. The render reads
// the current snapshot, so a draft with pending edits is not what lands in the file.
func (p *Page) export(song sound.Song) {
	if p.Export == nil || p.state.Busy {
		return
	}
	data := p.state.Session.Document.Snapshot().Data
	file, err := sound.ExportMIDI(data, song)
	if err != nil {
		p.state.Report("editor.operation", err)
		return
	}
	p.Export(fmt.Sprintf("song %03d.mid", song.ID), file)
}

// preview builds the plan the apply button commits, so a reader sees what changes
// before any byte is written.
func (p *Page) preview(current *entry) {
	current.plan, current.err = p.state.Session.Songs.Plan(current.draft)
	p.state.Report("editor.operation", current.err)
}

func (p *Page) apply(current *entry, plan *sound.Plan) {
	selected := current.song
	current.err = p.state.Edit(func() error {
		return p.state.Session.Songs.Apply(plan)
	})
	if current.err != nil {
		return
	}
	p.state.HistoryEpoch++
	p.state.Session.Refresh()
	p.entry = nil
	if fresh := p.draft(); fresh.draft != nil {
		fresh.song = min(selected, len(fresh.draft.Songs())-1)
	}
}
