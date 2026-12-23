// Package sound edits the native song table and its voice groups.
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
	trackList   binding.Cursor
	tone        int
	toneLoaded  int
	toneAddress int
	tones       binding.Cursor
	// track is the selected command stream, command the selected command in it, and
	// commandLoaded records which command the fields were filled from.
	track         int
	command       int
	commandList   binding.Cursor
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
	songActions ui.Element
	applyAction ui.Element
	importSong  ui.Element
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
	// query filters the list, showEmpty reveals the reserved rows, and the tree
	// keeps collapsible group expansion and scroll position across rebuilds.
	query        string
	showEmpty    bool
	treeExpanded *ui.Set[any]
	treeScroll   *ui.ScrollState
	// picked is the selected song ID when visible, or -1 when nothing matches.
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

func (p *Page) View() {
	ui.Column().
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).
		Children(func() {
			sections := p.sections()
			labels := make([]string, 0, len(sections))
			for _, section := range sections {
				labels = append(labels, sectionLabel(section))
			}
			index := sectionsOf(sections, p.section)
			binding.Tabs(&index, labels...).
				Key("sound-sections").
				Style(style.NoShrink(true)).
				OnChange(func() { p.section = sections[index] })
			p.section = sections[index]
			ui.Column().
				Style(style.Grow(1), style.MinHeight(0)).
				Children(func() {
					if p.section == sectionSongs {
						p.songs()
						return
					}
					p.listsView(p.draft())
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
func (p *Page) songs() {
	ui.Column().
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).
		Children(func() {
			current := p.draft()
			if current.draft == nil {
				ui.Text(components.ErrorText(current.err)).
					Style(style.Padding(10, 12), style.TextColor(style.Palette.Danger))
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
				p.state,
				components.SidebarWide,
				func() {
					p.index(current, songs)
				},
				func() {
					if p.picked >= 0 {
						p.detail(current, songs)
					} else {
						components.EmptyPane(locales.SongNoMatch())
					}
				},
			)
		})
}

// songTreeNode represents either a collapsible group root or a song leaf.
type songTreeNode struct {
	key      any
	group    string
	children []songTreeNode
	song     sound.Song
}

const (
	songIDWidth     = 38
	songTracksWidth = 44
)

// index renders the song table grouped into a collapsible native ui.Tree.
func (p *Page) index(current *entry, songs []sound.Song) {
	names := p.resolveNames(current)
	roots, visibleSongs := p.buildTree(songs, names)
	showTracks := p.split.Width() >= 220
	if p.treeExpanded == nil {
		p.treeExpanded = ui.NewSet[any]()
		for _, root := range roots {
			p.treeExpanded.Add(root.key)
		}
	}
	if strings.TrimSpace(p.query) != "" {
		for _, root := range roots {
			p.treeExpanded.Add(root.key)
		}
	}
	ui.Column().
		Key("song-index").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0), style.Padding(12), style.Gap(8)).
		Children(func() {
			components.TextDraft(
				p.state,
				binding.Text(&p.query, ui.SearchField).
					Placeholder(locales.Search()).Key("song-search").
					Label(locales.Search()).
					Style(style.MinWidth(0), style.NoShrink(true)).
					Disabled(p.state.Busy),
			)
			binding.Checkbox(&p.showEmpty, locales.SongShowEmpty()).
				Key("song-empty").
				Style(style.NoShrink(true)).
				Disabled(p.state.Busy)
			if visibleSongs == 0 {
				p.picked = -1
				ui.Text(locales.SongNoMatch()).
					Style(style.TextColor(style.Palette.TextMuted))
				components.RecordCount(0)
				return
			}
			// Keep selection on a visible song; fall back to the first visible
			// song when filters hide the previous one.
			if !treeHasSong(roots, current.song) {
				if first, ok := firstTreeSong(roots); ok {
					current.song = first
				}
			}
			p.picked = current.song
			selected := ui.NewSignal[any](current.song)
			ui.Row().
				Key("song-columns").
				Style(style.Padding(4, 10), style.Gap(8), style.NoShrink(true), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).
				Children(func() {
					ui.Text(locales.SongId()).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.Width(songIDWidth), style.NoShrink(true))
					ui.Text(locales.SongName()).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.MinWidth(0), style.Grow(1))
					if showTracks {
						ui.Text(locales.SongTracks()).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.End), style.Width(songTracksWidth), style.NoShrink(true))
					}
				})
			tree := ui.Tree(
				roots,
				func(node songTreeNode) any { return node.key },
				func(node songTreeNode) []songTreeNode { return node.children },
				func(node songTreeNode, row ui.TreeRow) {
					if node.group != "" {
						ui.Row().
							Style(style.Grow(1), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).
							Children(func() {
								ui.Text(node.group).
									Style(style.FontSize(components.FontCaption), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
								ui.Badge(strconv.Itoa(len(node.children)))
							})
						return
					}
					p.indexSong(
						node.song,
						names,
						showTracks,
						ui.Untrack(row.Selected),
					)
				},
			).
				Expanded(p.treeExpanded).
				Select(selected).
				Indent(12).
				RowLabel(func(node songTreeNode) string {
					if node.group != "" {
						return node.group
					}
					return fmt.Sprintf("%03d %s", node.song.ID, names[node.song.ID])
				}).
				Label(sectionLabel(sectionSongs))
			tree.TrackScroll(binding.Scroll(&p.treeScroll)).
				Key("song-rows").
				Style(style.Grow(1), style.MinHeight(0)).
				OnChange(func() {
					if id, ok := selected.Peek().(int); ok {
						current.song = id
						p.picked = id
						binding.Changed()
					}
				})
			components.RecordCount(visibleSongs)
		})
}

