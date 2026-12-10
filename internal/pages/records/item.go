package records

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (a *form) item(c *ui.Context, row records.Row, table *records.Table) {
	available := components.ContentWidth(c, a.state, a.sidebar, 32)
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

	ui.Column(c.Key(fmt.Sprintf("item/%d", row.ID))).Fill().Children(func() {
		ui.Scroll(c.Key("item")).
			Grow(1).
			Padding(16).
			Gap(16).
			Children(func() {
				a.itemIdentity(c, row, preview, remaining, descFields, available)
				if preview != nil && preview.err != nil {
					ui.Text(c, components.ErrorText(preview.err)).
						TextColor(c.Theme().Danger)
				}
				if row.TextError != nil {
					ui.Text(c, locales.TextError()).
						TextColor(c.Theme().Danger)
				}

				const splitBreakpoint float32 = 840
				sideBySide := available >= splitBreakpoint
				components.SplitPane(
					c.Key("item-body"),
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
							c,
							row,
							table,
							options,
							combatFields,
							primaryW,
						)
					},
					func(secondaryW float32) {
						pane := ui.Column(c.Key("traits-pane")).
							WidthPercent(100).
							MinWidth(0)
						traitsW := secondaryW
						if sideBySide {
							pane.Padding(0, 0, 0, 16).
								BorderWidth(0, 0, 0, 1).
								BorderColor(c.Theme().Border)
							traitsW = max(0, secondaryW-17)
						}
						pane.Children(func() {
							a.itemTraits(c, row, traitsW)
						})
					},
				)
			})
	})
	a.chooseRecordText(c)
}

