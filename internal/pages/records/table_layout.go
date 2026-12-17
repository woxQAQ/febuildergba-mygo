package records

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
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
	inputs     [3]ui.Element
	moveButton ui.Element
	move       *tableMoveReview
	growButton ui.Element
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

func (a *Page) tableLayout() {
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
	components.Footer().Style(style.Gap(6)).
		Label(locales.TableLayout()).
		Children(func() {
			_, parseErr := draft.parse()
			current := draft.source.current(a.state, table)
			showInputs := draft.manualOpen || table.Manual || draft.dirty()
			ui.Row().
				Style(style.Wrap(true), style.Gap(12), style.Align(style.Center)).
				Children(func() {
					if !showInputs {
						ui.Textf(
							"0x%08X · %d × %d B",
							table.Layout.Address,
							table.Layout.Count,
							table.Layout.Stride,
						).
							Style(style.Font("monospace"), style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted)).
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
							ui.Row().Key(index).
								Style(style.Gap(6), style.Align(style.Center)).
								Children(func() {
									ui.Text(field.label).
										Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
									inputField := binding.Text(field.value, ui.TextInput).
										OnSubmit(binding.Action(func() {
											a.applyTableLayout()
										})).
										Style(style.Width(field.width), style.Height(24), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).
										Ref(&draft.inputs[index]).
										Label(field.label).
										Tooltip(field.help).
										Disabled(a.state.Busy).
										OnChange(func() {
											draft.err = nil
										})

									if index == 0 {
										inputField.Style(
											style.Font("monospace"),
										)
									}
									components.TextDraft(a.state, inputField)
								})
						}
					}
					ui.Row().
						Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
						Children(func() {
							mode := locales.AutomaticLayout()
							modeColor := style.Palette.TextMuted
							if table.Manual {
								mode = locales.ManualLayout()
								modeColor = style.Palette.Warning
							}
							ui.Text(mode).
								Style(style.FontSize(components.FontCaption), style.TextColor(modeColor)).
								Tooltip(locales.LayoutScope())
							if !table.Manual && !draft.dirty() {
								binding.Toggle(&draft.manualOpen, locales.TableLayoutManualToggle()).
									Key("manual-toggle").
									Style(style.FontSize(components.FontCaption)).
									Tooltip(locales.LayoutScope()).
									Disabled(a.state.Busy)
							}
							if table.Manual {
								ui.Button(locales.ResetLayout()).
									Disabled(a.state.Busy).
									OnClick(binding.Action(func() {
										a.state.Session.Records.UseAutomaticLayout(
											table.Kind,
										)
										a.tableLayoutChanged()
										draft.manualOpen = false
										draft.read(
											a.state,
											a.state.Session.Records.Table(
												table.Kind,
											),
										)
									}))
							}
							ui.Button(locales.PreviewMove()).
								Ref(&draft.moveButton).
								Disabled(a.state.Busy || table.Manual || table.Err != nil || draft.dirty()).
								Tooltip(locales.MoveTableScope()).
								OnClick(binding.Action(func() {
									a.previewTableMove()
								}))
							if limit := a.state.Session.Records.GrowLimit(
								table.Kind,
							); limit > 0 {
								ui.Button(locales.PreviewGrow()).
									Ref(&draft.growButton).
									Disabled(
										a.state.Busy || table.Manual || table.Err != nil ||
											draft.dirty() ||
											table.Count >= limit,
									).
									Tooltip(locales.GrowTableScope()).
									OnClick(binding.Action(func() {
										a.previewTableGrow(limit)
									}))
							}
						})
					if draft.dirty() {
						ui.Row().Style(style.Gap(8)).Children(func() {
							ui.PrimaryButton(locales.UseLayout()).
								Disabled(a.state.Busy || !current || parseErr != nil).
								Tooltip(locales.LayoutPendingScope()).
								OnClick(binding.Action(func() {
									a.applyTableLayout()
								}))
							ui.Button(locales.Cancel()).Disabled(a.state.Busy).
								OnClick(binding.Action(func() {
									draft.read(a.state, table)
									draft.inputs[0].Focus()
								}))
						})
					}
				})
			if draft.dirty() {
				ui.Shortcut(0, ui.KeyEscape, binding.Action(func() {
					draft.read(a.state, table)
					draft.inputs[0].Focus()
				}))
				if !current {
					ui.Text(locales.TableLayoutStale()).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
					return
				}
				if parseErr != nil {
					ui.Text(components.ErrorText(parseErr)).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
					return
				}
			}
			if draft.err != nil {
				ui.Text(components.ErrorText(draft.err)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
			}
		})
	a.tableMove(table)
	a.tableGrow(table)
}

func (a *Page) applyTableLayout() {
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
	draft.inputs[0].Focus()
}

