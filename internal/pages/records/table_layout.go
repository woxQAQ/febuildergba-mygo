package records

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// tableOrigin keeps interpretation drafts and move reviews bound to their table.
type tableOrigin struct {
	session  *game.Session
	revision uint64
	layout   records.Layout
	manual   bool
}

func tableOriginFor(state *editor.State, table *records.Table) tableOrigin {
	return tableOrigin{
		state.Session,
		state.Session.Document.State().Revision,
		table.Layout,
		table.Manual,
	}
}

func (source tableOrigin) current(
	state *editor.State,
	table *records.Table,
) bool {
	return table != nil && source.session == state.Session &&
		source.revision == state.Session.Document.State().Revision &&
		source.layout == table.Layout &&
		source.manual == table.Manual
}

type layoutDraft struct {
	source     tableOrigin
	address    string
	stride     string
	count      string
	err        error
	manualOpen bool
	inputs     [3]ui.Handle
	moveButton ui.Handle
	move       *tableMoveReview
	growButton ui.Handle
	grow       *tableGrowReview
}

type tableMoveReview struct {
	open   bool
	source tableOrigin
	plan   *records.MovePlan
	// reuse places the payload inside bytes the session proved unused instead of
	// appending it, and evidence spells why those bytes are reusable.
	reuse    bool
	evidence string
	err      error
}

type tableGrowReview struct {
	open   bool
	source tableOrigin
	count  string
	from   int
	plan   *records.GrowPlan
	err    error
}

func (draft *layoutDraft) dirty() bool {
	return draft.address != fmt.Sprintf(
		"0x%08X",
		draft.source.layout.Address,
	) ||
		draft.stride != strconv.Itoa(draft.source.layout.Stride) ||
		draft.count != strconv.Itoa(draft.source.layout.Count)
}

func (draft *layoutDraft) read(state *editor.State, table *records.Table) {
	draft.source = tableOriginFor(state, table)
	draft.address = fmt.Sprintf("0x%08X", table.Address)
	draft.stride = strconv.Itoa(table.Stride)
	draft.count = strconv.Itoa(table.Count)
	draft.err = nil
}

func (draft *layoutDraft) parse() (records.Layout, error) {
	address, err := input.ParseAddress(draft.address)
	if err != nil {
		return records.Layout{}, err
	}
	stride, e1 := input.ParseInteger(draft.stride)
	count, e2 := input.ParseInteger(draft.count)
	if e1 != nil || e2 != nil || address%4 != 0 || stride < 4 ||
		stride > rom.MaxSize ||
		stride%4 != 0 ||
		count < 1 ||
		count > 256 {
		return records.Layout{}, edit.ErrLayout
	}
	return records.Layout{
		Address: address,
		Stride:  int(stride),
		Count:   int(count),
	}, nil
}

