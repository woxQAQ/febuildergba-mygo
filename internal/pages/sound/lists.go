package sound

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// The sound page shows the song table and the three ID lists beside it. Each list row holds one
// value the engine reads, so the page edits that value and leaves the rest of the row alone.
const (
	sectionSongs = iota
	sectionBoss
	sectionRoomCG
	sectionFootSteps
)

// listsEntry holds one reading of the three lists, the pending review, and the text of each
// editable value keyed by row.
type listsEntry struct {
	draft *sound.ListDraft
	plan  *sound.ListPlan
	err   error
	rows  listsFields
	// loaded names the revision and list the text was read from, so a moved image or another
	// table refills the fields rather than showing another table's numbers.
	loadedRevision uint64
	loadedSection  int
}

// listsFields holds one typed value per row of each list.
type listsFields struct {
	boss map[int]*value
	room map[int]*value
	feet map[int]*value
}

// listsDraft reads the lists when the document moved on and nothing is pending, keeping a draft
// that holds edits so the operator does not lose them.
func (p *Page) listsDraft() *listsEntry {
	current := p.lists
	if current != nil && !current.draft.Current(p.state.Session.SoundLists) &&
		!current.draft.Modified() {
		current = nil
	}
	if current == nil {
		current = &listsEntry{}
		current.draft, current.err = p.state.Session.SoundLists.NewDraft()
		p.lists = current
	}
	return current
}

// sections lists the tables this version declares, so the tabs offer what the image can hold.
func (p *Page) sections() []int {
	format := p.state.Session.SongFormat()
	sections := []int{sectionSongs}
	if format.Boss != 0 {
		sections = append(sections, sectionBoss)
	}
	if format.RoomCG != 0 {
		sections = append(sections, sectionRoomCG)
	}
	if format.FootSteps != 0 {
		sections = append(sections, sectionFootSteps)
	}
	return sections
}

// sectionLabel names one table.
func sectionLabel(section int) string {
	switch section {
	case sectionBoss:
		return locales.SoundBossMusic()
	case sectionRoomCG:
		return locales.SoundRoomCgs()
	case sectionFootSteps:
		return locales.SoundFootSteps()
	default:
		return locales.SoundEditor()
	}
}

// listsView shows the selected list and its review.
func (p *Page) listsView(c *ui.Context, songs *entry) {
	current := p.listsDraft()
	if current.draft == nil {
		ui.Text(c, components.ErrorText(current.err)).
			Padding(10, 12).
			TextColor(c.Theme().Danger)
		return
	}
	revision := p.state.Session.Document.State().Revision
	if current.loadedRevision != revision || current.loadedSection != p.section {
		current.loadedRevision = revision
		current.loadedSection = p.section
		current.rows = listsFields{
			boss: make(map[int]*value),
			room: make(map[int]*value),
			feet: make(map[int]*value),
		}
	}
	available := components.ContentWidth(c, p.state, 0, 32)
	ui.Column(c.Key("sound-list")).Fill().MinHeight(0).Padding(12, 16).
		Children(func() {
			components.FormMeasure(c.Key("sound-list-measure"), available, 780).
				Grow(1).
				MinHeight(0).
				Gap(8).
				Children(func() {
					help := ""
					if p.section == sectionFootSteps {
						help = locales.SoundListFootStepsHint()
					}
					components.PageHeader(c.Key("sound-list-header"), components.PageHeaderOptions{
						Title: sectionLabel(p.section),
						Help:  help,
					})
					switch p.section {
					case sectionBoss:
						p.bossRows(c, current, songs)
					case sectionRoomCG:
						p.roomRows(c, current)
					default:
						p.footRows(c, current)
					}
					p.listsReview(c, current)
				})
		})
}

