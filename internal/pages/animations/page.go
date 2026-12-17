// Package animations browses the battle animation list: the rows a class's animation
// word can select, the payloads each row names, and the classes that select it.
package animations

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// reading is one interpretation of the list, kept for the revision it was read from.
type reading struct {
	revision uint64
	list     animation.List
	users    map[int][]game.AnimationUser
	// sharing names, per record, the bytes other records also name. It costs one walk over
	// the list, so it is read with the list rather than on each build.
	sharing map[int][]animation.SharedPayload
	err     error
}

// decoded is one record's payloads, kept for the row and revision they were decoded from so
// moving between modes and frames, or playing them, decompresses nothing again.
type decoded struct {
	revision uint64
	record   int
	renderer *animation.Renderer
	err      error
}

// drawn is one drawing, kept for the view it was drawn from.
type drawn struct {
	mode    int
	frame   int
	hand    animation.Direction
	swap    int
	drawing *animation.Drawing
	bitmap  *ui.Bitmap
	err     error
}

// playbackInterval is how long one frame shows while the operator plays a section. The ROM
// stores no timing the pinned editor reads, so this is a pace for looking at the frames in
// order rather than the game's own speed.
const playbackInterval = 120 * time.Millisecond

// zoomLevels are the canvas scales the preview offers, in the order they are labeled.
var zoomLevels = [...]string{"1×", "2×", "3×"}

// NamedFile is one file an export writes beside the file the operator named it under.
type NamedFile struct {
	Name    string
	Content []byte
}

type Page struct {
	state *editor.State
	// ExportScript and ExportSerialize write one record as the pinned editor's text and serialized
	// forms: the window asks for the file name, renders under that base name on this thread, and
	// writes the file together with the ones that go beside it.
	ExportScript    func(string, func(string) ([]byte, []NamedFile, error))
	ExportSerialize func(string, func(string) ([]byte, []NamedFile, error))
	ExportGIF       func(string, func(string) ([]byte, []NamedFile, error))
	ExportDump      func(string, func(string) ([]byte, []NamedFile, error))
	// ChooseStream and ChooseText ask the window for an animation in one of the two forms, together
	// with the files it names. The reading arrives on the UI thread, where it becomes a review.
	ChooseStream func(func(animation.SerializedFile, string, error))
	ChooseText   func(func([]byte, map[string][]byte, string, error))
	// importPlan is the review a chosen serialized animation produced, and importName the file it
	// came from.
	importPlan *animation.Plan
	importName string
	importErr  error
	read       *reading
	// section and frame are the selectors' text, and decoded and drawn hold what they draw.
	section string
	frame   string
	decoded *decoded
	drawn   *drawn
	// hand is the OAM stream the preview uses, swap the palette group exchanged with the
	// first, and zoom the index of the canvas scale.
	hand int
	swap int
	zoom int
	// playing, playedAt and playedFrom drive frame playback: the frame shown counts from the
	// one the operator was looking at when playback started.
	playing    bool
	playedAt   time.Time
	playedFrom int
	split      components.Sidebar
	// query filters the list; rows and picked hold its own selection and scroll.
	query  string
	rows   binding.Cursor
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
	name    string
	nameID  int
	nameErr bool
	// payloadValues holds the five payload addresses of the row shown, and payloadID records
	// which row they were filled from.
	payloadValues [animation.PayloadCount]value
	payloadID     int
	// spRows holds one editable row per class list row shown, keyed by class and offset, and
	// spKey names the reading the rows were filled from.
	spRows map[string]*spRow
	spKey  string
	// detailTab switches the lower panel between class assignments and raw payload pointers.
	detailTab int
}

// value is one typed field: the text, and whether the draft refused it.
type value struct {
	text    string
	invalid bool
}

func New(state *editor.State) *Page {
	return &Page{
		state:     state,
		openID:    -1,
		nameID:    -1,
		payloadID: -1,
		zoom:      1,
	}
}

// Open selects a row, so a claim on an animation lands where it can be read.
func (p *Page) Open(id int) {
	p.openID = max(id, 0)
	p.read = nil
}

// NavState reports the selected battle animation and inspector tab for
// workspace breadcrumbs and Back/Forward history.
func (p *Page) NavState() components.NavState {
	if p.read == nil || p.record < 0 || p.record >= len(p.read.list.Records) {
		return components.NavState{}
	}
	rec := p.read.list.Records[p.record]
	recID := rec.ID
	tab := p.detailTab
	label := fmt.Sprintf("%03X", rec.ID)
	if strings.TrimSpace(rec.Name) != "" {
		label = fmt.Sprintf("%03X · %s", rec.ID, rec.Name)
	}
	return components.NavState{
		Key: fmt.Sprintf("anim/%d/%d", recID, tab),
		Crumbs: []components.NavCrumb{
			{
				Label: label,
			},
		},
		Restore: func() {
			p.Open(recID)
			p.detailTab = tab
		},
	}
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
		p.spRows = make(map[string]*spRow)
		p.nameID = -1
		p.payloadID = -1
	}
	return p.draft
}

// Deactivate pauses frame playback when leaving the animation page.
func (p *Page) Deactivate() {
	p.playing = false
}

func (p *Page) Reset() {
	p.read = nil
	p.decoded = nil
	p.drawn = nil
	p.playing = false
	p.playedAt = time.Time{}
	p.playedFrom = 0
	p.hand = 0
	p.swap = 0
	p.zoom = 1
	p.openID = -1
	p.nameID = -1
	p.nameErr = false
	p.payloadID = -1
	p.picked = 0
	p.record = 0
	p.section = ""
	p.frame = ""
	p.query = ""
	p.detailTab = 0
}

// reading returns the list for the current revision, reading it once per revision.
func (p *Page) reading() *reading {
	revision := p.state.Session.Document.State().Revision
	if p.read != nil && p.read.revision == revision {
		return p.read
	}
	data := p.state.Session.Document.Snapshot().Data
	read := &reading{
		revision: revision,
		users:    make(map[int][]game.AnimationUser),
	}
	read.list, read.err = p.state.Session.AnimationList(data)
	for _, record := range read.list.Records {
		read.users[record.ID] = p.state.Session.AnimationUsers(data, record.ID)
	}
	read.sharing = read.list.Sharing(data)
	p.read = read
	return read
}