func (a *Page) tableLayout(c *ui.Context) {
	pane := &a.panes[a.tab]
	table := a.state.Session.Records.Table(records.Kinds[a.tab])
	if table == nil {
		return
	}
	draft := &pane.layout
	if draft.source.session == nil ||
		!draft.dirty() && !draft.source.current(a.state, table) {
		draft.read(a.state, table)
	}
	components.Footer(c).
		Gap(6).
		Label(locales.TableLayout()).
		Children(func() {
			_, parseErr := draft.parse()
			current := draft.source.current(a.state, table)
			showInputs := draft.manualOpen || table.Manual || draft.dirty()
			ui.Row(c).Wrap().Gap(12).AlignItems(ui.Center).Children(func() {
				if !showInputs {
					ui.Textf(
						c,
						"0x%08X · %d × %d B",
						table.Layout.Address,
						table.Layout.Count,
						table.Layout.Stride,
					).
						Font("monospace").
						FontSize(components.FontCaption).
						TextColor(c.Theme().TextMuted).
						Tooltip(locales.LayoutScope())
				} else {
					fields := []struct {
						label string
						value *string
						width float32
						help  string
					}{
						{
							locales.TableStartAddress(),
							&draft.address,
							118,
							locales.RomAddress(),
						},
						{
							locales.RecordSize(),
							&draft.stride,
							44,
							locales.LayoutScope(),
						},
						{
							locales.RecordCount(),
							&draft.count,
							44,
							locales.LayoutScope(),
						},
					}
					for index, field := range fields {
						ui.Row(c.Key(index)).
							Gap(6).
							AlignItems(ui.Center).
							Children(func() {
								ui.Text(c, field.label).
									FontSize(components.FontCaption).
									TextColor(c.Theme().TextMuted)
								inputField := ui.TextInput(c, field.value).
									Width(field.width).
									Height(24).
									Padding(3, 6).Bind(&draft.inputs[index]).
									Label(field.label).
									Tooltip(field.help).
									FontFeatures("tnum").TextAlign(ui.End).
									Disabled(a.state.Busy).
									OnChange(func() {
										draft.err = nil
									}).
									OnSubmit(func() {
										a.applyTableLayout(c)
									})
								if index == 0 {
									inputField.Font("monospace")
								}
								components.TextDraft(a.state, inputField)
							})
					}
				}
				ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
					mode := locales.AutomaticLayout()
					modeColor := c.Theme().TextMuted
					if table.Manual {
						mode = locales.ManualLayout()
						modeColor = c.Theme().Warning
					}
					ui.Text(c, mode).
						FontSize(components.FontCaption).
						TextColor(modeColor).
						Tooltip(locales.LayoutScope())
					if !table.Manual && !draft.dirty() {
						ui.Toggle(c.Key("manual-toggle"), &draft.manualOpen, locales.TableLayoutManualToggle()).
							FontSize(components.FontCaption).
							Tooltip(locales.LayoutScope()).
							Disabled(a.state.Busy)
					}
					if table.Manual {
						ui.Button(c, locales.ResetLayout()).
							Disabled(a.state.Busy).
							OnClick(func() {
								a.state.Session.Records.UseAutomaticLayout(
									table.Kind,
								)
								a.tableLayoutChanged()
								draft.manualOpen = false
								draft.read(
									a.state,
									a.state.Session.Records.Table(table.Kind),
								)
							})
					}
					ui.Button(c, locales.PreviewMove()).Bind(&draft.moveButton).
						Disabled(a.state.Busy || table.Manual || table.Err != nil || draft.dirty()).
						Tooltip(locales.MoveTableScope()).
						OnClick(func() {
							a.previewTableMove()
						})
					if limit := a.state.Session.Records.GrowLimit(
						table.Kind,
					); limit > 0 {
						ui.Button(c, locales.PreviewGrow()).
							Bind(&draft.growButton).
							Disabled(
								a.state.Busy || table.Manual || table.Err != nil ||
									draft.dirty() ||
									table.Count >= limit,
							).
							Tooltip(locales.GrowTableScope()).
							OnClick(func() {
								a.previewTableGrow(limit)
							})
					}
				})
				if draft.dirty() {
					ui.Row(c).Gap(8).Children(func() {
						ui.PrimaryButton(c, locales.UseLayout()).
							Disabled(a.state.Busy || !current || parseErr != nil).
							Tooltip(locales.LayoutPendingScope()).
							OnClick(func() {
								a.applyTableLayout(c)
							})
						ui.Button(c, locales.Cancel()).Disabled(a.state.Busy).
							OnClick(func() {
								draft.read(a.state, table)
								draft.inputs[0].Focus(c)
							})
					})
				}
			})
			if draft.dirty() {
				c.OnShortcut(
					0,
					ui.KeyEscape,
					func() {
						draft.read(a.state, table)
						draft.inputs[0].Focus(c)
					},
				)
				if !current {
					ui.Text(c, locales.TableLayoutStale()).
						FontSize(components.FontCaption).
						TextColor(c.Theme().Danger)
					return
				}
				if parseErr != nil {
					ui.Text(c, components.ErrorText(parseErr)).
						FontSize(components.FontCaption).
						TextColor(c.Theme().Danger)
					return
				}
			}
			if draft.err != nil {
				ui.Text(c, components.ErrorText(draft.err)).
					FontSize(components.FontCaption).
					TextColor(c.Theme().Danger)
			}
		})
	a.tableMove(c, table)
	a.tableGrow(c, table)
}

