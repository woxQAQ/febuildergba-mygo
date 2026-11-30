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
	// importID is the song number to copy from the chosen image.
	importID value
	// shares counts how many songs name each voice group, which is what makes a shared
	// table visible instead of looking like a per-song field.
	shares map[int]int
}

// shareCount reports how many songs name the same voice group as song.
func (e *entry) shareCount(songs []sound.Song, song sound.Song) int {
	if song.Empty || song.Err != nil || song.VoiceGroup == 0 {
		return 0
	}
	if e.shares == nil {
		e.shares = make(map[int]int, len(songs))
		for _, other := range songs {
			// Only what plays shares a voice group; a reserved row points at the empty
			// header, and counting those would report a table nothing uses.
			if other.VoiceGroup == 0 || other.Empty || other.Err != nil {
				continue
			}
			e.shares[other.VoiceGroup]++
		}
	}
	return e.shares[song.VoiceGroup]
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
	// query filters the list, showEmpty reveals the reserved rows, and rows holds the
	// list's own selection and scroll.
	query     string
	showEmpty bool
	rows      ui.ListState
	// picked is the list's selection, a row of the filtered index rather than a song ID.
	picked int
	// names caches the resolved names for one document revision, so scrolling does not
	// resolve the sound room again for every row.
	names         map[int]string
	namesRevision uint64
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
			func() { p.index(c, current, songs) },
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

// indexRow is one line of the song index: a group heading, or a song.
type indexRow struct {
	group string
	song  sound.Song
}

// index is the song list. A table is the wrong shape for it: 36 percent of a retail table
// is reserved rows and over half of what plays has no name, so the index groups by name and
// hides what nothing plays. The tracks and tones below stay tables, because those are read
// across rows.
func (p *Page) index(c *ui.Context, current *entry, songs []sound.Song) {
	names := p.resolveNames(current)
	rows := p.buildRows(songs, names)
	ui.Column(c.Key("song-index")).Fill().MinHeight(0).Gap(6).Children(func() {
		ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.SearchField(c.Key("song-search"), &p.query).
				Placeholder(locales.Search()).
				Label(locales.Search()).
				Disabled(p.state.Busy)
			ui.Checkbox(
				c.Key("song-empty"),
				&p.showEmpty,
				locales.SongShowEmpty(),
			)
		})
		if len(rows) == 0 {
			ui.Text(c, locales.SongNoMatch()).TextColor(c.Theme().TextMuted)
			return
		}
		p.rows.Header = func(row int) bool { return rows[row].group != "" }
		p.picked = rowOf(rows, current.song)
		p.rows.Selected = &p.picked
		ui.List(c.Key("song-rows"), &p.rows, len(rows), func(row int) {
			entry := rows[row]
			if entry.group != "" {
				ui.Text(c, entry.group).FontSize(components.FontCaption).Bold()
				return
			}
			p.indexSong(c, entry.song, names)
		}).Grow(1).MinHeight(0)
		// A selection that is a heading, or that a filter hid, lands on the first song the
		// list does show rather than on a reserved row nothing plays.
		if entry := rowAt(rows, p.picked); entry != nil && entry.group == "" {
			current.song = entry.song.ID
			return
		}
		if first := firstSong(rows); first >= 0 {
			p.picked = first
			current.song = rows[first].song.ID
		}
	})
}

// indexSong renders one song line: its number, its name and how many parts it plays.
func (p *Page) indexSong(
	c *ui.Context,
	song sound.Song,
	names map[int]string,
) {
	name, ok := names[song.ID]
	if !ok {
		name = locales.SongUnnamed()
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		components.TableCellNumber(c, fmt.Sprintf("%03d", song.ID)).Width(40)
		element := components.TableCell(c, name)
		if song.Empty || song.Err != nil {
			element = components.TableCellMuted(c, name)
		}
		element.Grow(1)
		if song.Err == nil {
			parts := fmt.Sprintf("%d", song.Tracks)
			components.TableCellMuted(c, parts).Width(28)
		}
	})
}