func (a *Page) tableLayoutChanged() {
	pane := &a.panes[a.tab]
	pane.layout.move = nil
	pane.layout.grow = nil
	pane.visible = nil
	pane.selected = 0
	pane.chosen.Clear()
	pane.initialized = false
	pane.list = binding.Cursor{}
	a.form.ClearDrafts()
	a.state.LayoutChanged()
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

func (a *Page) closeTableMove() {
	draft := &a.panes[a.tab].layout
	draft.move = nil
	draft.moveButton.Focus()
}

func (a *Page) tableMove(table *records.Table) {
	c := ui.Current()
	draft := &a.panes[a.tab].layout
	review := draft.move
	if review == nil {
		return
	}
	width, height := c.Size().Peek().Width, c.Size().Peek().Height
	open := ui.NewSignal(review.open)
	ui.Dialog(open, func(panel ui.Element) {
		panel.Key(review)
		ui.Column().
			Style(style.Width(min(float32(560), max(float32(0), width-64))), style.Gap(14)).
			Children(func() {
				ui.Text(locales.MoveTable()).
					Style(style.FontSize(components.FontPanelTitle), style.FontWeight(style.Bold))
				current := review.source.current(a.state, table)
				ui.ScrollView().
					Style(style.MaxHeight(max(float32(100), height-240)), style.Gap(12)).
					Children(func() {
						ui.Text(locales.MoveTableScope())
						binding.Checkbox(&review.reuse, locales.TableMoveReuse()).
							Key("reuse").
							Disabled(a.state.Busy).
							OnChange(func() {
								a.replanTableMove(table, review)
							})
						ui.Box().
							Style(style.Columns(style.Repeat(2, style.Fr(1))), style.Gap(8)).
							Children(func() {
								fields := []struct {
									label string
									value string
								}{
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
										locales.TableMoveLength(),
										strconv.Itoa(review.plan.Length()),
									},
									{
										locales.TableMoveReferences(),
										strconv.Itoa(
											review.plan.ReferenceCount(),
										),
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
									ui.Text(field.label).
										Style(style.TextColor(style.Palette.TextMuted))
									ui.Text(field.value).
										Style(style.FontFeatures("tnum")).
										Selectable()
								}
							})
						if review.reuse && review.evidence == "" &&
							review.plan != nil {
							ui.Text(locales.TableMoveReuseNone()).
								Style(style.TextColor(style.Palette.TextMuted))
						}
						if !current {
							ui.Text(components.ErrorText(rom.ErrStale)).
								Style(style.TextColor(style.Palette.Danger))
						}
						if review.err != nil {
							ui.Text(components.ErrorText(review.err)).
								Style(style.TextColor(style.Palette.Danger))
						}
					})
				ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
					ui.PrimaryButton(locales.ApplyMove()).
						Disabled(a.state.Busy || !current).
						OnClick(binding.Action(func() {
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
							draft.moveButton.Focus()
						}))
					if !current {
						ui.Button(locales.PreviewMoveAgain()).
							Disabled(a.state.Busy || table.Manual || table.Err != nil).
							OnClick(binding.Action(func() {
								a.previewTableMove()
							}))
					}
					ui.Button(locales.Cancel()).
						Disabled(a.state.Busy).
						OnClick(binding.Action(func() {
							a.closeTableMove()
						}))
				})
			})
	})
	ui.Watch(open.Get, func(shown, was bool) {
		if !shown && was {
			a.closeTableMove()
			binding.Changed()
		}
	})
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

func (a *Page) closeTableGrow() {
	draft := &a.panes[a.tab].layout
	draft.grow = nil
	draft.growButton.Focus()
}

func (a *Page) tableGrow(table *records.Table) {
	c := ui.Current()
	draft := &a.panes[a.tab].layout
	review := draft.grow
	if review == nil {
		return
	}
	width, height := c.Size().Peek().Width, c.Size().Peek().Height
	open := ui.NewSignal(review.open)
	ui.Dialog(open, func(panel ui.Element) {
		panel.Key(review)
		ui.Column().
			Style(style.Width(min(float32(560), max(float32(0), width-64))), style.Gap(14)).
			Children(func() {
				ui.Text(locales.GrowTable()).
					Style(style.FontSize(components.FontPanelTitle), style.FontWeight(style.Bold))
				current := review.source.current(a.state, table)
				ui.ScrollView().
					Style(style.MaxHeight(max(float32(100), height-240)), style.Gap(12)).
					Children(func() {
						ui.Text(locales.GrowTableScope())
						ui.Row().
							Style(style.Gap(8), style.Align(style.Center)).
							Children(func() {
								ui.Text(locales.GrowTargetCount()).
									Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
								components.TextDraft(
									a.state,
									binding.Text(&review.count, ui.TextInput).
										OnSubmit(binding.Action(func() {
											a.replanTableGrow()
										})).Style(style.Width(56), style.Height(24), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).Label(locales.GrowTargetCount()).
										Tooltip(locales.GrowTableScope()).
										Disabled(a.state.Busy).
										OnChange(func() {
											review.plan = nil
											review.err = nil
										}),
								)
								ui.Button(locales.PreviewGrowAgain()).
									Disabled(a.state.Busy || !current).
									OnClick(binding.Action(func() {
										a.replanTableGrow()
									}))
							})
						if review.plan != nil {
							ui.Box().
								Style(style.Columns(style.Repeat(2, style.Fr(1))), style.Gap(8)).
								Children(func() {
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
												float64(
													review.plan.Size(),
												)/(1<<20),
											),
										},
									}
									for _, field := range fields {
										ui.Text(field.label).
											Style(style.TextColor(style.Palette.TextMuted))
										ui.Text(field.value).
											Style(style.FontFeatures("tnum")).
											Selectable()
									}
								})
						}
						if !current {
							ui.Text(components.ErrorText(rom.ErrStale)).
								Style(style.TextColor(style.Palette.Danger))
						}
						if review.err != nil {
							ui.Text(components.ErrorText(review.err)).
								Style(style.TextColor(style.Palette.Danger))
						}
					})
				ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
					ui.PrimaryButton(locales.ApplyGrow()).
						Disabled(a.state.Busy || !current || review.plan == nil).
						OnClick(binding.Action(func() {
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
							draft.growButton.Focus()
						}))
					ui.Button(locales.Cancel()).
						Disabled(a.state.Busy).
						OnClick(binding.Action(func() {
							a.closeTableGrow()
						}))
				})
			})
	})
	ui.Watch(open.Get, func(shown, was bool) {
		if !shown && was {
			a.closeTableGrow()
			binding.Changed()
		}
	})
}
