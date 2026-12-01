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
	// draft, plan and err are the write path: the edits, the review built from them, and
	// the failure a refused edit or plan left.
	draft *animation.Draft
	plan  *animation.Plan
	err   error
	// name is the heading's name field, and nameID records which row it was filled from.
	name   string
	nameID int
	// payloadValues holds the five payload addresses of the row shown, and payloadID records
	// which row they were filled from.
	payloadValues [animation.PayloadCount]value
	payloadID     int
	// spValues holds one animation number per class whose list is shown, keyed by class.
	spValues map[int]*value
	spKey    string
}

// value is one typed field: the text, and whether the draft refused it.
type value struct {
	text    string
	invalid bool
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
// draftNow returns the draft the page writes through, reading one when the document moved on
// and nothing is pending; a draft holding edits is kept so the operator does not lose work.
func (p *Page) draftNow() *animation.Draft {
	if p.draft != nil && !p.draft.Current(p.state.Session.Animations) &&
		!p.draft.Modified() {
		p.draft = nil
		p.plan = nil
	}
	if p.draft == nil {
		draft, err := p.state.Session.Animations.NewDraft()
		p.draft, p.err = draft, err
		p.spValues = make(map[int]*value)
		p.nameID = -1
	}
	return p.draft
}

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
		p.nameField(c, read, record)
		ui.Column(c.Key("animation-heading")).Shrink(0).Gap(4).Children(func() {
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
		p.payloads(c, read, record)
		p.canvas(c, record)
		p.users(c, read, record)
		p.review(c)
	})
}

// nameField edits the twelve-byte name the record holds. The draft is the authority: a name
// the field cannot carry is shown as invalid rather than silently dropped.
func (p *Page) nameField(
	c *ui.Context,
	read *reading,
	record animation.Record,
) {
	draft := p.draftNow()
	if draft == nil {
		ui.Text(c, components.ErrorText(p.err)).
			FontSize(components.FontCaption).
			TextColor(c.Theme().Danger)
		return
	}
	if p.nameID != record.ID {
		p.nameID = record.ID
		p.name = record.Name
		for _, row := range draft.Records() {
			if row.ID == record.ID {
				p.name = row.Name
				break
			}
		}
	}
	ui.Column(c.Key("animation-name")).Width(280).Gap(3).Children(func() {
		ui.Text(c, locales.AnimationName()).
			FontSize(components.FontCaption).
			SingleLine()
		input := ui.TextInput(c, &p.name).
			Label(locales.AnimationName()).
			Font("monospace").
			Disabled(p.state.Busy)
		invalid := p.nameInvalid()
		if invalid {
			input.TextColor(c.Theme().Danger)
		}
		input.OnChange(func() {
			p.plan = nil
			p.err = nil
			if err := draft.SetName(record.ID, strings.TrimSpace(p.name)); err != nil {
				p.err = err
			}
		})
	})
}

// nameInvalid reports whether the typed name is one the draft refuses.
func (p *Page) nameInvalid() bool {
	if p.draft == nil || p.nameID < 0 {
		return false
	}
	probe, err := p.state.Session.Animations.NewDraft()
	if err != nil {
		return false
	}
	return probe.SetName(p.nameID, strings.TrimSpace(p.name)) != nil
}

