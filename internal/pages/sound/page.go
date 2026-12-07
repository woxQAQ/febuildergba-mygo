// Package sound edits the native song table and its voice groups.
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
	// track is the selected command stream, command the selected command in it, and
	// commandLoaded records which command the fields were filled from.
	track         int
	command       int
	commandList   ui.ListState
	commandTrack  int
	commandLoaded int
	commandType   value
	operands      []value
	// detail switches the lower pane between the command streams and the tone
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
	// midiName is the file an import was previewed from, so the review can name it.
	midiName string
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
	if e.priority.invalid || e.reverb.invalid || e.group.invalid ||
		e.key.invalid || e.length.invalid || e.pan.invalid ||
		e.commandType.invalid {
		return true
	}
	for _, operand := range e.operands {
		if operand.invalid {
			return true
		}
	}
	return false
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
	// Audition hands a rendering to the window, which writes it to the cache and asks
	// the desktop to play it.
	Audition func(name string, content []byte)
	// Playback connects the built-in GBA m4a audio player to the window.
	Playback   Playback
	prevVolume float64
	// ExportWave hands a decoded sample to the same dialog.
	ExportWave func(name string, content []byte)
	// ChooseSample asks the window for a WAV file to import as a sample. The bytes
	// arrive on the UI thread.
	ChooseSample func(done func(file []byte, name string, err error))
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
	// ChooseMIDI asks the window for a Standard MIDI File to import as the selected
	// track, on the same hand-over as the other files.
	ChooseMIDI func(done func(file []byte, name string, err error))
	// source is the image the operator chose, kept until the page resets.
	source     []byte
	sourceName string
	// section is the table the page shows, and lists holds the draft of the three ID
	// lists beside the song table.
	section int
	lists   *listsEntry
}

func New(state *editor.State) *Page {
	return &Page{
		state:    state,
		openSong: -1,
	}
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
	p.stopPlayback()
	fresh := New(p.state)
	fresh.Export, fresh.ExportWave, fresh.ChooseSource = p.Export, p.ExportWave, p.ChooseSource
	fresh.ChooseSample, fresh.Audition = p.ChooseSample, p.Audition
	fresh.ChooseMIDI = p.ChooseMIDI
	fresh.Playback, fresh.prevVolume = p.Playback, p.prevVolume
	*p = *fresh
}

// NavState reports the active sound section, selected song and detail tab for
// workspace breadcrumbs and Back/Forward history.
func (p *Page) NavState() components.NavState {
	if p.section != sectionSongs {
		sec := p.section
		return components.NavState{
			Key: fmt.Sprintf("section/%d", sec),
			Crumbs: []components.NavCrumb{
				{
					Label: sectionLabel(sec),
				},
			},
			Restore: func() {
				p.section = sec
			},
		}
	}
	if p.entry == nil || p.entry.draft == nil {
		return components.NavState{
			Key: "songs",
			Restore: func() {
				p.section = sectionSongs
			},
		}
	}
	songs := p.entry.draft.Songs()
	if p.entry.song < 0 || p.entry.song >= len(songs) {
		return components.NavState{
			Key: "songs",
			Restore: func() {
				p.section = sectionSongs
			},
		}
	}
	song := songs[p.entry.song]
	songID := song.ID
	detail := p.entry.detail
	detailLabel := locales.SongDetailTracks()
	if detail != 0 {
		detailLabel = locales.SongDetailTones()
	}
	songLabel := fmt.Sprintf("#%03d · %s", song.ID, p.name(song))
	return components.NavState{
		Key: fmt.Sprintf("song/%d/%d", songID, detail),
		Crumbs: []components.NavCrumb{
			{
				Label: songLabel,
				OnClick: func() {
					if p.entry != nil {
						p.entry.detail = 0
					}
				},
			},
			{
				Label: detailLabel,
			},
		},
		Restore: func() {
			p.section = sectionSongs
			p.Open(songID)
			if fresh := p.draft(); fresh != nil {
				fresh.detail = detail
			}
		},
	}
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
		current = &entry{
			loaded:     -1,
			toneLoaded: -1,
		}
		current.draft, current.err = p.state.Session.Songs.NewDraft()
		p.entry = current
	}
	return current
}

