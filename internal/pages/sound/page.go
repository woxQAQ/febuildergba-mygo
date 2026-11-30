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
	// toneAddress and toneLoaded identify which tone the inputs belong to.
	trackList   ui.ListState
	tone        int
	toneLoaded  int
	toneAddress int
	tones       ui.ListState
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
}

// shareCount includes the voice group addresses currently set in the draft.
func shareCount(songs []sound.Song, song sound.Song) int {
	if song.Empty || song.Err != nil || song.VoiceGroup == 0 {
		return 0
	}
	count := 0
	for _, other := range songs {
		if !other.Empty && other.Err == nil &&
			other.VoiceGroup == song.VoiceGroup {
			count++
		}
	}
	return count
}

func (e *entry) invalid() bool {
	return e.priority.invalid || e.reverb.invalid || e.group.invalid ||
		e.key.invalid || e.length.invalid || e.pan.invalid
}

type Page struct {
	state *editor.State
	entry *entry
	// split holds the navigation width the operator dragged to.
	split       components.Sidebar
	songActions ui.Handle
	applyAction ui.Handle
	importSong  ui.Handle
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

// Reset forgets the reading on screen, keeping the window's file actions.
func (p *Page) Reset() {
	fresh := New(p.state)
	fresh.Export, fresh.ExportWave, fresh.ChooseSource = p.Export, p.ExportWave, p.ChooseSource
	*p = *fresh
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
	ui.Column(c).Fill().MinHeight(0).Children(func() {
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
		p.split.Render(
			c,
			330,
			func() { p.index(c, current, songs) },
			func() {
				if p.picked >= 0 {
					p.detail(c, current, songs)
				}
			},
		)
	})
}

// indexRow is one line of the song index: a group heading, or a song.
type indexRow struct {
	group string
	count int
	song  sound.Song
}

const (
	songIDWidth     = 38
	songTracksWidth = 44
)

// The group headings keep named songs and reserved rows easy to find in a long table.
func (p *Page) index(c *ui.Context, current *entry, songs []sound.Song) {
	names := p.resolveNames(current)
	rows := p.buildRows(songs, names)
	showTracks := p.split.Width() >= 220
	ui.Column(c.Key("song-index")).Fill().MinWidth(0).MinHeight(0).
		Padding(12).Gap(6).Children(func() {
		ui.SearchField(c.Key("song-search"), &p.query).
			Placeholder(locales.Search()).
			Label(locales.Search()).
			MinWidth(0).
			Shrink(0).
			Disabled(p.state.Busy)
		ui.Checkbox(c.Key("song-empty"), &p.showEmpty, locales.SongShowEmpty()).
			Shrink(0).
			Disabled(p.state.Busy)
		if len(rows) == 0 {
			p.picked = -1
			ui.Text(c, locales.SongNoMatch()).TextColor(c.Theme().TextMuted)
			return
		}
		ui.Row(c.Key("song-columns")).Padding(4, 10).Gap(8).Shrink(0).
			BorderWidth(0, 0, 1, 0).
			BorderColor(c.Theme().Border).Children(func() {
			ui.Text(c, locales.SongId()).FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted).Width(songIDWidth).Shrink(0)
			ui.Text(c, locales.SongName()).FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted).SingleLine().MinWidth(0).Grow(1)
			if showTracks {
				ui.Text(c, locales.SongTracks()).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted).
					TextAlign(ui.End).
					Width(songTracksWidth).
					Shrink(0)
			}
		})
		p.rows.Header = func(row int) bool { return rows[row].group != "" }
		p.picked = rowOf(rows, current.song)
		p.rows.Selected = &p.picked
		ui.List(c.Key("song-rows"), &p.rows, len(rows)).Grow(1).MinHeight(0).
			ItemKey(func(index int) any {
				row := rows[index]
				if row.group != "" {
					return row.group
				}
				return row.song.ID
			}).Rows(func(row ui.ListRow) {
			item := rows[row.Index]
			if item.group != "" {
				ui.Text(c, fmt.Sprintf("%s (%d)", item.group, item.count)).
					Padding(4, 10, 2, 10).FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted).Bold().SingleLine()
				return
			}
			p.indexSong(c, item.song, names, showTracks, row.Selected())
		})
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
	showTracks, selected bool,
) {
	name, ok := names[song.ID]
	if !ok {
		name = locales.SongUnnamed()
	}
	ui.Row(c).Padding(2, 10).Gap(8).AlignItems(ui.Center).Children(func() {
		components.TableCellNumber(c, fmt.Sprintf("%03d", song.ID)).
			Width(songIDWidth).Shrink(0)
		nameCell := components.TableCell(c, name).Grow(1).MinWidth(0)
		if !selected && (song.Empty || song.Err != nil) {
			nameCell.TextColor(c.Theme().TextMuted)
		}
		if showTracks {
			parts := "—"
			if song.Err == nil && !song.Empty {
				parts = strconv.Itoa(song.Tracks)
			}
			components.TableCellNumber(c, parts).
				Width(songTracksWidth).Shrink(0).TextAlign(ui.End)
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
		rows = append(
			rows,
			indexRow{group: group.title, count: len(group.rows)},
		)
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
			rows = append(
				rows,
				indexRow{group: locales.SongGroupEmpty(), count: len(reserved)},
			)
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

func (p *Page) detail(c *ui.Context, current *entry, songs []sound.Song) {
	song := songs[current.song]
	if current.loaded != current.song {
		current.loaded = current.song
		current.plan = nil
		current.priority = value{text: strconv.Itoa(song.Priority)}
		current.reverb = value{text: strconv.Itoa(song.Reverb)}
		current.group = value{text: fmt.Sprintf("0x%08X", song.VoiceGroup)}
	}
	readable := song.Err == nil && !song.Empty
	pane := ui.Column
	// At high zoom, scroll the inspector so the table and form each keep room.
	if _, height := c.Size(); height < 500 {
		pane = ui.Scroll
	}
	pane(c.Key("song-detail")).Fill().MinWidth(0).MinHeight(0).
		Padding(12, 16).Gap(8).Children(func() {
		p.heading(c, current, song, readable)
		if readable {
			p.form(c, current, song, songs)
			ui.Tabs(c.Key("song-detail-tabs"), &current.detail,
				locales.SongDetailTracks(), locales.SongDetailTones()).Shrink(0)
			if current.detail == 0 {
				p.tracks(c, current, song)
			} else {
				p.tones(c, current)
			}
		} else {
			ui.Column(c.Key("song-read-only")).
				Grow(1).
				MinHeight(0).
				Children(func() {
					if song.Err != nil {
						ui.Text(c, locales.SongUnreadable()).
							TextColor(c.Theme().Danger).
							Tooltip(components.ErrorText(song.Err))
					} else {
						ui.Text(c, locales.SongReserved()).
							TextColor(c.Theme().TextMuted)
					}
				})
		}
		p.review(c, current)
	})
}

func (p *Page) heading(
	c *ui.Context,
	current *entry,
	song sound.Song,
	readable bool,
) {
	name := p.name(song)
	ui.Row(c.Key("song-heading")).
		AlignItems(ui.Start).
		Gap(12).
		Shrink(0).
		Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, name).FontSize(components.FontSectionTitle).Bold().
					SingleLine().Tooltip(name)
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Textf(c, "#%03d", song.ID).
						FontSize(components.FontCaption).
						FontFeatures("tnum").
						TextColor(c.Theme().TextMuted).
						Shrink(0)
					if readable {
						address := locales.SongHeaderAddress(
							fmt.Sprintf("0x%08X", song.Header),
						)
						ui.Text(c, address).
							FontSize(components.FontCaption).
							FontFeatures("tnum").
							TextColor(c.Theme().TextMuted).
							SingleLine().
							MinWidth(0).
							Tooltip(address)
					}
				})
			})
			ui.PopoverMenuButton(c.Key("song-actions"), locales.SongActions(), func(menu *ui.Menu) {
				if menu.Item(locales.SongExportMidi()).
					Tooltip(locales.SongExportHint()).
					Disabled(p.state.Busy || !readable || p.Export == nil).
					Chosen() {
					p.export(song)
				}
				if menu.Item(locales.SongImport()).
					Tooltip(locales.SongImportHint()).
					Disabled(p.state.Busy || p.ChooseSource == nil).
					Chosen() {
					p.chooseSource(current)
				}
				if menu.Item(locales.SongDuplicate()).
					Tooltip(locales.SongDuplicateHint()).
					Disabled(p.state.Busy || !readable).
					Chosen() {
					p.duplicate(current, song)
				}
			}).
				Bind(&p.songActions).
				Shrink(0).
				Disabled(p.state.Busy)
		})
}