// review shows what the draft holds and offers the preview and apply steps.
func (p *Page) review(c *ui.Context) {
	draft := p.draft
	if draft == nil {
		return
	}
	modified := draft.Modified()
	if !modified && p.plan == nil && p.err == nil {
		ui.Text(c, locales.AnimationReadOnly()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		return
	}
	ui.Column(c.Key("animation-review")).Shrink(0).Gap(6).Children(func() {
		if p.err != nil {
			ui.Text(c, components.ErrorText(p.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
		if p.plan != nil {
			for _, copied := range p.plan.Copies() {
				ui.Text(c, locales.AnimationIndependent(
					copied.ID,
					copied.Payloads,
					copied.Bytes,
				)).FontSize(components.FontCaption)
			}
			for _, change := range p.plan.PayloadChanges() {
				if change.Copied {
					continue
				}
				ui.Text(c, locales.AnimationPayloadChange(
					strconv.Itoa(change.ID),
					strconv.Itoa(int(change.Payload)),
					fmt.Sprintf("0x%06X", change.Before),
					fmt.Sprintf("0x%06X", change.After),
				)).FontSize(components.FontCaption)
			}
			for _, change := range p.plan.Changes() {
				ui.Text(c, locales.AnimationNameChange(
					strconv.Itoa(change.ID),
					change.Before,
					change.After,
				)).FontSize(components.FontCaption)
			}
			for _, change := range p.plan.SPChanges() {
				copied := ""
				if change.Copied {
					copied = locales.AnimationSpCopied()
				}
				ui.Text(c, locales.AnimationSpChange(
					change.Class,
					change.Index,
					change.Before.Animation,
					change.After.Animation,
					copied,
				)).FontSize(components.FontCaption)
			}
		}
		ui.Row(c).Wrap().Gap(8).Justify(ui.End).Children(func() {
			if modified {
				ui.Button(c.Key("animation-preview"), locales.AnimationPreview()).
					Disabled(p.state.Busy).
					OnClick(func() { p.buildPlan() })
			}
			ui.PrimaryButton(c.Key("animation-apply"), locales.AnimationApply()).
				Disabled(p.state.Busy || p.plan == nil ||
					!p.plan.Current(p.state.Session.Animations)).
				OnClick(func() { p.applyPlan() })
		})
	})
}

// buildPlan builds the plan the apply button commits.
func (p *Page) buildPlan() {
	p.plan, p.err = nil, nil
	if p.draft == nil {
		return
	}
	p.plan, p.err = p.state.Session.Animations.Plan(p.draft)
	p.state.Report("editor.operation", p.err)
}

// applyPlan commits the plan and re-reads, keeping the selection.
func (p *Page) applyPlan() {
	plan, record := p.plan, p.record
	p.err = nil
	if err := p.state.Edit(func() error {
		return p.state.Session.Animations.Apply(plan)
	}); err != nil {
		p.err = err
		return
	}
	p.state.HistoryEpoch++
	p.state.Session.Refresh()
	p.draft, p.plan = nil, nil
	p.read = nil
	p.nameID = -1
	p.record = record
	p.openID = record
}

// payloads lists what the row names: the section table and the three compressed streams,
// each with the bytes it occupies and an address the operator can point elsewhere.
func (p *Page) payloads(
	c *ui.Context,
	read *reading,
	record animation.Record,
) {
	data := p.state.Session.Document.Snapshot().Data
	draft := p.draftNow()
	p.loadPayloadValues(draft, record)
	labels := [animation.PayloadCount]string{
		locales.AnimationSection(),
		locales.AnimationFrame(),
		locales.AnimationRightOam(),
		locales.AnimationLeftOam(),
		locales.AnimationPalette(),
	}
	ui.Row(c.Key("animation-payload-actions")).Wrap().Gap(8).AlignItems(ui.End).
		Children(func() {
			ui.Button(c.Key("animation-independent"), locales.AnimationMakeIndependent()).
				Tooltip(locales.AnimationMakeIndependentHint()).
				Disabled(p.state.Busy || draft == nil).
				OnClick(func() {
					p.plan, p.err = nil, nil
					if err := draft.Independent(record.ID); err != nil {
						p.err = err
					}
				})
		})
	ui.Table(c.Key("animation-payloads"), nil, []ui.TableColumn{
		{ID: "payload", Title: locales.AnimationPayload(), MinWidth: 104},
		{ID: "address", Title: locales.AnimationAddress(), Width: 116},
		{ID: "bytes", Title: locales.AnimationBytes(), Width: 70, Align: ui.End},
	}, animation.PayloadCount, func(row, column int) {
		// #nosec G115 -- the table has exactly as many rows as there are payloads.
		payload := animation.Payload(row)
		entry := payloadValue(record, payload)
		switch column {
		case 0:
			components.TableCell(c, labels[row])
		case 1:
			state := &p.payloadValues[row]
			address := entry
			if value, ok := draftValues(draft, record.ID, payload); ok {
				address = value
			}
			size := streamSize(data, address)
			if payload == animation.SectionPayload {
				size = animation.SectionSlots * 4
			}
			input := ui.TextInput(c.Key(row), &state.text).
				Label(locales.AnimationAddress()).
				Font("monospace").
				Disabled(p.state.Busy)
			if address < 0 || size <= 0 {
				input.TextColor(c.Theme().Danger)
			}
			input.OnChange(func() {
				p.plan, p.err = nil, nil
				state.invalid = false
				parsed, err := parseAddress(state.text)
				if err != nil || draft == nil ||
					draft.SetPayload(record.ID, payload, parsed) != nil {
					state.invalid = true
				}
			})
		case 2:
			components.TableCellNumber(c, strconv.Itoa(streamSize(data, entry)))
		}
	}).Shrink(0).
		Height(float32((animation.PayloadCount + 1) * 30))
	_ = read
}

// payloadValue reads one payload offset a record holds.
func payloadValue(record animation.Record, payload animation.Payload) int {
	switch payload {
	case animation.SectionPayload:
		return record.Section
	case animation.FramePayload:
		return record.Frame
	case animation.RightPayload:
		return record.Right
	case animation.LeftPayload:
		return record.Left
	default:
		return record.Palette
	}
}

// draftValues reports the payload offset the draft holds, when it differs from the reading.
func draftValues(
	draft *animation.Draft,
	id int,
	payload animation.Payload,
) (int, bool) {
	if draft == nil {
		return 0, false
	}
	values, ok := draft.PayloadValues(id)
	if !ok {
		return 0, false
	}
	return values[payload], true
}

// loadPayloadValues fills the address fields when the shown row changes.
func (p *Page) loadPayloadValues(
	draft *animation.Draft,
	record animation.Record,
) {
	if p.payloadID == record.ID {
		return
	}
	p.payloadID = record.ID
	for payload := range animation.PayloadCount {
		at := payloadValue(record, animation.Payload(payload))
		if draft != nil {
			if values, ok := draft.PayloadValues(record.ID); ok {
				at = values[payload]
			}
		}
		p.payloadValues[payload] = value{text: fmt.Sprintf("0x%06X", at)}
	}
}

// parseAddress reads a hexadecimal address with or without the 0x prefix.
func parseAddress(text string) (int, error) {
	digits := strings.TrimPrefix(
		strings.TrimPrefix(strings.TrimSpace(text), "0x"),
		"0X",
	)
	value, err := strconv.ParseUint(digits, 16, 32)
	return int(value), err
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
		draft := p.draftNow()
		p.loadUserValues(read, record, draft, users)
		ui.Table(c.Key("animation-user-rows"), nil, []ui.TableColumn{
			{ID: "class", Title: locales.AnimationClass(), MinWidth: 96},
			{ID: "selector", Title: locales.AnimationSelector(), Width: 120},
			{ID: "animation", Title: locales.AnimationNumber(), Width: 96},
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
				state := p.spValues[user.Class]
				if state == nil {
					state = &value{text: strconv.Itoa(user.Entry.Animation)}
					p.spValues[user.Class] = state
				}
				input := ui.TextInput(c.Key(user.Class), &state.text).
					Label(locales.AnimationNumber()).
					FontFeatures("tnum").
					TextAlign(ui.End).
					Disabled(p.state.Busy).
					OnChange(func() {
						p.plan, p.err = nil, nil
						state.invalid = false
						parsed, err := strconv.Atoi(strings.TrimSpace(state.text))
						if err != nil || draft == nil ||
							draft.SetSPEntry(
								user.Class,
								p.entryIndex(draft, user),
								user.Entry.Value,
								user.Entry.Selector,
								parsed,
							) != nil {
							state.invalid = true
						}
					})
				if state.invalid {
					input.TextColor(c.Theme().Danger)
				}
			case 3:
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

// loadUserValues fills one animation number per class the first time a row's users are shown,
// taking the draft's value when the operator already changed it.
func (p *Page) loadUserValues(
	read *reading,
	record animation.Record,
	draft *animation.Draft,
	users []game.AnimationUser,
) {
	if draft == nil {
		return
	}
	key := fmt.Sprintf("%d/%d", read.revision, record.ID)
	if p.spKey != key || p.spValues == nil {
		p.spKey = key
		p.spValues = make(map[int]*value)
	}
	for _, user := range users {
		if _, ok := p.spValues[user.Class]; ok {
			continue
		}
		text := strconv.Itoa(user.Entry.Animation)
		if entries, err := draft.SPEntries(user.Class); err == nil {
			for _, entry := range entries {
				if entry.At == user.Entry.At {
					text = strconv.Itoa(entry.Animation)
				}
			}
		}
		p.spValues[user.Class] = &value{text: text}
	}
}

// entryIndex finds the row inside a class's list that the shown entry names.
func (p *Page) entryIndex(
	draft *animation.Draft,
	user game.AnimationUser,
) int {
	entries, err := draft.SPEntries(user.Class)
	if err != nil {
		return -1
	}
	for index, entry := range entries {
		if entry.At == user.Entry.At {
			return index
		}
	}
	return -1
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