// bossRows lists the boss music table: which character starts which song.
func (p *Page) bossRows(c *ui.Context, current *listsEntry, songs *entry) {
	rows := current.draft.Boss()
	if len(rows) == 0 {
		p.listMissing(c, locales.SoundListUnreadable())
		return
	}
	names := make(map[int]string)
	// An image whose song table does not read still has a boss music table; the names are the
	// only thing that needs the song reading.
	if songs != nil && songs.draft != nil {
		names = p.resolveNames(songs)
	}
	ui.Table(c.Key("boss-rows"), nil, []ui.TableColumn{
		{
			ID:       "character",
			Title:    locales.SoundListCharacter(),
			MinWidth: 160,
		},
		{
			ID:    "song",
			Title: locales.SoundListSong(),
			Width: 96,
		},
		{
			ID:       "name",
			Title:    locales.SongName(),
			MinWidth: 140,
		},
		{
			ID:    "offset",
			Title: locales.SoundListOffset(),
			Width: 96,
		},
	}, len(rows), func(row, column int) {
		entry := rows[row]
		switch column {
		case 0:
			components.TableCell(c, p.characterName(entry.Character))
		case 1:
			state := current.field(current.rows.boss, entry.ID, entry.Song)
			input := components.TextDraft(
				p.state,
				ui.TextInput(c.Key(entry.ID), &state.text).
					Label(locales.SoundListSongId()).
					FontFeatures("tnum").
					TextAlign(ui.End).
					Disabled(p.state.Busy).
					OnChange(func() {
						current.plan, current.err = nil, nil
						state.invalid = false
						song, ok := parseListNumber(state.text, 16)
						if !ok || current.draft.SetBossSong(entry.ID, song) != nil {
							state.invalid = true
						}
					}),
			)
			if state.invalid {
				input.TextColor(c.Theme().Danger).
					Tooltip(locales.GameInvalidValue())
			}
		case 2:
			name := names[storedNumber(current.rows.boss, entry.ID, entry.Song)]
			if name == "" {
				name = locales.SongUnnamed()
			}
			components.TableCellMuted(c, name)
		case 3:
			components.TableCell(c, fmt.Sprintf("0x%06X", entry.At)).
				Font("monospace")
		}
	}).Grow(1).MinHeight(0)
}

// roomRows lists the sound room's backgrounds.
func (p *Page) roomRows(c *ui.Context, current *listsEntry) {
	rows := current.draft.RoomCGs()
	if len(rows) == 0 {
		p.listMissing(c, locales.SoundListUnreadable())
		return
	}
	ui.Table(c.Key("room-cg-rows"), nil, []ui.TableColumn{
		{
			ID:    "row",
			Title: locales.SoundListRow(),
			Width: 72,
		},
		{
			ID:    "cg",
			Title: locales.SoundListBackground(),
			Width: 120,
		},
		{
			ID:    "offset",
			Title: locales.SoundListOffset(),
			Width: 96,
		},
	}, len(rows), func(row, column int) {
		entry := rows[row]
		switch column {
		case 0:
			components.TableCellNumber(c, strconv.Itoa(entry.ID))
		case 1:
			state := current.field(current.rows.room, entry.ID, entry.CG)
			input := components.TextDraft(
				p.state,
				ui.TextInput(c.Key(entry.ID), &state.text).
					Label(locales.SoundListCgId()).
					FontFeatures("tnum").
					TextAlign(ui.End).
					Disabled(p.state.Busy).
					OnChange(func() {
						current.plan, current.err = nil, nil
						state.invalid = false
						cg, ok := parseListNumber(state.text, 32)
						if !ok || current.draft.SetRoomCG(entry.ID, cg) != nil {
							state.invalid = true
						}
					}),
			)
			if state.invalid {
				input.TextColor(c.Theme().Danger).
					Tooltip(locales.GameInvalidValue())
			}
		case 2:
			components.TableCell(c, fmt.Sprintf("0x%06X", entry.At)).
				Font("monospace")
		}
	}).Grow(1).MinHeight(0)
}