func (p *Page) form(
	c *ui.Context,
	current *entry,
	song sound.Song,
	songs []sound.Song,
) {
	ui.Column(c.Key("song-form")).Shrink(0).Gap(5).Children(func() {
		ui.Row(c).Wrap().Gap(8).Children(func() {
			p.field(c, current, sound.Priority, &current.priority, 100)
			p.field(c, current, sound.Reverb, &current.reverb, 100)
			p.field(c, current, sound.VoiceGroup, &current.group, 128)
		})
		if count := shareCount(songs, song); count > 1 {
			ui.Text(c, locales.SongShared(strconv.Itoa(count))).
				FontSize(components.FontCaption)
		}
	})
}

func (p *Page) review(c *ui.Context, current *entry) {
	modified := current.draft.Modified()
	if !modified && current.plan == nil && p.source == nil &&
		current.err == nil {
		return
	}
	ui.Column(c.Key("song-review")).MinHeight(0).Gap(6).Padding(8, 0, 0, 0).
		BorderWidth(1, 0, 0, 0).BorderColor(c.Theme().Border).Children(func() {
		if p.source != nil {
			p.importForm(c, current)
		}
		if current.err != nil || current.plan != nil {
			ui.Scroll(c.Key("song-changes")).
				MinHeight(0).
				MaxHeight(90).
				Gap(4).
				Children(func() {
					if current.err != nil {
						ui.Text(c, components.ErrorText(current.err)).
							TextColor(c.Theme().Danger)
					}
					if copied := copyReview(current.plan); copied != "" {
						ui.Text(c, copied).FontSize(components.FontCaption)
					}
					for _, change := range changes(current.plan) {
						ui.Text(c, changeText(change)).
							FontSize(components.FontCaption)
					}
				})
		}
		if modified || current.plan != nil {
			ui.Row(c.Key("song-review-actions")).
				Wrap().
				Gap(8).
				Justify(ui.End).
				Shrink(0).
				Children(func() {
					if modified {
						ui.Button(c.Key("song-preview"), locales.SongPreview()).
							Disabled(p.state.Busy || current.invalid()).
							OnClick(func() { p.preview(current) })
					}
					ui.PrimaryButton(c.Key("song-apply"), locales.SongApply()).
						Bind(&p.applyAction).
						Disabled(p.state.Busy || current.plan == nil ||
							!current.plan.Current(p.state.Session.Songs)).
						OnClick(func() {
							if plan := current.plan; plan != nil {
								p.apply(current, plan)
							}
						})
				})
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
	width float32,
) {
	label := fieldTitle(field)
	ui.Column(c.Key(field)).Width(width).Gap(3).Children(func() {
		ui.Text(c, label).
			FontSize(components.FontCaption).
			SingleLine().
			Tooltip(label)
		input := ui.TextInput(c, &state.text).
			Label(label).
			Disabled(p.state.Busy)
		if field == sound.VoiceGroup {
			input.Font("monospace")
		} else {
			input.FontFeatures("tnum").TextAlign(ui.End)
		}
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
func (p *Page) tracks(c *ui.Context, current *entry, song sound.Song) {
	data := p.state.Session.Document.Snapshot().Data
	tracks := song.TrackList(data)
	columns := []ui.TableColumn{
		{
			ID:    "track",
			Title: locales.SongTrackIndex(),
			Width: 58,
			Align: ui.End,
		},
		{
			ID:    "notes",
			Title: locales.SongTrackNotes(),
			Width: 64,
			Align: ui.End,
		},
		{
			ID:    "ticks",
			Title: locales.SongTrackTicks(),
			Width: 72,
			Align: ui.End,
		},
		{
			ID:    "bytes",
			Title: locales.SongTrackBytes(),
			Width: 68,
			Align: ui.End,
		},
		{ID: "address", Title: locales.SongTrackAddress(), MinWidth: 102},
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
				).Font("monospace")
				if track.Err != nil {
					element.TextColor(c.Theme().Danger).
						Tooltip(locales.SongTrackUnreadable())
				}
			}
		}).Grow(1).Height(0).MinHeight(96)
}

// tones shows the voice group the selected song names. The type byte decides what
// the rest of the row means, so only the three parameter bytes are editable.
func (p *Page) tones(c *ui.Context, current *entry) {
	group, err := current.draft.Group(current.song)
	if err != nil || group == nil || len(group.Tones) == 0 {
		ui.Column(c.Key("tones")).Grow(1).MinHeight(0).Gap(8).Children(func() {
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
	columns := []ui.TableColumn{
		{ID: "tone", Title: "#", Width: 44, Align: ui.End},
		{ID: "type", Title: locales.SongToneType(), Width: 130},
		{ID: "key", Title: locales.SongToneKey(), Width: 60, Align: ui.End},
		{
			ID:    "length",
			Title: locales.SongToneLength(),
			Width: 60,
			Align: ui.End,
		},
		{ID: "pan", Title: locales.SongTonePan(), Width: 60, Align: ui.End},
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
		}).Grow(1).Height(0).MinHeight(96)
	p.toneForm(c, current, group)
}

func (p *Page) toneForm(c *ui.Context, current *entry, group *sound.Group) {
	tone := group.Tones[current.tone]
	if current.toneAddress != group.Address ||
		current.toneLoaded != current.tone {
		current.toneAddress = group.Address
		current.toneLoaded = current.tone
		current.key = value{text: strconv.Itoa(int(tone.Key))}
		current.length = value{text: strconv.Itoa(int(tone.Length))}
		current.pan = value{text: strconv.Itoa(int(tone.Pan))}
	}
	editable := tone.Err == nil && tone.Kind != sound.ToneUnknown
	ui.Row(c.Key("tone-form")).
		Wrap().
		Gap(8).
		AlignItems(ui.End).
		Shrink(0).
		Children(func() {
			if editable {
				p.toneField(c, current, tone, sound.ToneKey, &current.key)
				p.toneField(c, current, tone, sound.ToneLength, &current.length)
				p.toneField(c, current, tone, sound.TonePan, &current.pan)
			}
			if tone.Err == nil &&
				(tone.Kind == sound.ToneDirectSound || tone.Kind == sound.ToneWave) {
				ui.Button(c, locales.SongExportSample()).Shrink(0).
					Tooltip(locales.SongExportSampleHint()).
					Disabled(p.state.Busy || p.ExportWave == nil).
					OnClick(func() { p.exportSample(tone) })
			}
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
) {
	label := toneFieldTitle(field)
	ui.Column(c.Key(field)).Width(100).Gap(3).Children(func() {
		ui.Text(c, label).
			FontSize(components.FontCaption).
			SingleLine().
			Tooltip(label)
		input := ui.TextInput(c, &state.text).Label(label).
			FontFeatures("tnum").TextAlign(ui.End).Disabled(p.state.Busy)
		if state.invalid {
			input.TextColor(c.Theme().Danger)
		}
		input.OnChange(func() {
			current.plan = nil
			state.invalid = false
			parsed, err := strconv.Atoi(strings.TrimSpace(state.text))
			if err != nil ||
				current.draft.SetTone(
					current.song,
					tone.Index,
					field,
					parsed,
				) != nil {
				state.invalid = true
			}
		})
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
func (p *Page) importForm(c *ui.Context, current *entry) {
	ui.Column(c.Key("song-import")).Gap(4).Shrink(0).Children(func() {
		source := locales.SongImportSource(p.sourceName)
		ui.Text(c, source).
			FontSize(components.FontCaption).
			SingleLine().
			Tooltip(source)
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.End).Children(func() {
			label := locales.SongImportId()
			ui.Column(c.Key("song-import-field")).
				Width(100).
				Gap(3).
				Children(func() {
					ui.Text(c, label).FontSize(components.FontCaption)
					input := ui.TextInput(c, &current.importID.text).
						Bind(&p.importSong).
						Label(label).
						FontFeatures("tnum").
						TextAlign(ui.End).
						Disabled(p.state.Busy)
					if current.importID.invalid {
						input.TextColor(c.Theme().Danger)
					}
				})
			ui.Button(c.Key("song-import-preview"), locales.SongImportGo()).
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
					if planErr == nil {
						p.source, p.sourceName = nil, ""
						current.importID = value{}
						p.applyAction.Focus()
					}
					p.state.Report("editor.operation", planErr)
				})
			ui.Button(c.Key("song-import-cancel"), locales.Cancel()).
				Disabled(p.state.Busy).
				OnClick(func() {
					p.source, p.sourceName = nil, ""
					current.importID = value{}
					p.songActions.Focus()
				})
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
	if current.plan != nil {
		p.applyAction.Focus()
	}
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
		fresh.detail = current.detail
		fresh.tone = current.tone
		p.songActions.Focus()
	}
}