// rows builds the index: one group per name state, with reserved rows only when asked for.
func (p *Page) buildRows(songs []sound.Song, names map[int]string) []indexRow {
	query := strings.ToLower(strings.TrimSpace(p.query))
	match := func(song sound.Song) bool {
		if query == "" {
			return true
		}
		if strings.Contains(strings.ToLower(names[song.ID]), query) {
			return true
		}
		return strings.EqualFold(fmt.Sprintf("%d", song.ID), query) ||
			strings.EqualFold(fmt.Sprintf("%03d", song.ID), query) ||
			strings.EqualFold(fmt.Sprintf("%02X", song.ID), query)
	}
	groups := []struct {
		title string
		keep  func(sound.Song, bool) bool
		rows  []sound.Song
	}{
		{locales.SongGroupNamed(), func(song sound.Song, named bool) bool {
			return !song.Empty && song.Err == nil && named
		}, nil},
		{locales.SongGroupUnnamed(), func(song sound.Song, named bool) bool {
			return !song.Empty && song.Err == nil && !named
		}, nil},
		{locales.SongGroupBroken(), func(song sound.Song, _ bool) bool {
			return song.Err != nil
		}, nil},
	}
	for _, song := range songs {
		if !match(song) {
			continue
		}
		_, named := names[song.ID]
		for index := range groups {
			if groups[index].keep(song, named) {
				groups[index].rows = append(groups[index].rows, song)
				break
			}
		}
	}
	rows := make([]indexRow, 0, len(songs)+len(groups))
	for _, group := range groups {
		if len(group.rows) == 0 {
			continue
		}
		rows = append(rows, indexRow{
			group: fmt.Sprintf("%s (%d)", group.title, len(group.rows)),
		})
		for _, song := range group.rows {
			rows = append(rows, indexRow{song: song})
		}
	}
	if p.showEmpty || query != "" {
		reserved := make([]sound.Song, 0, 64)
		for _, song := range songs {
			if song.Empty && match(song) {
				reserved = append(reserved, song)
			}
		}
		if len(reserved) > 0 {
			rows = append(rows, indexRow{
				group: fmt.Sprintf(
					"%s (%d)",
					locales.SongGroupEmpty(),
					len(reserved),
				),
			})
			for _, song := range reserved {
				rows = append(rows, indexRow{song: song})
			}
		}
	}
	return rows
}

// names resolves the sound room's names once per document revision. A retail table names
// a few dozen songs through the text table, and reading them every frame would be a text
// lookup per visible row.
func (p *Page) resolveNames(current *entry) map[int]string {
	revision := p.state.Session.Document.State().Revision
	if p.names != nil && p.namesRevision == revision {
		return p.names
	}
	names := make(map[int]string)
	for _, song := range current.draft.Songs() {
		if name := p.name(song); name != locales.SongUnnamed() {
			names[song.ID] = name
		}
	}
	p.names, p.namesRevision = names, revision
	return names
}

func rowOf(rows []indexRow, id int) int {
	for index, row := range rows {
		if row.group == "" && row.song.ID == id {
			return index
		}
	}
	return 0
}

// firstSong is the first row that holds a song rather than a group heading.
func firstSong(rows []indexRow) int {
	for index, row := range rows {
		if row.group == "" {
			return index
		}
	}
	return -1
}

func rowAt(rows []indexRow, index int) *indexRow {
	if index < 0 || index >= len(rows) {
		return nil
	}
	return &rows[index]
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
		if count := current.shareCount(songs, song); count > 1 {
			ui.Text(c, locales.SongShared(
				fmt.Sprintf("%08X", song.VoiceGroup),
				strconv.Itoa(count),
			)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
		}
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
					element := components.TableCell(
						c,
						fmt.Sprintf("0x%08X", track.Address),
					)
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
					element := components.TableCell(c, toneKindLabel(tone.Kind))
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
