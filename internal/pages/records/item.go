package records

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (a *form) item(row records.Row, table *records.Table) {
	available := components.ContentWidth(a.state, a.sidebar, 32)
	preview := a.previewFor(records.Items, row.ID)
	options := []string{"weapon_type", "weapon_rank", "combat.range"}
	combat := []string{
		"combat.uses",
		"combat.might",
		"combat.hit",
		"combat.weight",
		"combat.critical",
		"price",
		"weapon_experience",
	}
	rendered := map[string]bool{
		"flags":         true,
		"use_effect":    true,
		"weapon_effect": true,
	}
	for _, id := range append(append([]string{}, options...), combat...) {
		rendered[id] = true
	}
	var remaining []string
	for _, field := range table.Fields {
		if field.Text != text.NoRole || rendered[field.ID] {
			continue
		}
		remaining = append(remaining, field.ID)
	}
	var combatFields []records.Field
	for _, id := range combat {
		if field, exists := profileField(table, id); exists {
			combatFields = append(combatFields, field)
		}
	}
	var descFields []records.Field
	for _, field := range table.Fields {
		if field.Text == text.Description {
			descFields = append(descFields, field)
		}
	}

	ui.Column().
		Key(fmt.Sprintf("item/%d", row.ID)).
		Style(style.Width(style.Fill), style.Height(style.Fill)).
		Children(func() {
			binding.ScrollView("item").
				Style(style.Grow(1), style.Padding(16), style.Gap(16)).
				Children(func() {
					a.itemIdentity(
						row,
						preview,
						remaining,
						descFields,
						available,
					)
					if preview != nil && preview.err != nil {
						ui.Text(components.ErrorText(preview.err)).
							Style(style.TextColor(style.Palette.Danger))
					}
					if row.TextError != nil {
						ui.Text(locales.TextError()).
							Style(style.TextColor(style.Palette.Danger))
					}

					const splitBreakpoint float32 = 840
					sideBySide := available >= splitBreakpoint
					components.SplitPane(
						available,
						components.SplitPaneOptions{
							Breakpoint:        splitBreakpoint,
							PrimaryRatio:      0.55,
							PrimaryMinWidth:   460,
							PrimaryMaxWidth:   620,
							SecondaryMinWidth: 340,
							Gap:               16,
						},
						func(primaryW float32) {
							a.itemCombatPane(
								row,
								table,
								options,
								combatFields,
								primaryW,
							)
						},
						func(secondaryW float32) {
							pane := ui.Column().Key("traits-pane").
								Style(style.Width(style.Percent(100)), style.MinWidth(0))
							traitsW := secondaryW
							if sideBySide {
								pane.Style(style.Padding(0, 0, 0, 16)).
									Style(style.BorderWidth(0, 0, 0, 1), style.BorderColor(style.Palette.Border))
								traitsW = max(0, secondaryW-17)
							}
							pane.Children(func() {
								a.itemTraits(row, traitsW)
							})
						},
					)
				})
		})
	a.chooseRecordText()
}

func (a *form) itemIdentity(
	row records.Row,
	preview *assetPreview,
	remaining []string,
	descFields []records.Field,
	available float32,
) {
	c := ui.Current()
	wide := available >= 820

	identityBlock := func() {
		col := ui.Column().Key("item-id-block").
			Style(style.MinWidth(0), style.MaxWidth(style.Percent(
				100)), style.Gap(10))
		if wide {
			col.Style(style.Basis(300)).
				Style(style.Grow(3)).
				Style(style.MinWidth(260)).
				Style(style.MaxWidth(380))
		} else {
			col.Style(style.Width(style.Percent(100)))
		}
		col.Children(func() {
			ui.Row().Key("item-title-row").
				Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(10), style.Align(style.Center)).
				Children(func() {
					if preview != nil {
						t := ui.Untrack(c.Theme)
						iconBtn := ui.ButtonBase().Key("icon-link").
							Ref(&a.itemIcon).
							Style(style.Width(40), style.Height(40), style.Padding(3), style.Radius(t.Radius), style.Background(components.StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
							FocusRing(true).
							Label(locales.OpenReference(locales.ItemIconTable())).
							Tooltip(locales.ItemIconOpenHelp()).
							Disabled(a.state.Busy || a.openItemIcon == nil).
							OnClick(binding.Action(func() {
								a.openItemIcon(preview.ref.ID, row.ID)
							}))
						iconBtn.Style(
							style.Cursor(style.CursorPointer),
							style.Hover(
								style.Background(style.Palette.SurfaceHover),
								style.BorderColor(style.Palette.Accent),
							),
						)
						iconBtn.Children(func() {
							if preview.bitmap != nil {
								ui.Image(preview.bitmap).
									Style(style.Width(32), style.Height(32)).
									Label(row.Name + " " + locales.ImagePreview())
							} else {
								ui.Text("—").
									Style(style.TextColor(style.Palette.TextMuted))
							}
						})
					}
					a.nameEditor(records.Items, row).
						Style(style.Grow(1), style.MinWidth(0))
				})
			if len(remaining) > 0 {
				ui.Row().Key("identifiers").
					Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Wrap(true), style.Gap(12), style.Align(style.Center)).
					Children(func() {
						for _, id := range remaining {
							a.itemInlineIdentifier(row, id)
						}
					})
			}
		})
	}

	descriptionsBlock := func() {
		if len(descFields) == 0 {
			return
		}
		rowEl := ui.Row().Key("descriptions").
			Style(style.MinWidth(0), style.MaxWidth(style.Percent(
				100,
			)), style.Wrap(true), style.Gap(14), style.Align(style.Start))
		if wide {
			rowEl.Style(style.Basis(420)).Style(style.Grow(5))
		} else {
			rowEl.Style(style.Width(style.Percent(100)))
		}
		rowEl.Children(func() {
			for _, field := range descFields {
				key := fieldKey{
					Kind:   records.Items,
					Record: row.ID,
					Field:  field.ID,
				}
				val, err := a.textSource(key)
				draft := a.texts[key]
				active := err != nil || val.ID != 0 ||
					(draft != nil && (draft.modified() || !draft.matches(val)))
				el := a.descriptionEditor(records.Items, row, field, 50)
				if active {
					el.Style(style.Basis(220)).
						Style(style.Grow(1)).
						Style(style.MinWidth(0)).
						Style(style.MaxWidth(style.Percent(100)))
				} else {
					el.Style(style.NoShrink(true)).
						Style(style.MinWidth(0)).
						Style(style.MaxWidth(style.Percent(100)))
				}
			}
		})
	}

	ui.Column().Key("identity").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(12), style.Padding(0, 0, 14, 0), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).
		Children(func() {
			if wide {
				ui.Row().Key("identity-wide").
					Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(16), style.Align(style.Start)).
					Children(func() {
						identityBlock()
						if len(descFields) > 0 {
							ui.Box().Key("identity-divider").
								Style(style.Width(1), style.Height(72), style.Margin(4, 0, 0, 0), style.Background(style.Palette.Border), style.NoShrink(true))
							descriptionsBlock()
						}
					})
				return
			}
			identityBlock()
			descriptionsBlock()
		})
}

