// Package animations browses the battle animation list: the rows a class's animation
// word can select, the payloads each row names, and the classes that select it.
package animations

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// reading is one interpretation of the list, kept for the revision it was read from.
type reading struct {
	revision uint64
	list     animation.List
	users    map[int][]game.AnimationUser
	err      error
}

// preview is one rendered frame, kept for the row, mode and frame it was drawn from.
type preview struct {
	revision uint64
	record   int
	section  int
	frame    int
	image    *image.RGBA
	err      error
	sections []animation.Section
}

type Page struct {
	state *editor.State
	read  *reading
	// section and frame are the selectors' text, and preview holds what they draw.
	section string
	frame   string
	preview *preview
	split   components.Sidebar
	// query filters the list; rows and picked hold its own selection and scroll.
	query  string
	rows   ui.ListState
	picked int
	record int
	// openID is a row a reference asked for, applied once the list is read.
	openID int
}

func New(state *editor.State) *Page {
	return &Page{state: state, openID: -1}
}

// Open selects a row, so a claim on an animation lands where it can be read.
func (p *Page) Open(id int) {
	p.openID = max(id, 0)
	p.read = nil
}

// Reset forgets the reading, which the next frame reads again.
func (p *Page) Reset() {
	p.read = nil
	p.preview = nil
	p.openID = -1
	p.picked = 0
	p.record = 0
	p.section = ""
	p.frame = ""
	p.query = ""
}

// reading returns the list for the current revision, reading it once per revision.
func (p *Page) reading() *reading {
	revision := p.state.Session.Document.State().Revision
	if p.read != nil && p.read.revision == revision {
		return p.read
	}
	data := p.state.Session.Document.Snapshot().Data
	read := &reading{revision: revision, users: make(map[int][]game.AnimationUser)}
	read.list, read.err = p.state.Session.AnimationList(data)
	for _, record := range read.list.Records {
		read.users[record.ID] = p.state.Session.AnimationUsers(data, record.ID)
	}
	p.read = read
	return read
}

