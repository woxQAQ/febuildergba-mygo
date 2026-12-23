// Package shopview renders inventory drafts shared by chapter and standalone shops.
package shopview

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/shop"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type inventoryInput struct {
	item  string
	extra struct {
		text    string
		invalid bool
	}
}

type View struct {
	selected  int
	list      binding.Cursor
	rows      []*inventoryInput
	inventory *shop.Draft
	itemFocus ui.Element
	showExtra bool
}

func (view *View) Invalid() bool {
	for _, row := range view.rows {
		if row.extra.invalid {
			return true
		}
	}
	return false
}

func itemName(state *editor.State, id int) string {
	if table := state.Session.Records.Table(
		records.Items,
	); table != nil &&
		table.Err == nil {
		for _, row := range table.Rows {
			if row.ID == id {
				return row.Name
			}
		}
	}
	return fmt.Sprintf("0x%02X", id)
}

func newInput(state *editor.State, item shop.Item) *inventoryInput {
	row := &inventoryInput{
		item: fmt.Sprintf("%02X · %s", item.ID, itemName(state, int(item.ID))),
	}
	row.extra.text = fmt.Sprintf("0x%02X", item.Extra)
	return row
}

func (view *View) Render(
	state *editor.State,
	inventory *shop.Draft,
	disabled bool,
	changed func(),
) {
	c := ui.Current()
	if view.inventory != inventory {
		*view = View{
			inventory: inventory,
		}
		for _, item := range inventory.Items() {
			view.rows = append(view.rows, newInput(state, item))
		}
	}
	view.selected = max(0, min(view.selected, inventory.Count()-1))
	items := inventory.Items()
	components.SectionHeader(
		fmt.Sprintf(
			"%s (%d / %d)",
			locales.ShopInventory(),
			len(items),
			shop.MaxItems,
		),
		"",
		func() {
			components.CrudBar(disabled, components.CrudActions{
				Add: components.CrudAction{
					Label:    locales.ShopAdd(),
					Disabled: len(items) >= shop.MaxItems,
					OnClick: func() {
						if state.SetErr(inventory.Add(1)); state.Err == nil {
							view.rows = append(
								view.rows,
								newInput(state, shop.Item{
									ID: 1,
								}),
							)
							view.selected = inventory.Count() - 1
							changed()
							view.list.ScrollTo(view.selected, style.Center)
							view.itemFocus.Focus()
						}
					},
				},
				MoveUp: components.CrudAction{
					Label:    locales.MoveUp(),
					Disabled: len(items) == 0 || view.selected <= 0,
					OnClick: func() {
						from, to := view.selected, view.selected-1
						if state.SetErr(
							inventory.Move(from, to),
						); state.Err == nil {
							row := view.rows[from]
							view.rows = slices.Delete(view.rows, from, from+1)
							view.rows = slices.Insert(view.rows, to, row)
							view.selected = to
							changed()
						}
					},
				},
				MoveDown: components.CrudAction{
					Label:    locales.MoveDown(),
					Disabled: len(items) == 0 || view.selected+1 >= len(items),
					OnClick: func() {
						from, to := view.selected, view.selected+1
						if state.SetErr(
							inventory.Move(from, to),
						); state.Err == nil {
							row := view.rows[from]
							view.rows = slices.Delete(view.rows, from, from+1)
							view.rows = slices.Insert(view.rows, to, row)
							view.selected = to
							changed()
						}
					},
				},
				Remove: components.CrudAction{
					Label:    locales.ShopRemove(),
					Disabled: len(items) == 0,
					OnClick: func() {
						if state.SetErr(inventory.Remove(
							view.selected,
						)); state.Err == nil {
							view.rows = slices.Delete(
								view.rows,
								view.selected,
								view.selected+1,
							)
							view.selected = min(
								view.selected,
								max(0, inventory.Count()-1),
							)
							changed()
						}
					},
				},
			})
		},
	)
	if len(items) == 0 {
		ui.Text(locales.ShopEmpty()).
			Style(style.TextColor(style.Palette.TextMuted))
	} else {
		view.list.Selected = &view.selected
		view.list.Key = func(index int) any {
			return view.rows[index]
		}
		if !disabled {
			view.list.Reorder = func(rows []int, to int) {
				from, dst, ok := binding.ReorderIndex(rows, to, len(items))
				if !ok {
					return
				}
				if state.SetErr(inventory.Move(from, dst)); state.Err == nil {
					row := view.rows[from]
					view.rows = slices.Delete(view.rows, from, from+1)
					view.rows = slices.Insert(view.rows, dst, row)
					view.selected = dst
					changed()
				}
			}
		} else {
			view.list.Reorder = nil
		}
		view.list.CellMenu = func(menu *ui.Menu, row, _ int) {
			if row < 0 || row >= len(items) {
				return
			}
			item := items[row]
			menu.Item(locales.CopyId()).OnClick(func() {
				binding.Copy(fmt.Sprintf("0x%02X", item.ID), locales.ToastCopied())
			})
			menu.Separator()
			menu.Item(locales.ShopRemove()).
				Disabled(disabled).
				OnClick(binding.Action(func() {
					if state.SetErr(inventory.Remove(row)); state.Err == nil {
						view.rows = slices.Delete(view.rows, row, row+1)
						view.selected = min(row, max(0, inventory.Count()-1))
						changed()
					}
				}))
		}
		binding.Table(&view.list, []ui.TableColumn{
			{
				ID:    "index",
				Title: "#",
				Width: 36,
				Fixed: true,
			},
			{
				ID:    "item",
				Title: locales.ShopItem(),
			},
		}, len(items), func(index, column int) {
			if column == 0 {
				ui.Textf("%d", index+1).Style(style.FontFeatures("tnum"))
			} else {
				ui.Textf("%02X · %s", items[index].ID, itemName(state, int(items[index].ID))).
					Style(style.SingleLine(true))
			}
		}).Key(inventory).
			Style(style.Height(min(240, ui.Untrack(c.Theme).Space(9)*float32(len(items)+1)))).
			Label(locales.ShopInventory())
	}
	// Removing the selected key can leave the list without a selection during
	// this build. Keep the inspector on the nearest remaining inventory row.
	view.selected = max(0, min(view.selected, len(items)-1))
	if len(items) == 0 {
		return
	}
	index := view.selected
	row := view.rows[index]
	ui.Column().Key(row).Style(style.Gap(8)).Children(func() {
		choices := make([]string, 255)
		for id := 1; id <= 255; id++ {
			choices[id-1] = fmt.Sprintf(
				"%02X · %s",
				id,
				itemName(state, id),
			)
		}
		ui.Column().Key("selected-item").Style(style.Gap(4)).Children(func() {
			ui.Textf("%s #%d", locales.ShopSelectedItem(), index+1).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			components.TextDraft(state,
				binding.Combobox(&row.item, choices).Key("item").
					Ref(&view.itemFocus).
					Style(style.Width(420), style.MaxWidth(style.Percent(
						100))).
					Label(locales.ShopInventory()+" / "+locales.ShopItem()).
					Tooltip(locales.ShopItemHelp()).Disabled(disabled).
					OnChange(func() {
						if choice := slices.Index(
							choices,
							row.item,
						); choice >= 0 {
							state.SetErr(inventory.SetItem(index, choice+1))
							changed()
						}
					}))
		})
		if items[index].Extra != 0 || row.extra.invalid {
			view.showExtra = true
		}
		ui.Collapsible(
			locales.ShopPatchParameters(), binding.Disclosure(&view.showExtra),
			func() {
				ui.Column().
					Style(style.Gap(4), style.Padding(4, 0, 0, 0)).
					Children(func() {
						extra := components.TextDraft(
							state,
							binding.Text(&row.extra.text, ui.TextInput).
								Key("extra").
								Style(style.Width(92)).
								Label(locales.ShopInventory()+" / "+locales.ShopExtra()).
								Tooltip(locales.ShopExtraHelp()).
								Disabled(disabled).
								OnChange(func() {
									value, parseErr := input.ParseInteger(
										row.extra.text,
									)
									changed()
									if parseErr != nil || value < 0 ||
										value > 255 {
										row.extra.invalid = true
										return
									}
									state.SetErr(
										inventory.SetExtra(index, int(value)),
									)
									row.extra.invalid = state.Err != nil
								}),
						)
						if row.extra.invalid {
							extra.Error(
								fmt.Sprintf(
									"%s: 0…255",
									locales.AllowedRange(),
								),
							)
						}
					})
			},
		).Key("parameters")
	})
}