func (a *Page) applyTableLayout(c *ui.Context) {
	if a.state.Busy {
		return
	}
	pane := &a.panes[a.tab]
	table := a.state.Session.Records.Table(records.Kinds[a.tab])
	draft := &pane.layout
	if !draft.source.current(a.state, table) {
		draft.err = rom.ErrStale
		return
	}
	layout, err := draft.parse()
	if err != nil {
		draft.err = err
		return
	}
	if layout == table.Layout {
		draft.read(a.state, table)
		return
	}
	draft.err = a.state.Session.Records.UseLayout(table.Kind, layout)
	a.state.Report("editor.operation", draft.err)
	if draft.err != nil {
		return
	}
	a.tableLayoutChanged()
	draft.read(a.state, a.state.Session.Records.Table(table.Kind))
	draft.inputs[0].Focus(c)
}

func (a *Page) tableLayoutChanged() {
	pane := &a.panes[a.tab]
	pane.layout.move = nil
	pane.layout.grow = nil
	pane.visible = nil
	pane.selected = 0
	pane.chosen.Clear()
	pane.initialized = false
	pane.list = ui.ListState{}
	a.form.ClearDrafts()
	a.state.HistoryEpoch++
}

func (a *Page) previewTableMove() {
	if a.state.Busy {
		return
	}
	table := a.state.Session.Records.Table(records.Kinds[a.tab])
	draft := &a.panes[a.tab].layout
	if table == nil || table.Manual || table.Err != nil || draft.dirty() {
		return
	}
	plan, err := a.state.Session.Records.PlanTableMove(table.Kind, nil)
	draft.err = err
	a.state.Report("editor.operation", err)
	if err != nil {
		return
	}
	draft.move = &tableMoveReview{
		open:   true,
		source: tableOriginFor(a.state, table),
		plan:   plan,
	}
}

// replanTableMove rebuilds the preview for the current reuse choice. Only proven
// intervals are offered, so asking for reuse cannot land on bytes that merely
// look empty.
func (a *Page) replanTableMove(table *records.Table, review *tableMoveReview) {
	var available []romwrite.FreeRange
	if review.reuse {
		available = a.state.Session.FreeRanges(
			a.state.Session.Document.Snapshot().Data,
		)
	}
	plan, err := a.state.Session.Records.PlanTableMove(table.Kind, available)
	if err != nil {
		review.plan = nil
		review.evidence = ""
		review.err = err
		review.reuse = false
		return
	}
	review.plan = plan
	review.err = nil
	review.evidence = freeEvidence(available, plan.Destination(), plan.Length())
}

// freeEvidence names the proven interval a plan landed in, so the review shows
// the evidence rather than only the address.
func freeEvidence(available []romwrite.FreeRange, target, length int) string {
	for _, free := range available {
		if free.Start <= target && target+length <= free.End {
			return free.Source
		}
	}
	return ""
}

func (a *Page) closeTableMove(c *ui.Context) {
	draft := &a.panes[a.tab].layout
	draft.move = nil
	draft.moveButton.Focus(c)
}