func (p *Page) View(c *ui.Context) {
	read := p.reading()
	if read.err != nil {
		ui.Column(c.Key("animation-error")).Fill().Padding(12, 16).Children(func() {
			ui.Text(c, locales.AnimationNoList()).
				TextColor(c.Theme().TextMuted)
			ui.Text(c, components.ErrorText(read.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		})
		return
	}
	if p.openID >= 0 {
		p.record = min(p.openID, len(read.list.Records)-1)
		p.openID = -1
		p.read = read
	}
	p.split.Render(
		c,
		300,
		func() {
			p.index(c, read)
		},
		func() {
			p.detail(c, read)
		},
	)
}

// index lists the rows the table holds, filtered by name or number.
func (p *Page) index(c *ui.Context, read *reading) {
	records := read.list.Records
	query := strings.ToLower(strings.TrimSpace(p.query))
	visible := make([]int, 0, len(records))
	for _, record := range records {
		if query == "" ||
			strings.Contains(strings.ToLower(record.Name), query) ||
			strings.Contains(strconv.Itoa(record.ID), query) {
			visible = append(visible, record.ID)
		}
	}
	ui.Column(c.Key("animation-index")).Fill().MinWidth(0).MinHeight(0).
		Padding(12).Gap(6).Children(func() {
		ui.SearchField(c.Key("animation-search"), &p.query).
			Placeholder(locales.Search()).
			Label(locales.Search()).
			MinWidth(0).
			Shrink(0).
			Disabled(p.state.Busy)
		if len(visible) == 0 {
			p.picked = -1
			ui.Text(c, locales.AnimationNoMatch()).
				TextColor(c.Theme().TextMuted)
			return
		}
		p.picked = indexOf(visible, p.record)
		p.rows.Selected = &p.picked
		ui.List(c.Key("animation-rows"), &p.rows, len(visible)).
			Grow(1).
			MinHeight(0).
			ItemKey(func(index int) any { return visible[index] }).
			Rows(func(row ui.ListRow) {
				record := records[visible[row.Index]]
				ui.Row(c).Padding(2, 10).Gap(8).AlignItems(ui.Center).
					Children(func() {
						components.TableCellNumber(
							c,
							fmt.Sprintf("%03d", record.ID),
						).Width(44).Shrink(0)
						name := record.Name
						if name == "" {
							name = locales.AnimationUnnamed()
						}
						cell := components.TableCell(c, name).Grow(1).
							MinWidth(0)
						if record.Err != nil && !row.Selected() {
							cell.TextColor(c.Theme().Danger)
						}
						used := len(read.users[record.ID])
						components.TableCellNumber(c, strconv.Itoa(used)).
							Width(36).
							Shrink(0).
							TextAlign(ui.End).
							Tooltip(locales.AnimationUsedBy())
					})
			})
		if p.picked >= 0 && p.picked < len(visible) {
			p.record = visible[p.picked]
		}
	})
}

func indexOf(visible []int, id int) int {
	for index, value := range visible {
		if value == id {
			return index
		}
	}
	return 0
}

// detail shows the row's payloads and the classes that select it. Nothing here writes:
// the list is shared, so the first step is reading who depends on a row.
func (p *Page) detail(c *ui.Context, read *reading) {
	record, ok := read.list.Record(p.record)
	if !ok {
		return
	}
	pane := ui.Column
	if _, height := c.Size(); height < 520 {
		pane = ui.Scroll
	}
	pane(c.Key("animation-detail")).Fill().MinWidth(0).MinHeight(0).
		Padding(12, 16).Gap(10).Children(func() {
		name := record.Name
		if name == "" {
			name = locales.AnimationUnnamed()
		}
		ui.Column(c.Key("animation-heading")).Shrink(0).Gap(4).Children(func() {
			ui.Text(c, name).FontSize(components.FontSectionTitle).Bold().
				SingleLine().Tooltip(name)
			ui.Row(c).Gap(12).Children(func() {
				ui.Textf(c, "#%03d", record.ID).
					FontSize(components.FontCaption).
					FontFeatures("tnum").
					TextColor(c.Theme().TextMuted).
					Shrink(0)
				ui.Text(c, fmt.Sprintf("0x%06X", record.At)).
					FontSize(components.FontCaption).
					Font("monospace").
					TextColor(c.Theme().TextMuted)
			})
		})
		p.payloads(c, record)
		p.canvas(c, record)
		p.users(c, read, record)
		ui.Text(c, locales.AnimationReadOnly()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
	})
}

// payloads lists what the row names: the section table and the three compressed streams,
// each with the bytes it occupies in the image.
func (p *Page) payloads(c *ui.Context, record animation.Record) {
	data := p.state.Session.Document.Snapshot().Data
	rows := []struct {
		label string
		at    int
		size  int
	}{
		{locales.AnimationSection(), record.Section, animation.SectionSlots * 4},
		{locales.AnimationFrame(), record.Frame, streamSize(data, record.Frame)},
		{locales.AnimationRightOam(), record.Right, streamSize(data, record.Right)},
		{locales.AnimationLeftOam(), record.Left, streamSize(data, record.Left)},
		{locales.AnimationPalette(), record.Palette, streamSize(data, record.Palette)},
	}
	ui.Table(c.Key("animation-payloads"), nil, []ui.TableColumn{
		{ID: "payload", Title: locales.AnimationPayload(), MinWidth: 120},
		{ID: "address", Title: locales.AnimationAddress(), Width: 104},
		{ID: "bytes", Title: locales.AnimationBytes(), Width: 76, Align: ui.End},
	}, len(rows), func(row, column int) {
		entry := rows[row]
		switch column {
		case 0:
			components.TableCell(c, entry.label)
		case 1:
			cell := components.TableCell(c, fmt.Sprintf("0x%06X", entry.at)).
				Font("monospace")
			if entry.at < 0 || entry.size <= 0 {
				cell.TextColor(c.Theme().Danger)
			}
		case 2:
			components.TableCellNumber(c, strconv.Itoa(entry.size))
		}
	}).Shrink(0).
		Height(float32(min(220, (len(rows)+1)*30)))
}

// users lists the class rows that select this animation, with what selects it.
func (p *Page) users(c *ui.Context, read *reading, record animation.Record) {
	users := read.users[record.ID]
	ui.Column(c.Key("animation-users")).Shrink(0).Gap(4).Children(func() {
		ui.Text(c, locales.AnimationUsers()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		if len(users) == 0 {
			ui.Text(c, locales.AnimationNoUsers()).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
			return
		}
		ui.Table(c.Key("animation-user-rows"), nil, []ui.TableColumn{
			{ID: "class", Title: locales.AnimationClass(), MinWidth: 96},
			{ID: "selector", Title: locales.AnimationSelector(), Width: 120},
			{ID: "offset", Title: locales.AnimationAddress(), Width: 96},
		}, len(users), func(row, column int) {
			user := users[row]
			switch column {
			case 0:
				name := user.Name
				if name == "" {
					name = fmt.Sprintf("#%03d", user.Class)
				}
				components.TableCell(c, name)
			case 1:
				components.TableCell(c, selectorText(user.Entry))
			case 2:
				components.TableCell(
					c,
					fmt.Sprintf("0x%06X", user.Entry.At),
				).Font("monospace")
			}
		}).Shrink(0).Height(float32(min(220, (len(users)+1)*30)))
	})
}

// canvas draws the selected frame and offers the display modes and frames the row holds.
// A row whose payloads do not decode says so instead of showing an empty canvas that looks
// like a real frame.
func (p *Page) canvas(c *ui.Context, record animation.Record) {
	drawn := p.draw(record)
	if drawn.err != nil {
		ui.Column(c.Key("animation-canvas-error")).Shrink(0).Gap(4).Children(func() {
			ui.Text(c, locales.AnimationRenderFailed()).
				TextColor(c.Theme().TextMuted)
			ui.Text(c, components.ErrorText(drawn.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		})
		return
	}
	modes := make([]string, 0, len(drawn.sections))
	for _, section := range drawn.sections {
		modes = append(modes, strconv.Itoa(section.Index))
	}
	frames := make([]string, 0, 8)
	if section, ok := sectionAt(drawn.sections, drawn.section); ok {
		for _, frame := range section.Frames {
			frames = append(frames, strconv.Itoa(frame.Index))
		}
	}
	ui.Column(c.Key("animation-canvas")).Shrink(0).Gap(6).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c.Key("animation-mode")).Width(120).Gap(3).
				Children(func() {
					ui.Text(c, locales.AnimationMode()).
						FontSize(components.FontCaption).
						SingleLine()
					ui.Select(c.Key("animation-mode-select"), &p.section, modes).
						Label(locales.AnimationMode())
				})
			ui.Column(c.Key("animation-frame")).Width(120).Gap(3).
				Children(func() {
					ui.Text(c, locales.AnimationFrameIndex()).
						FontSize(components.FontCaption).
						SingleLine()
					ui.Select(c.Key("animation-frame-select"), &p.frame, frames).
						Label(locales.AnimationFrameIndex())
				})
			ui.Text(c, locales.AnimationCanvasSize()).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
		})
		ui.ScrollHorizontal(c.Key("animation-viewport")).
			MaxWidthPercent(100).
			Shrink(0).
			Children(func() {
				ui.Image(
					c.Key("animation-image"),
					ui.NewBitmap(drawn.image).Pixelated(),
				).
					Size(animation.CanvasWidth*2, animation.CanvasHeight*2).
					Shrink(0).
					Label(locales.AnimationCanvas())
			})
	})
}

// draw renders the selected frame, reusing the drawing while the row, mode, frame and
// revision stay the same.
func (p *Page) draw(record animation.Record) *preview {
	revision := p.state.Session.Document.State().Revision
	section, frame := selectedMode(p.section), selectedFrame(p.frame)
	if kept := p.preview; kept != nil && kept.revision == revision &&
		kept.record == record.ID && kept.section == section &&
		kept.frame == frame {
		return kept
	}
	data := p.state.Session.Document.Snapshot().Data
	drawn := &preview{
		revision: revision,
		record:   record.ID,
		section:  section,
		frame:    frame,
	}
	drawn.sections, drawn.err = record.Sections(data)
	if drawn.err == nil {
		chosen, ok := sectionAt(drawn.sections, section)
		if !ok {
			if len(drawn.sections) == 0 {
				drawn.err = animation.ErrFrame
			} else {
				chosen = drawn.sections[0]
				drawn.section = chosen.Index
				p.section = strconv.Itoa(chosen.Index)
			}
		}
		if drawn.err == nil {
			if frame >= len(chosen.Frames) {
				frame = 0
				drawn.frame = 0
				p.frame = "0"
			}
			drawn.image, drawn.err = animation.Render(
				data,
				record,
				chosen.Index,
				frame,
			)
		}
	}
	p.preview = drawn
	return drawn
}

// selectedMode and selectedFrame read the selector text, defaulting to zero when it does
// not parse: the selectors only offer values the row holds.
func selectedMode(text string) int {
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || value < 0 {
		return 0
	}
	return value
}

func selectedFrame(text string) int {
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || value < 0 {
		return 0
	}
	return value
}

func sectionAt(sections []animation.Section, mode int) (animation.Section, bool) {
	for _, section := range sections {
		if section.Index == mode && len(section.Frames) > 0 {
			return section, true
		}
	}
	return animation.Section{}, false
}

// selectorText names what selects the animation: an item, a weapon type, or a byte the
// pinned reader does not interpret.
func selectorText(entry animation.SPEntry) string {
	switch entry.Selector {
	case 0:
		return locales.AnimationSelectItem(strconv.Itoa(entry.Value))
	case 1:
		return locales.AnimationSelectType(strconv.Itoa(entry.Value))
	default:
		return locales.AnimationSelectUnknown(strconv.Itoa(entry.Selector))
	}
}

// streamSize reports how many bytes a compressed payload occupies, and zero when it does
// not decode, which the table shows in red rather than as an empty cell.
func streamSize(data []byte, at int) int {
	size, ok := animation.StreamSize(data, at)
	if !ok {
		return 0
	}
	return size
}