// footRows lists the class footstep pointers. A row's class is its place in the list, whose base
// is configuration data this repository does not carry, so the page names rows by their number
// and offers the groups the list already names rather than addresses from nowhere.
func (p *Page) footRows(c *ui.Context, current *listsEntry) {
	rows := current.draft.FootSteps()
	if len(rows) == 0 {
		p.listMissing(c, locales.SoundListFootStepsMissing())
		return
	}
	groups := current.draft.FootStepGroups()
	examples := make(map[int][]string, len(groups))
	for _, entry := range rows {
		name := p.className(entry.Class)
		if len(examples[entry.Address]) < 2 &&
			!slices.Contains(examples[entry.Address], name) {
			examples[entry.Address] = append(examples[entry.Address], name)
		}
	}
	labels := make([]string, 0, len(groups))
	labelByAddr := make(map[int]string, len(groups))
	for _, group := range groups {
		label := fmt.Sprintf("0x%08X", group)
		if sample := examples[group]; len(sample) > 0 {
			label += " · " + strings.Join(sample, ", ")
		}
		labels = append(labels, label)
		labelByAddr[group] = label
	}
	ui.Table(c.Key("foot-step-rows"), nil, []ui.TableColumn{
		{
			ID:    "row",
			Title: locales.SoundListRow(),
			Width: 140,
		},
		{
			ID:       "group",
			Title:    locales.SoundListSteps(),
			MinWidth: 220,
		},
		{
			ID:    "offset",
			Title: locales.SoundListOffset(),
			Width: 96,
		},
	}, len(rows), func(row, column int) {
		entry := rows[row]
		switch column {
		case 0:
			components.TableCell(c, p.className(entry.Class))
		case 1:
			state := current.field(current.rows.feet, entry.ID, entry.Address)
			want := labelByAddr[entry.Address]
			if want == "" {
				want = fmt.Sprintf("0x%08X", entry.Address)
			}
			if !strings.HasPrefix(state.text, "0x") {
				state.text = want
			}
			ui.Select(c.Key(entry.ID), &state.text, labels).
				Label(locales.SoundListGroupAddress()).
				Height(26).
				Disabled(p.state.Busy || len(labels) == 0).
				OnChange(func() {
					current.plan, current.err = nil, nil
					head := state.text
					if prefix, _, ok := strings.Cut(head, "·"); ok {
						head = prefix
					}
					address, ok := parseListNumber(head, 32)
					if !ok || current.draft.SetFootStep(entry.ID, address) != nil {
						state.invalid = true
					}
				})
		case 2:
			components.TableCell(c, fmt.Sprintf("0x%06X", entry.At)).
				Font("monospace")
		}
	}).Grow(1).MinHeight(0)
}

func (p *Page) characterName(id int) string {
	table := p.state.Session.Records.Table(records.Units)
	if table != nil {
		for _, row := range table.Rows {
			if row.ID == id && row.Name != "" {
				return fmt.Sprintf("%02X · %s", id, row.Name)
			}
		}
	}
	return fmt.Sprintf("%02X", id)
}

// className reads one class's name, so a footstep row names a class rather than a number.
func (p *Page) className(id int) string {
	table := p.state.Session.Records.Table(records.Classes)
	if table != nil {
		for _, row := range table.Rows {
			if row.ID == id && row.Name != "" {
				return row.Name
			}
		}
	}
	return fmt.Sprintf("#%03d", id)
}

// listMissing says which state a table is in: a slot the version does not declare, a slot this
// image cannot supply, or a list the footstep patch never wrote.
func (p *Page) listMissing(c *ui.Context, reason string) {
	components.EmptyPane(c.Key("sound-list-missing"), reason)
}