func (p *Page) View(c *ui.Context) {
	ui.Column(c).Fill().MinHeight(0).Children(func() {
		sections := p.sections()
		labels := make([]string, 0, len(sections))
		for _, section := range sections {
			labels = append(labels, sectionLabel(section))
		}
		index := sectionsOf(sections, p.section)
		ui.Tabs(c.Key("sound-sections"), &index, labels...).Shrink(0)
		p.section = sections[index]
		ui.Column(c).Grow(1).MinHeight(0).Children(func() {
			if p.section == sectionSongs {
				p.songs(c)
				return
			}
			p.listsView(c, p.draft())
		})
	})
}

// sectionsOf is the tab the shown section sits at, and zero when the version dropped it.
func sectionsOf(sections []int, section int) int {
	for index, held := range sections {
		if held == section {
			return index
		}
	}
	return 0
}

// songs is the song table and its detail pane.
func (p *Page) songs(c *ui.Context) {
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
			p.state,
			components.SidebarWide,
			func() {
				p.index(c, current, songs)
			},
			func() {
				if p.picked >= 0 {
					p.detail(c, current, songs)
				} else {
					components.EmptyPane(c, locales.SongNoMatch())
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
		Padding(12).Gap(8).Children(func() {
		components.TextDraft(
			p.state,
			ui.SearchField(c.Key("song-search"), &p.query).
				Placeholder(locales.Search()).
				Label(locales.Search()).
				MinWidth(0).
				Shrink(0).
				Disabled(p.state.Busy),
		)
		ui.Checkbox(c.Key("song-empty"), &p.showEmpty, locales.SongShowEmpty()).
			Shrink(0).
			Disabled(p.state.Busy)
		if len(rows) == 0 {
			p.picked = -1
			ui.Text(c, locales.SongNoMatch()).TextColor(c.Theme().TextMuted)
			components.RecordCount(c, 0)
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
		p.rows.Header = func(row int) bool {
			return rows[row].group != ""
		}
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
		} else if first := firstSong(rows); first >= 0 {
			p.picked = first
			current.song = rows[first].song.ID
		}
		visibleSongs := 0
		for _, row := range rows {
			if row.group == "" {
				visibleSongs++
			}
		}
		components.RecordCount(c, visibleSongs)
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
			indexRow{
				group: group.title,
				count: len(group.rows),
			},
		)
		for _, song := range group.rows {
			rows = append(rows, indexRow{
				song: song,
			})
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
				indexRow{
					group: locales.SongGroupEmpty(),
					count: len(reserved),
				},
			)
			for _, song := range reserved {
				rows = append(rows, indexRow{
					song: song,
				})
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
		current.priority = value{
			text: strconv.Itoa(song.Priority),
		}
		current.reverb = value{
			text: strconv.Itoa(song.Reverb),
		}
		current.group = value{
			text: fmt.Sprintf("0x%08X", song.VoiceGroup),
		}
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
			p.playerBar(c, song, readable)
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
	components.PageHeader(c.Key("song-heading"), components.PageHeaderOptions{
		ID:    fmt.Sprintf("#%03d", song.ID),
		Title: name,
		Actions: func() {
			if readable {
				address := locales.SongHeaderAddress(
					fmt.Sprintf("0x%08X", song.Header),
				)
				ui.Text(c, address).
					FontSize(components.FontCaption).
					FontFeatures("tnum").
					TextColor(c.Theme().TextMuted).
					SingleLine().
					Tooltip(address)
			}
			ui.PopoverMenuButton(
				c.Key("song-actions"),
				locales.SongMoreActions(),
				func(menu *ui.Menu) {
					if menu.Item(locales.SongAudition()).
						Tooltip(locales.SongAuditionHint()).
						Disabled(p.state.Busy || !readable || p.Audition == nil).
						Chosen() {
						p.audition(song)
					}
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
					if menu.Item(locales.SongImportMidi()).
						Tooltip(locales.SongImportMidiHint()).
						Disabled(p.state.Busy || !readable || p.ChooseMIDI == nil).
						Chosen() {
						p.importMIDI(current)
					}
					if menu.Item(locales.SongDuplicate()).
						Tooltip(locales.SongDuplicateHint()).
						Disabled(p.state.Busy || !readable).
						Chosen() {
						p.duplicate(current, song)
					}
				},
			).
				Bind(&p.songActions).
				Shrink(0).
				Disabled(p.state.Busy)
		},
	})
}

func (p *Page) form(
	c *ui.Context,
	current *entry,
	song sound.Song,
	songs []sound.Song,
) {
	ui.Column(c.Key("song-form")).Shrink(0).Gap(5).Children(func() {
		components.FieldFlow(c.Key("song-fields")).Children(func() {
			p.field(c, current, sound.Priority, &current.priority, 132)
			p.field(c, current, sound.Reverb, &current.reverb, 132)
			p.field(c, current, sound.VoiceGroup, &current.group, 168)
		})
		if count := shareCount(songs, song); count > 1 {
			ui.Text(c, locales.SongShared(strconv.Itoa(count))).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
		}
	})
}

func (p *Page) discardSongs(current *entry) {
	song := current.song
	p.entry = nil
	p.openSong = song
	p.source, p.sourceName = nil, ""
}

func (p *Page) review(c *ui.Context, current *entry) {
	modified := current.draft.Modified()
	if !modified && current.plan == nil && p.source == nil &&
		current.err == nil {
		return
	}
	components.ReviewSurface(c.Key("song-review")).MinHeight(0).Children(func() {
		if p.source != nil {
			p.importForm(c, current)
		}
		if current.plan != nil && !current.plan.Current(p.state.Session.Songs) {
			components.NoticeBanner(
				c.Key("song-stale"),
				c.Theme().Danger,
				locales.DraftReviewStale(),
			)
		}
		if current.err != nil || current.plan != nil {
			ui.Scroll(c.Key("song-changes")).
				MinHeight(0).
				MaxHeight(96).
				Gap(4).
				Children(func() {
					if current.err != nil {
						ui.Text(c, components.ErrorText(current.err)).
							TextColor(c.Theme().Danger)
					}
					if copied := copyReview(current.plan); copied != "" {
						ui.Text(c, copied).FontSize(components.FontCaption)
					}
					if sampled := sampleReview(current.plan); sampled != "" {
						ui.Text(c, sampled).FontSize(components.FontCaption)
					}
					if scored := midiReview(current.plan); scored != "" {
						ui.Text(c, scored).FontSize(components.FontCaption)
					}
					if current.midiName != "" && current.plan != nil &&
						current.plan.MIDI() != nil {
						ui.Text(c, current.midiName).
							FontSize(components.FontCaption).
							TextColor(c.Theme().TextMuted)
					}
					for _, change := range changes(current.plan) {
						ui.Text(c, changeText(change)).
							FontSize(components.FontCaption)
					}
					for _, change := range trackChanges(current.plan) {
						ui.Text(c, trackReview(change)).
							FontSize(components.FontCaption)
					}
				})
		}
		if modified || current.plan != nil {
			ui.Row(c.Key("song-review-actions")).
				Wrap().
				Gap(8).
				AlignItems(ui.Center).
				Shrink(0).
				Children(func() {
					if current.plan != nil {
						stale := !current.plan.Current(p.state.Session.Songs)
						ui.PrimaryButton(c.Key("song-apply"), locales.SongApply()).
							Bind(&p.applyAction).
							Disabled(p.state.Busy || stale).
							OnClick(func() {
								if plan := current.plan; plan != nil {
									p.apply(current, plan)
								}
							})
						ui.Button(c.Key("song-continue"), locales.DraftReviewEdit()).
							Disabled(p.state.Busy || stale).
							OnClick(func() {
								current.plan = nil
							})
					} else if modified {
						ui.Button(c.Key("song-preview"), locales.SongPreview()).
							Disabled(p.state.Busy || current.invalid()).
							OnClick(func() {
								p.preview(current)
							})
					}
					ui.Button(c.Key("song-discard"), locales.SongDiscard()).
						Disabled(p.state.Busy).
						OnClick(func() {
							p.discardSongs(current)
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
		input := components.TextDraft(
			p.state,
			ui.TextInput(c, &state.text).
				Label(label).
				Disabled(p.state.Busy),
		)
		if field == sound.VoiceGroup {
			input.Font("monospace")
		} else {
			input.FontFeatures("tnum").TextAlign(ui.End)
		}
		if state.invalid {
			input.Error(locales.GameInvalidValue())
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

func trackChanges(plan *sound.Plan) []sound.TrackChange {
	if plan == nil {
		return nil
	}
	return plan.TrackChanges()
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
	if status := p.playbackStatus(); status.Active &&
		(status.IsTone || status.SongID == selected) {
		p.stopPlayback()
	}
	p.entry = nil
	if fresh := p.draft(); fresh.draft != nil {
		fresh.song = min(selected, len(fresh.draft.Songs())-1)
		fresh.detail = current.detail
		fresh.tone = current.tone
		fresh.track = current.track
		fresh.command = current.command
		p.songActions.Focus()
	}
}