// indexSong renders one song line: its number, its name and how many parts it plays.
func (p *Page) indexSong(
	song sound.Song,
	names map[int]string,
	showTracks, selected bool,
) {
	name, ok := names[song.ID]
	if !ok {
		name = locales.SongUnnamed()
	}
	ui.Row().
		Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).
		Children(func() {
			components.TableCellNumber(fmt.Sprintf("%03d", song.ID)).
				Style(style.Width(songIDWidth)).
				Style(style.NoShrink(true))
			nameCell := components.TableCell(name).
				Style(style.Grow(1)).
				Style(style.MinWidth(0))
			if !selected && (song.Empty || song.Err != nil) {
				nameCell.Style(style.TextColor(style.Palette.TextMuted))
			}
			if showTracks {
				parts := "—"
				if song.Err == nil && !song.Empty {
					parts = strconv.Itoa(song.Tracks)
				}
				components.TableCellNumber(parts).
					Style(style.Width(songTracksWidth)).
					Style(style.NoShrink(true)).
					Style(style.TextAlign(style.End))
			}
		})
}

// buildTree groups visible songs into collapsible roots for the song tree.
func (p *Page) buildTree(songs []sound.Song, names map[int]string) ([]songTreeNode, int) {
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
		key   string
		title string
		keep  func(sound.Song, bool) bool
		rows  []sound.Song
	}{
		{"group:named", locales.SongGroupNamed(), func(song sound.Song, named bool) bool {
			return !song.Empty && song.Err == nil && named
		}, nil},
		{"group:unnamed", locales.SongGroupUnnamed(), func(song sound.Song, named bool) bool {
			return !song.Empty && song.Err == nil && !named
		}, nil},
		{"group:broken", locales.SongGroupBroken(), func(song sound.Song, _ bool) bool {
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
	roots := make([]songTreeNode, 0, len(groups)+1)
	total := 0
	for _, group := range groups {
		if len(group.rows) == 0 {
			continue
		}
		kids := make([]songTreeNode, len(group.rows))
		for i, song := range group.rows {
			kids[i] = songTreeNode{key: song.ID, song: song}
		}
		total += len(kids)
		roots = append(roots, songTreeNode{
			key:      group.key,
			group:    group.title,
			children: kids,
		})
	}
	if p.showEmpty || query != "" {
		reserved := make([]sound.Song, 0, 64)
		for _, song := range songs {
			if song.Empty && match(song) {
				reserved = append(reserved, song)
			}
		}
		if len(reserved) > 0 {
			kids := make([]songTreeNode, len(reserved))
			for i, song := range reserved {
				kids[i] = songTreeNode{key: song.ID, song: song}
			}
			total += len(kids)
			roots = append(roots, songTreeNode{
				key:      "group:empty",
				group:    locales.SongGroupEmpty(),
				children: kids,
			})
		}
	}
	return roots, total
}

func treeHasSong(roots []songTreeNode, id int) bool {
	for _, root := range roots {
		for _, child := range root.children {
			if child.song.ID == id {
				return true
			}
		}
	}
	return false
}

func firstTreeSong(roots []songTreeNode) (int, bool) {
	for _, root := range roots {
		if len(root.children) > 0 {
			return root.children[0].song.ID, true
		}
	}
	return -1, false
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

func (p *Page) detail(current *entry, songs []sound.Song) {
	c := ui.Current()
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
	if height := c.Size().Peek().Height; height < 500 {
		pane = ui.ScrollView
	}
	pane().Style(style.Width(style.Fill), style.Height(style.Fill)).
		Style(style.MinWidth(0)).
		Style(style.MinHeight(0)).
		Style(style.Padding(12, 16)).
		Style(style.Gap(8)).
		Children(func() {
			p.heading(current, song, readable)
			if readable {
				p.playerBar(song, readable)
				p.form(current, song, songs)
				binding.Tabs(&current.detail, locales.SongDetailTracks(), locales.SongDetailTones()).
					Key("song-detail-tabs").
					Style(style.NoShrink(true))
				if current.detail == 0 {
					p.tracks(current, song)
				} else {
					p.tones(current)
				}
			} else {
				ui.Column().Key("song-read-only").
					Style(style.Grow(1), style.MinHeight(0)).
					Children(func() {
						if song.Err != nil {
							ui.Text(locales.SongUnreadable()).
								Style(style.TextColor(style.Palette.Danger)).
								Tooltip(components.ErrorText(song.Err))
						} else {
							ui.Text(locales.SongReserved()).
								Style(style.TextColor(style.Palette.TextMuted))
						}
					})
			}
			p.review(current)
		})
}

func (p *Page) heading(
	current *entry,
	song sound.Song,
	readable bool,
) {
	name := p.name(song)
	components.PageHeader(components.PageHeaderOptions{
		ID:    fmt.Sprintf("#%03d", song.ID),
		Title: name,
		Actions: func() {
			if readable {
				address := locales.SongHeaderAddress(
					fmt.Sprintf("0x%08X", song.Header),
				)
				ui.Text(address).
					Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).
					Tooltip(address)
			}
			ui.PopoverMenuButton(
				locales.SongMoreActions(),
				func(menu *ui.Menu) {
					menu.Item(locales.SongAudition()).
						Tooltip(locales.SongAuditionHint()).
						Disabled(p.state.Busy || !readable || p.Audition == nil).
						OnClick(binding.Action(func() {
							p.audition(song)
						}))
					menu.Item(locales.SongExportMidi()).
						Tooltip(locales.SongExportHint()).
						Disabled(p.state.Busy || !readable || p.Export == nil).
						OnClick(binding.Action(func() {
							p.export(song)
						}))
					menu.Item(locales.SongImport()).
						Tooltip(locales.SongImportHint()).
						Disabled(p.state.Busy || p.ChooseSource == nil).
						OnClick(binding.Action(func() {
							p.chooseSource(current)
						}))
					menu.Item(locales.SongImportMidi()).
						Tooltip(locales.SongImportMidiHint()).
						Disabled(p.state.Busy || !readable || p.ChooseMIDI == nil).
						OnClick(binding.Action(func() {
							p.importMIDI(current)
						}))
					menu.Item(locales.SongDuplicate()).
						Tooltip(locales.SongDuplicateHint()).
						Disabled(p.state.Busy || !readable).
						OnClick(binding.Action(func() {
							p.duplicate(current, song)
						}))
				},
			).Key("song-actions").
				Ref(&p.songActions).
				Style(style.NoShrink(true)).
				Disabled(p.state.Busy)
		},
	})
}

func (p *Page) form(
	current *entry,
	song sound.Song,
	songs []sound.Song,
) {
	ui.Column().
		Key("song-form").
		Style(style.NoShrink(true), style.Gap(5)).
		Children(func() {
			components.FieldFlow().Children(func() {
				p.field(current, sound.Priority, &current.priority, 132)
				p.field(current, sound.Reverb, &current.reverb, 132)
				p.field(current, sound.VoiceGroup, &current.group, 168)
			})
			if count := shareCount(songs, song); count > 1 {
				ui.Text(locales.SongShared(strconv.Itoa(count))).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
		})
}

func (p *Page) discardSongs(current *entry) {
	song := current.song
	p.entry = nil
	p.openSong = song
	p.source, p.sourceName = nil, ""
}

func (p *Page) review(current *entry) {
	modified := current.draft.Modified()
	if !modified && current.plan == nil && p.source == nil &&
		current.err == nil {
		return
	}
	components.ReviewSurface().Style(style.MinHeight(0)).Children(func() {
		if p.source != nil {
			p.importForm(current)
		}
		if current.plan != nil && !current.plan.Current(p.state.Session.Songs) {
			components.NoticeBanner(
				style.Palette.Danger,
				locales.DraftReviewStale(),
			)
		}
		if current.err != nil || current.plan != nil {
			binding.ScrollView("song-changes").
				Style(style.MinHeight(0), style.MaxHeight(96), style.Gap(4)).
				Children(func() {
					if current.err != nil {
						ui.Text(components.ErrorText(current.err)).
							Style(style.TextColor(style.Palette.Danger))
					}
					if copied := copyReview(current.plan); copied != "" {
						ui.Text(copied).
							Style(style.FontSize(components.FontCaption))
					}
					if sampled := sampleReview(current.plan); sampled != "" {
						ui.Text(sampled).
							Style(style.FontSize(components.FontCaption))
					}
					if scored := midiReview(current.plan); scored != "" {
						ui.Text(scored).
							Style(style.FontSize(components.FontCaption))
					}
					if current.midiName != "" && current.plan != nil &&
						current.plan.MIDI() != nil {
						ui.Text(current.midiName).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
					}
					for _, change := range changes(current.plan) {
						ui.Text(changeText(change)).
							Style(style.FontSize(components.FontCaption))
					}
					for _, change := range trackChanges(current.plan) {
						ui.Text(trackReview(change)).
							Style(style.FontSize(components.FontCaption))
					}
				})
		}
		if modified || current.plan != nil {
			ui.Row().Key("song-review-actions").
				Style(style.Wrap(true), style.Gap(8), style.Align(style.Center), style.NoShrink(true)).
				Children(func() {
					if current.plan != nil {
						stale := !current.plan.Current(p.state.Session.Songs)
						ui.PrimaryButton(locales.SongApply()).Key("song-apply").
							Ref(&p.applyAction).
							Disabled(p.state.Busy || stale).
							OnClick(binding.Action(func() {
								if plan := current.plan; plan != nil {
									p.apply(current, plan)
								}
							}))
						ui.Button(locales.DraftReviewEdit()).
							Key("song-continue").
							Disabled(p.state.Busy || stale).
							OnClick(binding.Action(func() {
								current.plan = nil
							}))
					} else if modified {
						ui.Button(locales.SongPreview()).Key("song-preview").
							Disabled(p.state.Busy || current.invalid()).
							OnClick(binding.Action(func() {
								p.preview(current)
							}))
					}
					ui.Button(locales.SongDiscard()).Key("song-discard").
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							p.discardSongs(current)
						}))
				})
		}
	})
}

// field renders one header field and turns typed text into a draft value. The
// draft is the authority: a value it refuses is shown as invalid rather than
// silently dropped.
func (p *Page) field(
	current *entry,
	field sound.Field,
	state *value,
	width float32,
) {
	label := fieldTitle(field)
	ui.Column().
		Key(field).
		Style(style.Width(width), style.Gap(3)).
		Children(func() {
			ui.Text(label).
				Style(style.FontSize(components.FontCaption), style.SingleLine(true)).
				Tooltip(label)
			input := components.TextDraft(
				p.state,
				binding.Text(&state.text, ui.TextInput).
					Label(label).
					Disabled(p.state.Busy),
			)
			if field == sound.VoiceGroup {
				input.Style(style.Font("monospace"))
			} else {
				input.Style(style.FontFeatures("tnum")).
					Style(style.TextAlign(style.End))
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
	current.err = p.state.ApplyDraft(func() error {
		return p.state.Session.Songs.Apply(plan)
	})
	if current.err != nil {
		return
	}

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