func (p *Page) View() {
	read := p.reading()
	if read.err != nil {
		ui.Column().
			Key("animation-error").
			Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12, 16)).
			Children(func() {
				ui.Text(locales.AnimationNoList()).
					Style(style.TextColor(style.Palette.TextMuted))
				ui.Text(components.ErrorText(read.err)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
			})
		return
	}
	if p.openID >= 0 {
		p.record = min(p.openID, len(read.list.Records)-1)
		p.openID = -1
		p.read = read
	}
	p.split.Render(
		p.state,
		components.SidebarWide,
		func() {
			p.index(read)
		},
		func() {
			p.detail(read)
		},
	)
}

// index lists the rows the table holds, filtered by name or number.
func (p *Page) index(read *reading) {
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
	ui.Column().
		Key("animation-index").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0), style.Padding(12), style.Gap(8)).
		Children(func() {
			components.TextDraft(
				p.state,
				binding.Text(&p.query, ui.SearchField).
					Placeholder(locales.Search()).Key("animation-search").
					Label(locales.Search()).
					Style(style.MinWidth(0), style.NoShrink(true)).
					Disabled(p.state.Busy),
			)
			if len(visible) == 0 {
				p.picked = -1
				ui.Text(locales.AnimationNoMatch()).
					Style(style.TextColor(style.Palette.TextMuted))
				components.RecordCount(0)
				return
			}
			p.picked = indexOf(visible, p.record)
			if p.picked >= 0 && p.picked < len(visible) {
				p.record = visible[p.picked]
			}
			p.rows.Selected = &p.picked
			p.rows.Key = func(index int) any {
				return visible[index]
			}
			binding.Rows(&p.rows, len(visible), func(index int, row ui.ListRow) {
				record := records[visible[index]]
				ui.Row().
					Style(style.Padding(2, 10), style.Gap(8), style.Align(style.Center)).
					Children(func() {
						components.TableCellNumber(
							fmt.Sprintf("%03d", record.ID),
						).Style(style.Width(44)).Style(style.NoShrink(true))
						name := record.Name
						if name == "" {
							name = locales.AnimationUnnamed()
						}
						cell := components.TableCell(name).
							Style(style.Grow(1)).
							Style(style.MinWidth(0))
						if record.Err != nil && !ui.Untrack(row.Selected) {
							cell.Style(style.TextColor(style.Palette.Danger))
						}
						used := len(read.users[record.ID])
						components.TableCellNumber(strconv.Itoa(used)).
							Style(style.Width(36)).
							Style(style.NoShrink(true)).
							Style(style.TextAlign(style.End)).
							Tooltip(locales.AnimationUsedBy())
					})
			}).
				OnChange(func() {
					if p.picked >= 0 && p.picked < len(visible) {
						p.record = visible[p.picked]
					}
				})
			components.RecordCount(len(visible))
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

// detail leads with the selected animation's header and live frame preview, then
// groups class assignments and raw payload pointers into clear lower tabs.
func (p *Page) detail(read *reading) {
	record, ok := read.list.Record(p.record)
	if !ok {
		components.EmptyPane(locales.AnimationNoMatch())
		return
	}
	available := components.ContentWidth(p.state, p.split.Width(), 32)
	ui.Column().
		Key("animation-detail-shell").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0)).
		Children(func() {
			p.header(read, record)
			binding.ScrollView("animation-detail").
				Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Padding(16), style.Gap(14)).
				Children(func() {
					p.importReview()
					components.SplitPane(
						available,
						components.SplitPaneOptions{
							Breakpoint:        920,
							PrimaryRatio:      0.54,
							PrimaryMinWidth:   440,
							PrimaryMaxWidth:   620,
							SecondaryMinWidth: 360,
							Gap:               20,
						},
						func(_ float32) {
							p.canvas(record)
						},
						func(_ float32) {
							ui.Column().
								Key("animation-lower").
								Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(10)).
								Children(func() {
									binding.Tabs(&p.detailTab, locales.AnimationTabClasses(),
										locales.AnimationTabData(),
									).
										Key("animation-detail-tabs").
										Style(style.NoShrink(true))
									if p.detailTab == 0 {
										p.users(read, record)
									} else {
										p.payloads(read, record)
									}
								})
						},
					)
				}).
				Key("animation-rows").
				Style(style.Grow(1), style.MinHeight(0))
			ui.Column().Key("animation-review-dock").
				Style(style.NoShrink(true), style.Padding(0, 16, 12, 16)).
				Children(func() {
					p.review()
				})
		})
}