func (a *form) itemIdentity(
	c *ui.Context,
	row records.Row,
	preview *assetPreview,
	remaining []string,
	descFields []records.Field,
	available float32,
) {
	wide := available >= 820

	identityBlock := func() {
		col := ui.Column(c.Key("item-id-block")).
			MinWidth(0).
			MaxWidthPercent(100).
			Gap(10)
		if wide {
			col.Basis(300).Grow(3).MinWidth(260).MaxWidth(380)
		} else {
			col.WidthPercent(100)
		}
		col.Children(func() {
			ui.Row(c.Key("item-title-row")).
				WidthPercent(100).
				MinWidth(0).
				Gap(10).
				AlignItems(ui.Center).
				Children(func() {
					if preview != nil {
						t := c.Theme()
						iconBtn := ui.ButtonBase(c.Key("icon-link")).
							Bind(&a.itemIcon).
							Size(40, 40).
							Padding(3).
							Radius(t.Radius).
							Background(components.StageSurface(t)).
							Border(1, t.Border).
							FocusRing(true).
							Label(locales.OpenReference(locales.ItemIconTable())).
							Tooltip(locales.ItemIconOpenHelp()).
							Disabled(a.state.Busy || a.openItemIcon == nil).
							OnClick(func() {
								a.openItemIcon(preview.ref.ID, row.ID)
							})
						if iconBtn.Hovered() {
							iconBtn.Cursor(ui.CursorPointer).
								Background(t.SurfaceHover).
								BorderColor(t.Accent)
						}
						iconBtn.Children(func() {
							if preview.bitmap != nil {
								ui.Image(c, preview.bitmap).
									Size(32, 32).
									Label(row.Name + " " + locales.ImagePreview())
							} else {
								ui.Text(c, "—").
									TextColor(t.TextMuted)
							}
						})
					}
					a.nameEditor(c, records.Items, row).
						Grow(1).
						MinWidth(0)
				})
			if len(remaining) > 0 {
				ui.Row(c.Key("identifiers")).
					WidthPercent(100).
					MinWidth(0).
					Wrap().
					Gap(12).
					AlignItems(ui.Center).
					Children(func() {
						for _, id := range remaining {
							a.itemInlineIdentifier(c, row, id)
						}
					})
			}
		})
	}

	descriptionsBlock := func() {
		if len(descFields) == 0 {
			return
		}
		rowEl := ui.Row(c.Key("descriptions")).
			MinWidth(0).
			MaxWidthPercent(100).
			Wrap().
			Gap(14).
			AlignItems(ui.Start)
		if wide {
			rowEl.Basis(420).Grow(5)
		} else {
			rowEl.WidthPercent(100)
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
				el := a.descriptionEditor(c, records.Items, row, field, 50)
				if active {
					el.Basis(220).Grow(1).MinWidth(0).MaxWidthPercent(100)
				} else {
					el.Shrink(0).MinWidth(0).MaxWidthPercent(100)
				}
			}
		})
	}

	ui.Column(c.Key("identity")).
		WidthPercent(100).
		MinWidth(0).
		Gap(12).
		Padding(0, 0, 14, 0).
		BorderWidth(0, 0, 1, 0).
		BorderColor(c.Theme().Border).
		Children(func() {
			if wide {
				ui.Row(c.Key("identity-wide")).
					WidthPercent(100).
					MinWidth(0).
					Gap(16).
					AlignItems(ui.Start).
					Children(func() {
						identityBlock()
						if len(descFields) > 0 {
							ui.Box(c.Key("identity-divider")).
								Width(1).
								Height(72).
								Margin(4, 0, 0, 0).
								Background(c.Theme().Border).
								Shrink(0)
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
	c *ui.Context,
	row records.Row,
	id string,
) {
	table := a.state.Session.Records.Table(records.Items)
	field, exists := profileField(table, id)
	if !exists {
		return
	}
	value, err := a.state.Session.Records.Value(records.Items, row.ID, id)
	ui.Row(c.Key(id)).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		label := locales.Label(id)
		caption := ui.Text(c, label).
			Label(a.fieldLabel(records.Items, field)).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted).
			SingleLine()
		if err != nil {
			ui.Text(c, components.ErrorText(err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
			return
		}
		a.numberField(c, records.Items, row, field, value).
			LabelledBy(caption).
			Width(56)
	})
}

func (a *form) itemCombatPane(
	c *ui.Context,
	row records.Row,
	table *records.Table,
	options []string,
	combatFields []records.Field,
	width float32,
) {
	ui.Column(c.Key("combat")).
		WidthPercent(100).
		MinWidth(0).
		Gap(12).
		Children(func() {
			ui.Text(c, locales.Label(records.GroupCombat)).Bold()
			optCols := 3
			if width < 420 {
				optCols = 2
			}
			if width < 260 {
				optCols = 1
			}
			ui.Grid(c.Key("requirements")).
				Columns(optCols).
				GapX(10).
				GapY(10).
				WidthPercent(100).
				MinWidth(0).
				Children(func() {
					for _, id := range options {
						if field, exists := profileField(table, id); exists {
							a.itemOptionField(c, row, field)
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
				ui.Grid(c.Key("combat-stats")).
					Columns(statCols).
					GapX(6).
					GapY(8).
					WidthPercent(100).
					MinWidth(0).
					Children(func() {
						for _, field := range combatFields {
							a.itemStatCell(c, row, field)
						}
					})
			}
			ui.Column(c.Key("effects")).
				WidthPercent(100).
				MinWidth(0).
				Gap(10).
				Children(func() {
					for _, id := range []string{"use_effect", "weapon_effect"} {
						if field, exists := profileField(table, id); exists {
							a.itemOptionField(c, row, field)
						}
					}
				})
		})
}

func (a *form) itemStatCell(
	c *ui.Context,
	row records.Row,
	field records.Field,
) {
	ui.Column(c.Key(field.ID)).
		MinWidth(0).
		Gap(4).
		Children(func() {
			label := locales.Label(field.ID)
			caption := ui.Text(c, label).
				Label(a.fieldLabel(records.Items, field)).
				SingleLine().
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted).
				Tooltip(label)
			value, err := a.state.Session.Records.Value(
				records.Items,
				row.ID,
				field.ID,
			)
			if err != nil {
				ui.Text(c, components.ErrorText(err)).
					TextColor(c.Theme().Danger)
				return
			}
			a.numberField(c, records.Items, row, field, value).
				LabelledBy(caption).
				WidthPercent(100).
				MinWidth(0)
		})
}