func (a *form) itemInlineIdentifier(
	row records.Row,
	id string,
) {
	table := a.state.Session.Records.Table(records.Items)
	field, exists := profileField(table, id)
	if !exists {
		return
	}
	value, err := a.state.Session.Records.Value(records.Items, row.ID, id)
	ui.Row().
		Key(id).
		Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).
		Children(func() {
			label := locales.Label(id)
			caption := ui.Text(label).
				Label(a.fieldLabel(records.Items, field)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			if err != nil {
				ui.Text(components.ErrorText(err)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
				return
			}
			a.numberField(records.Items, row, field, value).
				LabelledBy(caption).
				Style(style.Width(56))
		})
}

func (a *form) itemCombatPane(
	row records.Row,
	table *records.Table,
	options []string,
	combatFields []records.Field,
	width float32,
) {
	ui.Column().Key("combat").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(12)).
		Children(func() {
			ui.Text(locales.Label(records.GroupCombat)).
				Style(style.FontWeight(style.Bold))
			optCols := 3
			if width < 420 {
				optCols = 2
			}
			if width < 260 {
				optCols = 1
			}
			ui.Box().Key("requirements").
				Style(style.Columns(style.Repeat(optCols, style.Fr(1))), style.GapX(10), style.GapY(10), style.Width(style.Percent(
					100)), style.MinWidth(0)).
				Children(func() {
					for _, id := range options {
						if field, exists := profileField(table, id); exists {
							a.itemOptionField(row, field)
						}
					}
				})
			statCols := len(combatFields)
			if width < 440 {
				statCols = min(4, statCols)
			}
			if width < 280 {
				statCols = min(2, statCols)
			}
			if statCols > 0 {
				ui.Box().Key("combat-stats").
					Style(style.Columns(style.Repeat(statCols, style.Fr(1))), style.GapX(6), style.GapY(8), style.Width(style.Percent(
						100)), style.MinWidth(0)).
					Children(func() {
						for _, field := range combatFields {
							a.itemStatCell(row, field)
						}
					})
			}
			ui.Column().Key("effects").
				Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(10)).
				Children(func() {
					for _, id := range []string{"use_effect", "weapon_effect"} {
						if field, exists := profileField(table, id); exists {
							a.itemOptionField(row, field)
						}
					}
				})
		})
}

func (a *form) itemStatCell(
	row records.Row,
	field records.Field,
) {
	ui.Column().Key(field.ID).
		Style(style.MinWidth(0), style.Gap(4)).
		Children(func() {
			label := locales.Label(field.ID)
			caption := ui.Text(label).
				Label(a.fieldLabel(records.Items, field)).
				Style(style.SingleLine(true), style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted)).
				Tooltip(label)
			value, err := a.state.Session.Records.Value(
				records.Items,
				row.ID,
				field.ID,
			)
			if err != nil {
				ui.Text(components.ErrorText(err)).
					Style(style.TextColor(style.Palette.Danger))
				return
			}
			a.numberField(records.Items, row, field, value).
				LabelledBy(caption).
				Style(style.Width(style.Percent(100)), style.MinWidth(0))
		})
}