func (p *Page) header(read *reading, record animation.Record) {
	draft := p.draftNow()
	shared := len(read.sharing[record.ID]) > 0
	status, statusAccent := "", style.Color{}
	if shared {
		status, statusAccent = locales.AnimationSharedBadge(), style.Palette.Warning
	}
	ui.Column().Key("animation-header-wrap").
		Style(style.NoShrink(true), style.Padding(12, 16, 0, 16)).
		Children(func() {
			components.PageHeader(components.PageHeaderOptions{
				ID:           fmt.Sprintf("#%03d", record.ID),
				Status:       status,
				StatusAccent: statusAccent,
				Leading: func() {
					p.nameField(read, record)
					ui.Textf("0x%06X", record.At).
						Style(style.FontSize(components.FontCaption), style.Font("monospace"), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
				},
				Actions: func() {
					if shared {
						ui.Button(locales.AnimationMakeIndependent()).
							Key("animation-independent").
							Tooltip(locales.AnimationMakeIndependentHint()).
							Disabled(p.state.Busy || draft == nil).
							OnClick(binding.Action(func() {
								p.plan, p.err = nil, nil
								if err := draft.Independent(
									record.ID,
								); err != nil {
									p.err = err
								}
							}))
					}
					ui.PopoverMenuButton(
						locales.AnimationFiles(),
						func(menu *ui.Menu) {
							menu.Item(locales.AnimationExportGif()).
								Tooltip(locales.AnimationExportGifHint()).
								Disabled(p.state.Busy || p.ExportGIF == nil).
								OnClick(binding.Action(func() {
									p.exportGIF(record)
								}))
							menu.Item(locales.AnimationExportScript()).
								Tooltip(locales.AnimationExportScriptHint()).
								Disabled(p.state.Busy || p.ExportScript == nil).
								OnClick(binding.Action(func() {
									p.exportScript(record)
								}))
							menu.Item(locales.AnimationExportStream()).
								Tooltip(locales.AnimationExportStreamHint()).
								Disabled(p.state.Busy || p.ExportSerialize == nil).
								OnClick(binding.Action(func() {
									p.exportSerialize(record)
								}))
							menu.Item(locales.AnimationExportDump()).
								Tooltip(locales.AnimationExportDumpHint()).
								Disabled(p.state.Busy || p.ExportDump == nil).
								OnClick(binding.Action(func() {
									p.exportDump(record)
								}))
							menu.Separator()
							menu.Item(locales.AnimationImportScript()).
								Tooltip(locales.AnimationImportScriptHint()).
								Disabled(p.state.Busy || p.ChooseText == nil).
								OnClick(binding.Action(func() {
									p.chooseText(record)
								}))
							menu.Item(locales.AnimationImportStream()).
								Tooltip(locales.AnimationImportStreamHint()).
								Disabled(p.state.Busy || p.ChooseStream == nil).
								OnClick(binding.Action(func() {
									p.chooseStream(record)
								}))
						},
					).Key("animation-files").
						Style(style.NoShrink(true)).Disabled(p.state.Busy)
				},
			})
		})
}

// nameField edits the twelve-byte name the record holds. The draft is the authority: a name
// the field cannot carry is shown as invalid rather than silently dropped.
func (p *Page) nameField(
	read *reading,
	record animation.Record,
) {
	draft := p.draftNow()
	if draft == nil {
		ui.Text(components.ErrorText(p.err)).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
		return
	}
	if p.nameID != record.ID {
		p.nameID = record.ID
		p.nameErr = false
		p.name = record.Name
		for _, row := range draft.Records() {
			if row.ID == record.ID {
				p.name = row.Name
				break
			}
		}
	}
	input := components.TextDraft(
		p.state,
		binding.Text(&p.name, ui.TextInput).
			Placeholder(locales.AnimationUnnamed()).Key("animation-name").
			Style(style.Width(220), style.MaxWidth(style.Percent(
				100)), style.Font("monospace")).Label(locales.AnimationName()).
			Disabled(p.state.Busy),
	)
	if p.nameErr {
		input.Error(locales.GameInvalidValue())
	}
	input.OnChange(func() {
		p.plan = nil
		p.err = nil
		if err := draft.SetName(
			record.ID,
			strings.TrimSpace(p.name),
		); err != nil {
			p.err = err
			p.nameErr = true
		} else {
			p.nameErr = false
		}
	})
}

// discardDraft drops pending edits on the current animation draft.
func (p *Page) discardDraft() {
	p.draft, p.plan, p.err = nil, nil, nil
	p.nameID, p.payloadID = -1, -1
	p.nameErr = false
	p.spKey, p.spRows = "", nil
}

// review shows what the draft holds and offers the preview, apply and discard steps.
func (p *Page) review() {
	draft := p.draft
	if draft == nil {
		return
	}
	modified := draft.Modified()
	if !modified && p.plan == nil && p.err == nil {
		return
	}
	components.ReviewSurface().Children(func() {
		if p.err != nil {
			ui.Text(components.ErrorText(p.err)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
		}
		if p.plan != nil {
			stale := !p.plan.Current(p.state.Session.Animations)
			if stale {
				components.NoticeBanner(
					style.Palette.Danger,
					locales.DraftReviewStale(),
				)
			}
			for _, copied := range p.plan.Copies() {
				ui.Text(locales.AnimationIndependent(
					copied.ID,
					copied.Payloads,
					copied.Bytes,
				)).Style(style.FontSize(components.FontCaption))
			}
			for _, change := range p.plan.PayloadChanges() {
				if change.Copied {
					continue
				}
				ui.Text(locales.AnimationPayloadChange(
					strconv.Itoa(change.ID),
					strconv.Itoa(int(change.Payload)),
					fmt.Sprintf("0x%06X", change.Before),
					fmt.Sprintf("0x%06X", change.After),
				)).Style(style.FontSize(components.FontCaption))
			}
			for _, change := range p.plan.Changes() {
				ui.Text(locales.AnimationNameChange(
					strconv.Itoa(change.ID),
					change.Before,
					change.After,
				)).Style(style.FontSize(components.FontCaption))
			}
			for _, change := range p.plan.SPChanges() {
				copied := ""
				if change.Copied {
					copied = locales.AnimationSpCopied()
				}
				ui.Text(locales.AnimationSpChange(
					change.Class,
					change.Index,
					change.Before.Animation,
					change.After.Animation,
					copied,
				)).Style(style.FontSize(components.FontCaption))
				if change.Before.Value == change.After.Value &&
					change.Before.Selector == change.After.Selector {
					continue
				}
				ui.Text(locales.AnimationSpSelectChange(
					change.Class,
					change.Index,
					p.selectorLabel(change.Before),
					p.selectorLabel(change.After),
				)).Style(style.FontSize(components.FontCaption))
			}
			ui.Row().
				Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
				Children(func() {
					ui.PrimaryButton(locales.AnimationApply()).
						Key("animation-apply").
						Disabled(p.state.Busy || stale).
						OnClick(binding.Action(func() {
							p.applyPlan()
						}))
					ui.Button(locales.DraftReviewEdit()).Key("animation-edit").
						Disabled(p.state.Busy || stale).
						OnClick(binding.Action(func() {
							p.plan = nil
						}))
					ui.Button(locales.DeployReload()).Key("animation-discard").
						Disabled(p.state.Busy).
						OnClick(binding.Action(p.discardDraft))
				})
			return
		}
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				if modified {
					ui.Button(locales.AnimationPreview()).
						Key("animation-preview").
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							p.buildPlan()
						}))
				}
				ui.Button(locales.DeployReload()).Key("animation-discard").
					Disabled(p.state.Busy).
					OnClick(binding.Action(p.discardDraft))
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
	if err := p.state.ApplyDraft(func() error {
		return p.state.Session.Animations.Apply(plan)
	}); err != nil {
		p.err = err
		return
	}

	p.state.Session.Refresh()
	p.draft, p.plan = nil, nil
	p.read = nil
	p.nameID = -1
	p.nameErr = false
	p.payloadID = -1
	p.record = record
	p.openID = record
}

// payloads lists what the row names: the section table and the three compressed streams,
// each with the bytes it occupies and an address the operator can point elsewhere.
func (p *Page) payloads(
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
	p.sharing(read, record, labels)
	binding.Table(nil, []ui.TableColumn{
		{
			ID:       "payload",
			Title:    locales.AnimationPayload(),
			MinWidth: 104,
		},
		{
			ID:    "address",
			Title: locales.AnimationAddress(),
			Width: 116,
		},
		{
			ID:    "bytes",
			Title: locales.AnimationBytes(),
			Width: 70,
			Align: style.End,
		},
	}, animation.PayloadCount, func(row, column int) {
		// #nosec G115 -- the table has exactly as many rows as there are payloads.
		payload := animation.Payload(row)
		entry := payloadValue(record, payload)
		switch column {
		case 0:
			components.TableCell(labels[row])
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
			input := components.TextDraft(
				p.state,
				binding.Text(&state.text, ui.TextInput).Key(row).
					Label(locales.AnimationAddress()).
					Style(style.Font("monospace")).
					Disabled(p.state.Busy),
			)
			if state.invalid || address < 0 || size <= 0 {
				input.Error(locales.GameInvalidValue())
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
			components.TableCellNumber(strconv.Itoa(streamSize(data, entry)))
		}
	}).Key("animation-payloads").
		Style(style.NoShrink(true), style.Height(float32((animation.PayloadCount+1)*30)))
	_ = read
}

// sharing reports which of the row's bytes another record also names, which is the state the
// independence step changes and the reason a write to them is refused. A record alone keeps one
// muted line, so the answer is never a blank space.
func (p *Page) sharing(
	read *reading,
	record animation.Record,
	labels [animation.PayloadCount]string,
) {
	shared := read.sharing[record.ID]
	if len(shared) == 0 {
		return
	}
	ui.Column().
		Key("animation-sharing").
		Style(style.NoShrink(true), style.Gap(2)).
		Children(func() {
			ui.Text(locales.AnimationSharedPayloads()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			for _, one := range shared {
				name := locales.AnimationTileSheet()
				if !one.Sheet {
					name = labels[one.Payload]
				}
				ui.Text(locales.AnimationSharedLine(
					name,
					fmt.Sprintf("0x%06X", one.At),
					recordList(one.Records),
				)).Style(style.FontSize(components.FontCaption))
			}
		})
}

// recordList names the rows that share one payload, as the numbered cells the list shows.
func recordList(records []int) string {
	names := make([]string, 0, len(records))
	for _, record := range records {
		names = append(names, fmt.Sprintf("#%03d", record))
	}
	return strings.Join(names, ", ")
}

// exportScript hands one record to the window as the pinned editor's text format. Rendering
// happens on this thread, inside the callback the window calls once it knows the base name; the
// images have to carry that name because the script refers to them by it.
func (p *Page) exportScript(record animation.Record) {
	if p.ExportScript == nil {
		return
	}
	p.ExportScript(
		p.exportName(record)+".txt",
		func(chosen string) ([]byte, []NamedFile, error) {
			data := p.state.Session.Document.Snapshot().Data
			exported, err := animation.ExportText(data, record, chosen)
			if err != nil {
				return nil, nil, err
			}
			return exported.Script, namedImages(exported.Frames), nil
		},
	)
}

// namedImages turns the images an export wrote into the files that go beside it.
func namedImages(images []animation.FrameImage) []NamedFile {
	files := make([]NamedFile, 0, len(images))
	for _, image := range images {
		files = append(files, NamedFile{
			Name:    image.Name,
			Content: image.PNG,
		})
	}
	return files
}

// exportSerialize writes one record as the pinned editor's serialized form: the stream the operator
// names, and the frame dump and sheets beside it.
func (p *Page) exportSerialize(record animation.Record) {
	if p.ExportSerialize == nil {
		return
	}
	p.ExportSerialize(
		p.exportName(record)+".bin",
		func(chosen string) ([]byte, []NamedFile, error) {
			data := p.state.Session.Document.Snapshot().Data
			exported, err := animation.ExportSerialize(data, record, chosen)
			if err != nil {
				return nil, nil, err
			}
			files := []NamedFile{
				{
					Name:    chosen + " Frame Data.dmp",
					Content: exported.FrameData,
				},
			}
			for _, sheet := range exported.Sheets {
				files = append(files, NamedFile{
					Name:    sheet.Name,
					Content: sheet.PNG,
				})
			}
			return exported.Stream, files, nil
		},
	)
}

// exportGIF writes one record as an animated GIF of every section, which is how the pinned editor
// shows an animation outside the ROM.
func (p *Page) exportGIF(record animation.Record) {
	if p.ExportGIF == nil {
		return
	}
	p.ExportGIF(
		p.exportName(record)+".gif",
		func(string) ([]byte, []NamedFile, error) {
			data := p.state.Session.Document.Snapshot().Data
			encoded, err := animation.ExportGIF(data, record)
			return encoded, nil, err
		},
	)
}

// exportDump writes one record in every form the pinned editor offers at once: the GIF, the
// serialized set, and the text form. The pinned editor writes two text files, one with its comments
// and one without; this exporter never writes comments, so there is one.
func (p *Page) exportDump(record animation.Record) {
	if p.ExportDump == nil {
		return
	}
	p.ExportDump(
		p.exportName(record)+".gif",
		func(chosen string) ([]byte, []NamedFile, error) {
			data := p.state.Session.Document.Snapshot().Data
			base := strings.TrimSuffix(chosen, ".gif")
			pictures, err := animation.ExportGIF(data, record)
			if err != nil {
				return nil, nil, err
			}
			serialized, err := animation.ExportSerialize(data, record, base)
			if err != nil {
				return nil, nil, err
			}
			text, err := animation.ExportText(data, record, base)
			if err != nil {
				return nil, nil, err
			}
			files := []NamedFile{
				{
					Name:    base + " Frame Data.dmp",
					Content: serialized.FrameData,
				},
				{
					Name:    base + ".bin",
					Content: serialized.Stream,
				},
				{
					Name:    base + ".txt",
					Content: text.Script,
				},
			}
			for _, sheet := range serialized.Sheets {
				files = append(files, NamedFile{
					Name:    sheet.Name,
					Content: sheet.PNG,
				})
			}
			files = append(files, namedImages(text.Frames)...)
			return pictures, files, nil
		},
	)
}

// exportName is the base name the exports suggest: the record's own name when it has one.
func (p *Page) exportName(record animation.Record) string {
	base := strings.TrimSpace(record.Name)
	if base == "" {
		return fmt.Sprintf("animation_%03d", record.ID)
	}
	return base
}

// chooseStream asks the window for a serialized animation and turns what it read into a review. The
// import appends its payloads, so nothing the record names now is overwritten.
func (p *Page) chooseStream(record animation.Record) {
	if p.ChooseStream == nil {
		return
	}
	p.importPlan, p.importErr, p.importName = nil, nil, ""
	p.ChooseStream(func(file animation.SerializedFile, name string, err error) {
		p.importName = name
		if err != nil {
			p.importErr = err
			return
		}
		p.importPlan, p.importErr = p.state.Session.Animations.ImportSerialized(
			record.ID,
			file,
		)
		p.state.Report("editor.operation", p.importErr)
	})
}

// chooseText asks the window for a text-form animation and turns what it read into a review. The
// script is parsed here rather than in the window: the format is the domain's.
func (p *Page) chooseText(record animation.Record) {
	if p.ChooseText == nil {
		return
	}
	p.importPlan, p.importErr, p.importName = nil, nil, ""
	p.ChooseText(
		func(content []byte, images map[string][]byte, name string, err error) {
			p.importName = name
			if err != nil {
				p.importErr = err
				return
			}
			script, err := animation.ParseText(content)
			if err != nil {
				p.importErr = err
				return
			}
			p.importPlan, p.importErr = p.state.Session.Animations.ImportText(
				record.ID,
				animation.TextFile{
					Script: script,
					Images: images,
				},
			)
			p.state.Report("editor.operation", p.importErr)
		},
	)
}

// importReview shows what a chosen serialized animation would write and offers the apply step.
func (p *Page) importReview() {
	if p.importPlan == nil && p.importErr == nil {
		return
	}
	components.ReviewSurface().Children(func() {
		ui.Text(locales.AnimationImportReview(p.importName)).
			Style(style.FontSize(components.FontCaption), style.FontWeight(600))
		if p.importErr != nil {
			ui.Text(components.ErrorText(p.importErr)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
		}
		if p.importPlan != nil {
			stale := !p.importPlan.Current(p.state.Session.Animations)
			if stale {
				components.NoticeBanner(
					style.Palette.Danger,
					locales.DraftReviewStale(),
				)
			}
			for _, change := range p.importPlan.PayloadChanges() {
				ui.Text(locales.AnimationPayloadChange(
					strconv.Itoa(change.ID),
					strconv.Itoa(int(change.Payload)),
					fmt.Sprintf("0x%06X", change.Before),
					fmt.Sprintf("0x%06X", change.After),
				)).Style(style.FontSize(components.FontCaption))
			}
		}
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				ui.PrimaryButton(locales.AnimationApply()).
					Key("animation-import-apply").
					Disabled(p.state.Busy || p.importPlan == nil ||
						!p.importPlan.Current(p.state.Session.Animations)).
					OnClick(binding.Action(func() {
						p.applyImport()
					}))
				ui.Button(locales.AnimationImportCancel()).
					Key("animation-import-cancel").
					Disabled(p.state.Busy).
					OnClick(binding.Action(func() {
						p.importPlan, p.importErr, p.importName = nil, nil, ""
					}))
			})
	})
}

// applyImport commits the reviewed import as one history entry.
func (p *Page) applyImport() {
	plan, record := p.importPlan, p.record
	p.importErr = nil
	if err := p.state.ApplyDraft(func() error {
		return p.state.Session.Animations.Apply(plan)
	}); err != nil {
		p.importErr = err
		return
	}

	p.state.Session.Refresh()
	p.importPlan, p.importName = nil, ""
	p.draft, p.plan = nil, nil
	p.read = nil
	p.nameID = -1
	p.nameErr = false
	p.payloadID = -1
	p.record = record
	p.openID = record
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
		p.payloadValues[payload] = value{
			text: fmt.Sprintf("0x%06X", at),
		}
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

// spRow is one list row as the operator edits it: what selects the animation, the value
// that selector is read as, and which animation it selects. A field the draft refused stays
// as typed and is marked, so a slip is visible rather than silently dropped.
type spRow struct {
	selector      string
	selectorLabel string
	value         string
	animation     string
	// bad marks the fields the input or the draft refused.
	bad [3]bool
}

// users lists the class rows that select this animation, with what selects it and which
// fields of those rows the draft can change.
func (p *Page) users(read *reading, record animation.Record) {
	users := read.users[record.ID]
	ui.Column().
		Key("animation-users").
		Style(style.NoShrink(true), style.Gap(4)).
		Children(func() {
			ui.Text(locales.AnimationUsers()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			if len(users) == 0 {
				ui.Text(locales.AnimationNoUsers()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
				return
			}
			draft := p.draftNow()
			p.loadUserValues(read, record)
			binding.Table(nil, []ui.TableColumn{
				{
					ID:       "class",
					Title:    locales.AnimationClass(),
					MinWidth: 88,
				},
				{
					ID:    "selector",
					Title: locales.AnimationSelection(),
					Width: 132,
				},
				{
					ID:       "value",
					Title:    locales.AnimationSelectedValue(),
					MinWidth: 120,
				},
				{
					ID:    "animation",
					Title: locales.AnimationNumber(),
					Width: 84,
				},
				{
					ID:    "offset",
					Title: locales.AnimationAddress(),
					Width: 96,
				},
			}, len(users), func(row, column int) {
				user := users[row]
				state := p.rowFor(user)
				switch column {
				case 0:
					name := user.Name
					if name == "" {
						name = fmt.Sprintf("#%03d", user.Class)
					}
					components.TableCell(name)
				case 1:
					p.selectorCell(draft, user, state)
				case 2:
					p.valueCell(draft, user, state)
				case 3:
					input := components.TextDraft(
						p.state,
						binding.Text(&state.animation, ui.TextInput).
							Key("animation-number").
							Label(locales.AnimationNumber()).
							Style(style.FontFeatures("tnum"), style.TextAlign(style.End)).
							Disabled(p.state.Busy).
							OnChange(func() {
								p.applyRow(draft, user, state)
							}),
					)
					if state.bad[2] {
						input.Style(style.TextColor(style.Palette.Danger))
					}
				case 4:
					components.TableCell(
						fmt.Sprintf("0x%06X", user.Entry.At),
					).Style(style.Font("monospace"))
				}
			}).Key("animation-user-rows").
				Style(style.NoShrink(true), style.Height(float32(min(220, (len(users)+1)*30))))
		})
}

// selectorCell offers the two selectors the engine reads: an item, or a weapon type. A row
// holding any other byte keeps it in the list, so choosing again is a deliberate act.
func (p *Page) selectorCell(
	draft *animation.Draft,
	user game.AnimationUser,
	state *spRow,
) {
	labels := []string{locales.AnimationSelectorItem(), locales.WeaponType()}
	if user.Entry.Selector != 0 && user.Entry.Selector != 1 {
		labels = append(
			labels,
			locales.AnimationSelectUnknown(
				strconv.Itoa(user.Entry.Selector),
			),
		)
	}
	want := selectorOptionLabel(state.selector, labels)
	if !slices.Contains(labels, state.selectorLabel) ||
		state.selectorLabel != want {
		state.selectorLabel = want
	}
	binding.Choice(&state.selectorLabel, labels).Key("animation-selector").
		Label(locales.AnimationSelector()).
		Style(style.Height(26)).
		Disabled(p.state.Busy).
		OnChange(func() {
			index := slices.Index(labels, state.selectorLabel)
			if index < 0 {
				return
			}
			if index > 1 {
				state.selector = strconv.Itoa(user.Entry.Selector)
			} else {
				state.selector = strconv.Itoa(index)
			}
			p.applyRow(draft, user, state)
		})
}

func selectorOptionLabel(raw string, labels []string) string {
	switch raw {
	case "0":
		return labels[0]
	case "1":
		return labels[1]
	default:
		if len(labels) > 2 {
			return labels[2]
		}
		return labels[0]
	}
}

// valueCell edits the item or weapon type the selector reads, and names it when the image
// holds that entry.
func (p *Page) valueCell(
	draft *animation.Draft,
	user game.AnimationUser,
	state *spRow,
) {
	ui.Row().Key("animation-value").
		Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).
		Children(func() {
			input := components.TextDraft(
				p.state,
				binding.Text(&state.value, ui.TextInput).
					Key("animation-value-input").
					Style(style.Width(48), style.NoShrink(true), style.FontFeatures("tnum"), style.TextAlign(style.End)).
					Label(locales.AnimationSelectedValueField()).
					Disabled(p.state.Busy).
					OnChange(func() {
						p.applyRow(draft, user, state)
					}),
			)
			if state.bad[1] {
				input.Error(locales.GameInvalidValue())
			}
			selectorValue, ok := parseByte(state.selector)
			if !ok {
				selectorValue = user.Entry.Selector
			}
			itemOrType, ok := parseByte(state.value)
			if !ok {
				itemOrType = user.Entry.Value
			}
			name := p.selectorName(selectorValue, itemOrType)
			if name == "" {
				return
			}
			ui.Text(name).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.MinWidth(0), style.Grow(1)).
				Tooltip(name)
		})
}

// applyRow writes the three fields of one row. A field the operator mistyped keeps the value
// the row holds, so the rest of the typing still reaches the draft.
func (p *Page) applyRow(
	draft *animation.Draft,
	user game.AnimationUser,
	state *spRow,
) {
	p.plan, p.err = nil, nil
	state.bad = [3]bool{}
	selector, selectorOK := parseByte(state.selector)
	value, valueOK := parseByte(state.value)
	animation, animationOK := parseAnimation(state.animation)
	state.bad[0] = !selectorOK
	state.bad[1] = !valueOK
	state.bad[2] = !animationOK
	held := user.Entry
	if !selectorOK {
		selector = held.Selector
	}
	if !valueOK {
		value = held.Value
	}
	if !animationOK {
		animation = held.Animation
	}
	if draft == nil {
		return
	}
	index := p.entryIndex(draft, user)
	if index < 0 || draft.SetSPEntry(
		user.Class,
		index,
		value,
		selector,
		animation,
	) != nil {
		state.bad = [3]bool{true, true, true}
	}
}

// parseByte reads one byte-wide field.
func parseByte(text string) (int, bool) {
	value, err := strconv.ParseUint(strings.TrimSpace(text), 10, 8)
	// #nosec G115 -- eight bits fit an int.
	return int(value), err == nil
}

// parseAnimation reads one row's animation number, which the list stores in a halfword.
func parseAnimation(text string) (int, bool) {
	value, err := strconv.ParseUint(strings.TrimSpace(text), 10, 16)
	// #nosec G115 -- sixteen bits fit an int.
	return int(value), err == nil
}

// canvas draws the selected frame and offers what the record holds: the mode and frame, the
// OAM stream, the palette group exchanged with the first, the canvas scale and playback. A
// row whose payloads do not decode says so instead of showing an empty canvas that looks
// like a real frame.
func (p *Page) canvas(record animation.Record) {
	c := ui.Current()
	held := p.decode(record)
	if held.err != nil {
		ui.Column().
			Key("animation-canvas-error").
			Style(style.NoShrink(true), style.Gap(4)).
			Children(func() {
				ui.Text(locales.AnimationRenderFailed()).
					Style(style.TextColor(style.Palette.TextMuted))
				ui.Text(components.ErrorText(held.err)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
			})
		return
	}
	sections := held.renderer.Sections()
	modes := make([]string, 0, len(sections))
	for _, section := range sections {
		modes = append(modes, modeOptionLabel(section.Index))
	}
	p.advance(framesOf(sections, selectedMode(p.section)))
	view := p.view(sections)
	snapshot := p.drawView(view)
	t := ui.Untrack(c.Theme)
	ui.Column().
		Key("animation-canvas").
		Style(style.NoShrink(true), style.Gap(10)).
		Children(func() {
			p.controls(modes, framesOf(sections, view.Mode))
			if snapshot.err != nil {
				ui.Text(locales.AnimationFrameMissing()).
					Style(style.TextColor(style.Palette.TextMuted))
				ui.Text(components.ErrorText(snapshot.err)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
				return
			}
			scale := float32(p.zoom + 1)
			ui.Box().Key("animation-stage").
				Style(style.AlignSelf(style.Start), style.MaxWidth(style.Percent(
					100,
				)), style.Padding(10), style.Background(components.StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius), style.NoShrink(true)).
				Children(func() {
					ui.ScrollView().
						Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.MaxWidth(style.Percent(
							100)), style.NoShrink(true)).
						Key("animation-viewport").
						Children(func() {
							ui.Image(
								snapshot.bitmap,
							).Key("animation-image").
								Style(style.Width(animation.CanvasWidth*scale), style.Height(animation.CanvasHeight*scale), style.NoShrink(true)).
								Label(locales.AnimationCanvas())
						})
				})
			p.budget(snapshot.drawing)
		})
}

func modeOptionLabel(mode int) string {
	names := [...]func() string{
		locales.AnimationMode0,
		locales.AnimationMode1,
		locales.AnimationMode2,
		locales.AnimationMode3,
		locales.AnimationMode4,
		locales.AnimationMode5,
		locales.AnimationMode6,
		locales.AnimationMode7,
		locales.AnimationMode8,
		locales.AnimationMode9,
		locales.AnimationMode10,
		locales.AnimationMode11,
	}
	if mode >= 0 && mode < len(names) {
		return fmt.Sprintf("%d · %s", mode, names[mode]())
	}
	return strconv.Itoa(mode)
}

// controls offers the selectors the drawing reads: the mode, the frame, playback,
// which OAM stream places the sprites, palette group swap and canvas scale.
func (p *Page) controls(modes []string, frames []int) {
	labels := make([]string, 0, len(frames))
	for _, frame := range frames {
		labels = append(labels, strconv.Itoa(frame))
	}
	stepFrame := func(delta int) {
		if len(labels) == 0 {
			return
		}
		p.playing = false
		index := max(slices.Index(labels, p.frame), 0)
		index = (index + delta + len(labels)) % len(labels)
		p.frame = labels[index]
	}
	components.CanvasToolbar(
		func() {
			binding.Choice(&p.section, modes).Key("animation-mode-select").
				Style(style.Width(180), style.MaxWidth(style.Percent(
					100))).
				Label(locales.AnimationMode()).
				Tooltip(locales.AnimationMode()).
				Disabled(p.state.Busy)
		},
		func() {
			components.ActionButton(
				icons.Lucide.ChevronLeft(),
				locales.AnimationFrameIndex(),
			).
				Disabled(p.state.Busy || len(labels) <= 1).
				OnClick(binding.Action(func() {
					stepFrame(-1)
				}))
			binding.Choice(&p.frame, labels).Key("animation-frame-select").
				Style(style.Width(68)).
				Label(locales.AnimationFrameIndex()).
				Tooltip(locales.AnimationFrameIndex()).
				Disabled(p.state.Busy || p.playing)
			components.ActionButton(
				icons.Lucide.ChevronRight(),
				locales.AnimationFrameIndex(),
			).
				Disabled(p.state.Busy || len(labels) <= 1).
				OnClick(binding.Action(func() {
					stepFrame(1)
				}))
			playIcon := icons.Lucide.Play()
			playLabel := locales.AnimationPlay()
			if p.playing {
				playIcon = icons.Lucide.Pause()
				playLabel = locales.AnimationPause()
			}
			components.ActionButton(
				playIcon,
				playLabel,
			).
				Tooltip(locales.AnimationPlayHint()).
				Disabled(p.state.Busy || len(frames) == 0).
				OnClick(binding.Action(func() {
					p.playing = !p.playing
					p.rewind()
				}))
		},
		func() {
			binding.Segmented(&p.hand, locales.AnimationHandRight(),
				locales.AnimationHandLeft(),
			).Key("animation-hand").
				Label(locales.AnimationHand()).
				Tooltip(locales.AnimationPosition())
		},
		func() {
			binding.Segmented(&p.swap, locales.AnimationExchangeNone(),
				"1",
				"2",
				"3",
			).Key("animation-swap").
				Label(locales.AnimationPaletteExchange()).
				Tooltip(locales.AnimationPaletteGroup())
		},
		func() {
			binding.Segmented(&p.zoom, zoomLevels[:]...).Key("animation-zoom").
				Label(locales.AnimationZoom()).
				Tooltip(locales.AnimationZoom())
		},
	)
}

// rewind makes playback continue from the frame on screen rather than replay it from the
// section's first frame, which is what the switch should do when it is turned back on.
func (p *Page) rewind() {
	p.playedAt = time.Time{}
	p.playedFrom = 0
}

// advance moves the frame selector while the operator plays a section, and asks for the next
// frame so the drawing follows the clock rather than a click.
func (p *Page) advance(frames []int) {
	c := ui.Current()
	if !p.playing {
		return
	}
	if len(frames) == 0 {
		p.playing = false
		return
	}
	if p.playedAt.IsZero() {
		p.playedAt = time.Now()
		p.playedFrom = frameAt(frames, selectedFrame(p.frame))
	}
	steps := int(time.Since(p.playedAt) / playbackInterval)
	p.frame = strconv.Itoa(frames[(p.playedFrom+steps)%len(frames)])
	ui.OnCleanup(c.After(playbackInterval, binding.Changed))
}

// frameAt is where one frame number sits in a mode's list, and zero when it is not there.
func frameAt(frames []int, frame int) int {
	for index, held := range frames {
		if held == frame {
			return index
		}
	}
	return 0
}

// decode reads one record's payloads, keeping the decode while the row and the document
// revision stay the same.
func (p *Page) decode(record animation.Record) *decoded {
	revision := p.state.Session.Document.State().Revision
	if kept := p.decoded; kept != nil && kept.revision == revision &&
		kept.record == record.ID {
		return kept
	}
	data := p.state.Session.Document.Snapshot().Data
	renderer, err := animation.NewRenderer(data, record)
	p.decoded = &decoded{
		revision: revision,
		record:   record.ID,
		renderer: renderer,
		err:      err,
	}
	p.drawn = nil
	return p.decoded
}

// view turns the selectors into a drawing request, repairing a mode or frame the row does
// not hold to one it does: the selectors only offer values the row has, so a stale one comes
// from a row the operator moved away from.
func (p *Page) view(sections []animation.Section) animation.View {
	mode := selectedMode(p.section)
	chosen, ok := sectionAt(sections, mode)
	if !ok {
		if len(sections) == 0 {
			return animation.View{
				Mode:        mode,
				Hand:        p.handStream(),
				PaletteSwap: p.swap,
			}
		}
		chosen = sections[0]
		mode = chosen.Index
		p.section = modeOptionLabel(mode)
	} else {
		p.section = modeOptionLabel(mode)
	}
	frame := selectedFrame(p.frame)
	if frame >= len(chosen.Frames) {
		frame = 0
	}
	p.frame = strconv.Itoa(frame)
	return animation.View{
		Mode:        mode,
		Frame:       frame,
		Hand:        p.handStream(),
		PaletteSwap: p.swap,
	}
}

// handStream is the OAM stream the segmented control chooses. The control offers the two
// streams, so anything else falls back to the near side rather than inventing a third.
func (p *Page) handStream() animation.Direction {
	if p.hand == int(animation.LeftHand) {
		return animation.LeftHand
	}
	return animation.RightHand
}

// drawView draws one view, reusing the drawing while the view stays the same.
func (p *Page) drawView(view animation.View) *drawn {
	if kept := p.drawn; kept != nil && kept.mode == view.Mode &&
		kept.frame == view.Frame && kept.hand == view.Hand &&
		kept.swap == view.PaletteSwap {
		return kept
	}
	snapshot := &drawn{
		mode:  view.Mode,
		frame: view.Frame,
		hand:  view.Hand,
		swap:  view.PaletteSwap,
	}
	if p.decoded == nil || p.decoded.renderer == nil {
		snapshot.err = animation.ErrFrame
	} else {
		snapshot.drawing, snapshot.err = p.decoded.renderer.Draw(view)
		if snapshot.err == nil && snapshot.drawing != nil &&
			snapshot.drawing.Image != nil {
			snapshot.bitmap = ui.NewBitmap(snapshot.drawing.Image).Pixelated()
		}
	}
	p.drawn = snapshot
	return snapshot
}

// budget reports what drawing the frame cost and the two limits the pinned editor warns
// about, because an animation over either may not run in the game.
func (p *Page) budget(d *animation.Drawing) {
	ui.Column().
		Key("animation-budget").
		Style(style.NoShrink(true), style.Gap(2)).
		Children(func() {
			ui.Text(locales.AnimationBudget(d.FrameBytes, d.OAMBytes)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			if d.FrameBytes > animation.FrameDataLimit {
				ui.Text(locales.AnimationFrameOver(
					d.FrameBytes,
					animation.FrameDataLimit,
				)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Warning))
			}
			if d.OAMBytes > animation.OAMDataLimit {
				ui.Text(locales.AnimationOamOver(
					d.OAMBytes,
					animation.OAMDataLimit,
				)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Warning))
			}
			if p.decoded != nil && p.decoded.renderer != nil &&
				p.decoded.renderer.MagicMotion() {
				ui.Text(locales.AnimationCastMotion()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
			if d.Groups > 1 {
				ui.Text(locales.AnimationOverSixteen(d.Groups)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Warning))
			}
		})
}

// framesOf lists the frame numbers one mode holds.
func framesOf(sections []animation.Section, mode int) []int {
	section, ok := sectionAt(sections, mode)
	if !ok {
		return nil
	}
	frames := make([]int, 0, len(section.Frames))
	for _, frame := range section.Frames {
		frames = append(frames, frame.Index)
	}
	return frames
}

// selectedMode and selectedFrame read the selector text, defaulting to zero when it does
// not parse: the selectors only offer values the row holds.
func selectedMode(text string) int {
	text = strings.TrimSpace(text)
	if head, _, ok := strings.Cut(text, "·"); ok {
		text = strings.TrimSpace(head)
	}
	value, err := strconv.Atoi(text)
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

func sectionAt(
	sections []animation.Section,
	mode int,
) (animation.Section, bool) {
	for _, section := range sections {
		if section.Index == mode && len(section.Frames) > 0 {
			return section, true
		}
	}
	return animation.Section{}, false
}

// rowFor reads one list row's editable fields the first time it is shown, taking what the
// draft holds when the operator already changed it.
func (p *Page) rowFor(user game.AnimationUser) *spRow {
	key := fmt.Sprintf("%d/%d", user.Class, user.Entry.At)
	if state, ok := p.spRows[key]; ok {
		return state
	}
	state := &spRow{
		selector:  strconv.Itoa(user.Entry.Selector),
		value:     strconv.Itoa(user.Entry.Value),
		animation: strconv.Itoa(user.Entry.Animation),
	}
	p.spRows[key] = state
	return state
}

// loadUserValues drops the row state when the reading or the shown record changes, so a field
// never shows a value the list it came from does not hold.
func (p *Page) loadUserValues(read *reading, record animation.Record) {
	key := fmt.Sprintf("%d/%d", read.revision, record.ID)
	if p.spKey != key || p.spRows == nil {
		p.spKey = key
		p.spRows = make(map[string]*spRow)
	}
}

// selectorName names the item or weapon type a row selects, when the image holds that entry.
// A byte the engine does not read has no name, and neither does one past the table.
func (p *Page) selectorName(selector, value int) string {
	switch selector {
	case 0:
		return p.itemName(value)
	case 1:
		choices, err := p.state.Session.Records.ItemChoices("weapon_type")
		if err != nil {
			return ""
		}
		for _, choice := range choices {
			if int(choice.Value) == value {
				return locales.Label(choice.Name)
			}
		}
		return ""
	default:
		return ""
	}
}

// itemName reads one item's name from the image's item table, which is the table the pinned
// editor's item selector shows.
func (p *Page) itemName(id int) string {
	table := p.state.Session.Records.Table(records.Items)
	if table == nil {
		return ""
	}
	for _, row := range table.Rows {
		if row.ID == id {
			return row.Name
		}
	}
	return ""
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

// selectorLabel is the same row with the name the image gives the item or weapon type, which
// is what makes a review line readable rather than three numbers.
func (p *Page) selectorLabel(entry animation.SPEntry) string {
	text := selectorText(entry)
	if name := p.selectorName(entry.Selector, entry.Value); name != "" {
		return fmt.Sprintf("%s · %s", text, name)
	}
	return text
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