func (a *Page) tableMove(c *ui.Context, table *records.Table) {
	draft := &a.panes[a.tab].layout
	review := draft.move
	if review == nil {
		return
	}
	width, height := c.Size()
	modal := ui.Modal(c.Key(review), &review.open, func() {
		ui.Column(c).
			Width(min(float32(560), max(float32(0), width-64))).
			Gap(14).
			Children(func() {
				ui.Text(c, locales.MoveTable()).
					FontSize(components.FontPanelTitle).
					Bold()
				current := review.source.current(a.state, table)
				ui.Scroll(c).
					MaxHeight(max(float32(100), height-240)).
					Gap(12).
					Children(func() {
						ui.Text(c, locales.MoveTableScope())
						ui.Checkbox(c.Key("reuse"), &review.reuse, locales.TableMoveReuse()).
							Disabled(a.state.Busy).
							OnChange(func() {
								a.replanTableMove(table, review)
							})
						ui.Grid(c).Columns(2).Gap(8).Children(func() {
							fields := []struct {
								label string
								value string
							}{
								{
									locales.TableMoveSource(),
									fmt.Sprintf("0x%08X", review.plan.Source()),
								},
								{
									locales.TableMoveTarget(),
									fmt.Sprintf(
										"0x%08X",
										review.plan.Destination(),
									),
								},
								{
									locales.TableMoveLength(),
									strconv.Itoa(review.plan.Length()),
								},
								{
									locales.TableMoveReferences(),
									strconv.Itoa(review.plan.ReferenceCount()),
								},
								{
									locales.TableMoveEvidence(),
									review.evidence,
								},
								{
									locales.TableMoveSize(),
									fmt.Sprintf(
										"%.2f MiB",
										float64(review.plan.Size())/(1<<20),
									),
								},
							}
							for _, field := range fields {
								if field.value == "" {
									continue
								}
								ui.Text(c, field.label).
									TextColor(c.Theme().TextMuted)
								ui.Text(c, field.value).
									FontFeatures("tnum").
									Selectable()
							}
						})
						if review.reuse && review.evidence == "" &&
							review.plan != nil {
							ui.Text(c, locales.TableMoveReuseNone()).
								TextColor(c.Theme().TextMuted)
						}
						if !current {
							ui.Text(c, components.ErrorText(rom.ErrStale)).
								TextColor(c.Theme().Danger)
						}
						if review.err != nil {
							ui.Text(c, components.ErrorText(review.err)).
								TextColor(c.Theme().Danger)
						}
					})
				ui.Row(c).Wrap().Gap(8).Children(func() {
					ui.PrimaryButton(c, locales.ApplyMove()).
						Disabled(a.state.Busy || !current).
						OnClick(func() {
							if !review.source.current(
								a.state,
								a.state.Session.Records.Table(table.Kind),
							) {
								review.err = rom.ErrStale
								return
							}
							review.err = a.state.Edit(
								func() error {
									return a.state.Session.Records.ApplyTableMove(
										review.plan,
									)
								},
							)
							if review.err != nil {
								return
							}
							a.tableLayoutChanged()
							draft.read(
								a.state,
								a.state.Session.Records.Table(table.Kind),
							)
							draft.moveButton.Focus(c)
						})
					if !current {
						ui.Button(c, locales.PreviewMoveAgain()).
							Disabled(a.state.Busy || table.Manual || table.Err != nil).
							OnClick(func() {
								a.previewTableMove()
							})
					}
					ui.Button(c, locales.Cancel()).
						Disabled(a.state.Busy).
						OnClick(func() {
							a.closeTableMove(c)
						})
				})
			})
	})
	if modal.Dismissed() {
		a.closeTableMove(c)
	}
}

func (a *Page) previewTableGrow(limit int) {
	if a.state.Busy {
		return
	}
	table := a.state.Session.Records.Table(records.Kinds[a.tab])
	draft := &a.panes[a.tab].layout
	if table == nil || table.Manual || table.Err != nil || draft.dirty() {
		return
	}
	review := &tableGrowReview{
		open:   true,
		source: tableOriginFor(a.state, table),
		count:  strconv.Itoa(limit),
		from:   table.Count,
	}
	draft.grow = review
	a.replanTableGrow()
}

// replanTableGrow recomputes the growth preview for the review's target
// count; invalid input keeps the review open without a plan.
func (a *Page) replanTableGrow() {
	table := a.state.Session.Records.Table(records.Kinds[a.tab])
	draft := &a.panes[a.tab].layout
	review := draft.grow
	if review == nil || table == nil {
		return
	}
	count, err := input.ParseInteger(review.count)
	if err != nil {
		review.plan = nil
		review.err = err
		return
	}
	plan, err := a.state.Session.Records.PlanTableGrow(
		table.Kind,
		int(count),
	)
	review.plan = plan
	review.err = err
	draft.err = err
	a.state.Report("editor.operation", err)
}

func (a *Page) closeTableGrow(c *ui.Context) {
	draft := &a.panes[a.tab].layout
	draft.grow = nil
	draft.growButton.Focus(c)
}

