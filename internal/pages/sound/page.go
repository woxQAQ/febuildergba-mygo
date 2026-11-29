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
	song     int
	loaded   int
	list     ui.ListState
	priority value
	reverb   value
	group    value
	focus    ui.Handle
}

func (e *entry) invalid() bool {
	return e.priority.invalid || e.reverb.invalid || e.group.invalid
}

type Page struct {
	state *editor.State
	entry *entry
}

func New(state *editor.State) *Page {
	return &Page{state: state}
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
		current = &entry{loaded: -1}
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
		if current.song >= len(songs) {
			current.song = 0
		}
		ui.Row(c).Fill().MinHeight(0).Gap(12).Children(func() {
			p.table(c, current, songs)
			p.form(c, current, songs)
		})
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
	table.Bind(&current.focus)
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
	ui.Column(c.Key("song-form")).Width(360).Gap(8).Children(func() {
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
			ui.Button(c, locales.SongPreview()).
				Disabled(p.state.Busy || current.invalid() ||
					!current.draft.Modified()).
				OnClick(func() { p.preview(current) })
			ui.PrimaryButton(c, locales.SongApply()).
				Disabled(p.state.Busy || current.plan == nil ||
					!current.plan.Current(p.state.Session.Songs)).
				OnClick(func() {
					if plan := current.plan; plan != nil {
						p.apply(current, plan)
					}
				})
		})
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