// listsReview shows what the draft holds and offers preview, apply and discard steps.
func (p *Page) listsReview(c *ui.Context, current *listsEntry) {
	modified := current.draft.Modified()
	if !modified && current.plan == nil && current.err == nil {
		return
	}
	components.ReviewSurface(c.Key("sound-list-review")).Children(func() {
		if current.err != nil {
			ui.Text(c, components.ErrorText(current.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
		if current.plan != nil {
			stale := !current.plan.Current(p.state.Session.SoundLists)
			if stale {
				components.NoticeBanner(
					c.Key("list-stale"),
					c.Theme().Danger,
					locales.DraftReviewStale(),
				)
			}
			for _, change := range current.plan.Changes() {
				ui.Text(c, locales.SoundListChange(
					sectionLabel(p.sectionOf(change.Resource)),
					change.Row,
					listValueText(change.Resource, change.Before),
					listValueText(change.Resource, change.After),
				)).FontSize(components.FontCaption)
			}
			ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.PrimaryButton(c.Key("sound-list-apply"), locales.SongApply()).
					Disabled(p.state.Busy || stale).
					OnClick(func() {
						p.applyLists(current)
					})
				ui.Button(c.Key("sound-list-continue"), locales.DraftReviewEdit()).
					Disabled(p.state.Busy || stale).
					OnClick(func() {
						current.plan = nil
					})
				ui.Button(c.Key("sound-list-discard"), locales.SongDiscard()).
					Disabled(p.state.Busy).
					OnClick(func() {
						p.lists = nil
					})
			})
			return
		}
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			if modified {
				ui.Button(c.Key("sound-list-preview"), locales.SongPreview()).
					Disabled(p.state.Busy).
					OnClick(func() {
						p.planLists(current)
					})
			}
			ui.Button(c.Key("sound-list-discard"), locales.SongDiscard()).
				Disabled(p.state.Busy).
				OnClick(func() {
					p.lists = nil
				})
		})
	})
}

// sectionOf names the tab one list belongs to, so a review line says which table moved.
func (p *Page) sectionOf(resource string) int {
	switch resource {
	case sound.BossMusicResource:
		return sectionBoss
	case sound.SoundRoomResource:
		return sectionRoomCG
	default:
		return sectionFootSteps
	}
}

// listValueText renders one value the way its table reads it: a song is a number, the others are
// addresses or IDs the page shows in hex.
func listValueText(resource string, value int) string {
	switch resource {
	case sound.BossMusicResource:
		return strconv.Itoa(value)
	case sound.FootStepsResource:
		return fmt.Sprintf("0x%08X", value)
	default:
		return fmt.Sprintf("0x%06X", value)
	}
}

// planLists builds the review the apply button commits.
func (p *Page) planLists(current *listsEntry) {
	current.plan, current.err = nil, nil
	if current.draft == nil {
		return
	}
	current.plan, current.err = p.state.Session.SoundLists.Plan(current.draft)
	p.state.Report("editor.operation", current.err)
}

// applyLists commits the plan as one edit and re-reads the lists.
func (p *Page) applyLists(current *listsEntry) {
	plan := current.plan
	current.err = nil
	if err := p.state.Edit(func() error {
		return p.state.Session.SoundLists.Apply(plan)
	}); err != nil {
		current.err = err
		return
	}
	p.state.HistoryEpoch++
	p.state.Session.Refresh()
	p.lists = nil
}

// field reads one row's text the first time it is shown, or keeps what the operator typed.
func (e *listsEntry) field(fields map[int]*value, row, stored int) *value {
	if state, ok := fields[row]; ok {
		return state
	}
	state := &value{
		text: strconv.Itoa(stored),
	}
	fields[row] = state
	return state
}

// storedNumber is the value one row holds in the draft, so a name follows the value typed rather
// than the one the image started with.
func storedNumber(fields map[int]*value, row, stored int) int {
	state, ok := fields[row]
	if !ok {
		return stored
	}
	number, valid := parseListNumber(state.text, 16)
	if !valid {
		return stored
	}
	return number
}

// parseListNumber reads one field up to the given bit width.
func parseListNumber(text string, bits int) (int, bool) {
	digits := strings.TrimSpace(text)
	base := 10
	if strings.HasPrefix(digits, "0x") || strings.HasPrefix(digits, "0X") {
		base, digits = 16, digits[2:]
	}
	number, err := strconv.ParseUint(digits, base, bits)
	if err != nil {
		return 0, false
	}
	// #nosec G115 -- the parse refused anything wider than the bits asked for.
	return int(number), true
}