func (a *Page) tableGrow(c *ui.Context, table *records.Table) {
	draft := &a.panes[a.tab].layout
	review := draft.grow
	if review == nil {
		return
	}
	width, height := c.Size()
	modal := ui.Modal(c.Key(review), &review.open, func() {
		ui.Column(c).
			Width(min(float32(560), max(float32(0), width-64))).
			Gap(14).
			Children(func() {
				ui.Text(c, locales.GrowTable()).
					FontSize(components.FontPanelTitle).
					Bold()
				current := review.source.current(a.state, table)
				ui.Scroll(c).
					MaxHeight(max(float32(100), height-240)).
					Gap(12).
					Children(func() {
						ui.Text(c, locales.GrowTableScope())
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, locales.GrowTargetCount()).
								FontSize(components.FontCaption).
								TextColor(c.Theme().TextMuted)
							components.TextDraft(
								a.state,
								ui.TextInput(c, &review.count).
									Width(56).
									Height(24).
									Padding(3, 6).
									Label(locales.GrowTargetCount()).
									Tooltip(locales.GrowTableScope()).
									FontFeatures("tnum").TextAlign(ui.End).
									Disabled(a.state.Busy).
									OnChange(func() {
										review.plan = nil
										review.err = nil
									}).
									OnSubmit(func() {
										a.replanTableGrow()
									}),
							)
							ui.Button(c, locales.PreviewGrowAgain()).
								Disabled(a.state.Busy || !current).
								OnClick(func() {
									a.replanTableGrow()
								})
						})
						if review.plan != nil {
							ui.Grid(c).Columns(2).Gap(8).Children(func() {
								fields := []struct {
									label string
									value string
								}{
									{
										locales.RecordCount(),
										strconv.Itoa(review.from),
									},
									{
										locales.GrowAddedRecords(),
										strconv.Itoa(
											review.plan.Count() - review.from,
										),
									},
									{
										locales.TableMoveSource(),
										fmt.Sprintf(
											"0x%08X",
											review.plan.Source(),
										),
									},
									{
										locales.TableMoveTarget(),
										fmt.Sprintf(
											"0x%08X",
											review.plan.Destination(),
										),
									},
									{
										locales.GrowImageLength(),
										strconv.Itoa(review.plan.Length()),
									},
									{
										locales.TableMoveReferences(),
										strconv.Itoa(
											review.plan.ReferenceCount(),
										),
									},
									{
										locales.GrowTableSize(),
										fmt.Sprintf(
											"%.2f MiB",
											float64(review.plan.Size())/(1<<20),
										),
									},
								}
								for _, field := range fields {
									ui.Text(c, field.label).
										TextColor(c.Theme().TextMuted)
									ui.Text(c, field.value).
										FontFeatures("tnum").
										Selectable()
								}
							})
						}
						if !current {
							ui.Text(c, components.ErrorText(rom.ErrStale)).
								TextColor(c.Theme().Danger)
						}
						if review.err != nil {
							ui.Text(c, components.ErrorText(review.err)).
								TextColor(c.Theme().Danger)
						}
					})
				ui.Row(c).Wrap().Gap(8).Children(func() {
					ui.PrimaryButton(c, locales.ApplyGrow()).
						Disabled(a.state.Busy || !current || review.plan == nil).
						OnClick(func() {
							if !review.source.current(
								a.state,
								a.state.Session.Records.Table(table.Kind),
							) {
								review.err = rom.ErrStale
								return
							}
							review.err = a.state.Edit(
								func() error {
									return a.state.Session.Records.ApplyTableGrow(
										review.plan,
									)
								},
							)
							if review.err != nil {
								return
							}
							a.tableLayoutChanged()
							draft.read(
								a.state,
								a.state.Session.Records.Table(table.Kind),
							)
							draft.growButton.Focus(c)
						})
					ui.Button(c, locales.Cancel()).
						Disabled(a.state.Busy).
						OnClick(func() {
							a.closeTableGrow(c)
						})
				})
			})
	})
	if modal.Dismissed() {
		a.closeTableGrow(c)
	}
}
