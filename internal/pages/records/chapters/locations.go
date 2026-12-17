package chapters

import (
	"fmt"
	"image"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/mapview"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type locationInteraction struct {
	adding   bool
	moving   bool
	target   int
	kind     int
	template string
}

func locationCaption(condition event.Condition) string {
	if condition.Location.Kind != "" {
		return locales.Label(string(condition.Location.Kind))
	}
	return fmt.Sprintf(
		"0x%02X / 0x%04X",
		condition.Kind,
		condition.Location.Command,
	)
}

func (v *Page) locationEditor(
	state *editor.State,
	row records.Row,
	width float32,
) {
	key := eventKey{row.ID, event.LocationEvents}
	entry, err := v.eventDraft(state, key)
	if err != nil {
		ui.Text(components.ErrorText(err)).
			Style(style.TextColor(style.Palette.Danger)).
			Tooltip(err.Error())
		return
	}
	entry.selected = min(entry.selected, max(0, len(entry.data.Events())-1))
	stale := !entry.data.Current(state.Session.Events)
	if stale || state.Busy ||
		entry.location.moving && entry.location.target != entry.selected {
		entry.location = locationInteraction{}
	}
	ui.Column().Key(key).Style(style.Gap(12)).Children(func() {
		if stale {
			ui.Text(locales.DeployStale()).
				Style(style.TextColor(style.Palette.Danger))
		}
		if entry.location.adding || entry.location.moving {
			ui.Shortcut(0, ui.KeyEscape, binding.Action(func() {
				if entry.location.moving {
					entry.positionFocus.Focus()
				}
				entry.location = locationInteraction{}
			}))
		}
		mapWorkspace(width, func() {
			overlay := v.locationOverlay(state, entry)
			overlay.Tools = func() {
				v.locationTools(state, entry)
			}
			if entry.location.adding {
				overlay.Prompt = locales.LocationChoosePosition()
			}
			v.renderMap(state, row, overlay)
		}, func() {
			v.locationRows(state, entry, stale)
			if len(entry.data.Events()) == 0 {
				ui.Column().
					Key("location-empty").
					Style(style.Gap(8)).
					Children(func() {
						ui.Text(locales.LocationEmpty()).
							Style(style.TextColor(style.Palette.TextMuted))
						ui.Button(locales.LocationAdd()).
							Key("location-empty-add").
							Style(style.AlignSelf(style.Start)).
							Disabled(state.Busy || stale || entry.location.adding).
							OnClick(binding.Action(func() {
								entry.location.adding = true
								entry.location.moving = false
							}))
					})
			} else {
				v.locationInspector(state, entry)
			}
			v.eventActions(state, row, entry)
		})
	})
	v.dialogueChoiceView(state)
}

func (v *Page) locationRows(
	state *editor.State,
	entry *eventState,
	stale bool,
) {
	if len(entry.data.Events()) == 0 {
		return
	}
	ui.Row().
		Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
		Children(func() {
			ui.Text(locales.LocationEvents()).
				Style(style.FontWeight(style.Bold), style.Grow(1))
			components.CrudBar(state.Busy || stale, components.CrudActions{
				Add: components.CrudAction{
					Label:    locales.LocationAdd(),
					Disabled: entry.location.adding,
					OnClick: func() {
						entry.location = locationInteraction{
							adding: true,
						}
					},
				},
				Duplicate: components.CrudAction{
					Label: locales.LocationCopy(),
					OnClick: func() {
						state.SetErr(entry.data.CopyLocation(entry.selected))
						if state.Err == nil {
							entry.topology++
							entry.editText = nil
							entry.selected = len(entry.data.Events()) - 1
							entry.preview, entry.lastSelected = nil, -1
							entry.location = locationInteraction{}
						}
					},
				},
				Remove: components.CrudAction{
					Label: locales.LocationRemove(),
					OnClick: func() {
						state.SetErr(entry.removeSelected())
					},
				},
			})
		})
	v.eventTable(entry, entry.data.Events(), state.Session)
}

func (v *Page) locationTools(
	state *editor.State,
	entry *eventState,
) {
	disabled := state.Busy || !entry.data.Current(state.Session.Events)
	ui.Row().Key("location-tools").
		Style(style.Wrap(true), style.Gap(8), style.MaxWidth(style.Percent(
			100)), style.Align(style.Center)).
		Children(func() {
			components.ActionButton(icons.Lucide.Plus(), locales.LocationAdd()).
				Tooltip(locales.LocationScope()).
				Disabled(disabled || entry.location.adding).
				OnClick(binding.Action(func() {
					entry.location = locationInteraction{
						adding: true,
					}
				}))
			if entry.location.adding {
				ui.Text(locales.LocationType())
				kinds := []event.LocationKind{
					event.House,
					event.Village,
					event.Chest,
					event.Door,
					event.Seize,
					event.Shop,
				}
				labels := make([]string, len(kinds))
				for i, kind := range kinds {
					labels[i] = locales.Label(string(kind))
				}
				if !slices.Contains(labels, entry.location.template) {
					entry.location.template = labels[entry.location.kind]
				}
				binding.Choice(&entry.location.template, labels).
					Key("new-location-type").
					Style(style.Width(140)).
					Label(locales.LocationAdd() + " / " + locales.LocationType()).
					OnChange(func() {
						entry.location.kind = max(
							0,
							slices.Index(labels, entry.location.template),
						)
					})
				if v.mapErr != nil {
					ui.Button(locales.LocationAddOrigin()).
						OnClick(binding.Action(func() {
							v.placeLocation(state, entry, image.Point{})
						}))
				}
			}
			if entry.location.adding {
				ui.Button(locales.Cancel()).
					OnClick(binding.Action(func() {
						entry.location = locationInteraction{}
					}))
			}
		})
}

func (v *Page) placeLocation(
	state *editor.State,
	entry *eventState,
	point image.Point,
) {
	if state.Busy || !entry.data.Current(state.Session.Events) {
		return
	}
	index := entry.location.target
	if entry.location.adding {
		kinds := [...]event.LocationKind{
			event.House,
			event.Village,
			event.Chest,
			event.Door,
			event.Seize,
			event.Shop,
		}
		index = len(entry.data.Events())
		if state.SetErr(entry.data.AddLocation(
			state.Session.Events,
			kinds[entry.location.kind],
		)); state.Err != nil {
			return
		}
	}
	if state.SetErr(entry.data.SetLocationPosition(
		index,
		point,
	)); state.Err != nil {
		if entry.location.adding {
			_ = entry.data.Remove(index)
		}
		return
	}
	if entry.location.adding {
		entry.topology++
		entry.editText = nil
	}
	delete(entry.inputs, inputKey{index, event.LocationX})
	delete(entry.inputs, inputKey{index, event.LocationY})
	entry.selected, entry.lastSelected, entry.preview = index, -1, nil
	if entry.location.moving {
		entry.positionFocus.Focus()
	}
	entry.location = locationInteraction{}
}

func (v *Page) locationOverlay(
	state *editor.State,
	entry *eventState,
) mapview.Overlay {
	overlay := mapview.Overlay{}
	events := entry.data.Events()
	for i, condition := range events {
		if condition.Location.Kind == "" {
			continue
		}
		point := condition.Location.Position
		overlay.Regions = append(overlay.Regions, mapview.Region{
			Bounds:   image.Rect(point.X, point.Y, point.X+1, point.Y+1),
			Index:    i,
			Selected: i == entry.selected,
		})
	}
	if len(events) > 0 && entry.lastSelected != entry.selected {
		entry.lastSelected = entry.selected
		if events[entry.selected].Location.Kind != "" {
			overlay.Focus = new(events[entry.selected].Location.Position)
		}
	}
	overlay.Choose = func(point image.Point) {
		if entry.location.adding || entry.location.moving {
			v.placeLocation(state, entry, point)
			return
		}
		var matches []int
		for _, region := range overlay.Regions {
			if point.In(region.Bounds) {
				matches = append(matches, region.Index)
			}
		}
		if len(matches) > 0 {
			next := slices.Index(matches, entry.selected) + 1
			entry.selected = matches[next%len(matches)]
			entry.list.ScrollTo(entry.selected, style.Center)
		}
	}
	return overlay
}

func (v *Page) locationInspector(
	state *editor.State,
	entry *eventState,
) {
	condition := entry.data.Events()[entry.selected]
	disabled := state.Busy || !entry.data.Current(state.Session.Events)
	ui.Textf("%02X  %s", entry.selected, locationCaption(condition)).
		Style(style.FontWeight(style.Bold))
	fields := entry.data.Fields(entry.selected)
	ui.Column().Key(fmt.Sprintf("location-%d", entry.selected)).
		Style(style.Gap(12)).
		Children(func() {
			if len(fields) == 0 {
				ui.Text(locales.TurnOpaque()).
					Style(style.TextColor(style.Palette.TextMuted))
			} else {
				ui.Row().
					Style(style.Gap(8), style.Align(style.Center)).
					Children(func() {
						ui.Text(locales.DeployPosition()).
							Style(style.FontWeight(style.Bold), style.Grow(1))
						label := locales.LocationPlace()
						if entry.location.moving {
							label = locales.LocationCancelPosition()
						}
						ui.Button(label).Key("pick-position").
							Ref(&entry.positionFocus).
							Style(style.Width(160)).
							Disabled(disabled || v.mapErr != nil).
							OnClick(binding.Action(func() {
								if entry.location.moving {
									entry.location = locationInteraction{}
								} else {
									entry.location = locationInteraction{
										moving: true,
										target: entry.selected,
									}
								}
							}))
					})
				ui.Row().
					Style(style.Wrap(true), style.Gap(16)).
					Children(func() {
						for _, field := range fields[:2] {
							ui.Row().Key(field.ID).
								Style(style.Gap(6), style.Align(style.Center)).
								Children(func() {
									label := "X"
									if field.ID == event.LocationY {
										label = "Y"
									}
									ui.Text(label)
									v.eventNumber(state, entry, field)
								})
						}
					})
				if entry.location.moving {
					ui.Text(
						locales.LocationMovePosition(
							fmt.Sprintf("%02X", entry.location.target),
						),
					).Key("position-prompt")
				}
				components.FieldCell(locales.Label(event.EventFlag), "", func() {
					v.eventNumber(state, entry, fields[2])
				}).
					Style(style.Width(components.CompactFieldWidth))
				if condition.Flag == 0 {
					ui.Text(locales.LocationRepeat()).
						Tooltip(locales.LocationRepeatHelp()).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
				}
			}
			ui.Column().
				Key("trigger").
				Style(style.Gap(10), style.Padding(12, 0, 0, 0), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0)).
				Children(func() {
					title := locales.LocationContent()
					switch condition.OperandKind {
					case event.ConditionScript:
						title = locales.ScriptEditor()
						if _, created := entry.data.Dialog(
							entry.selected,
						); created ||
							len(condition.Texts) > 0 {
							title = locales.LocationDialogue()
						}
					case event.ShopTarget:
						title = locales.ShopInventory()
					case event.RewardTarget, event.RandomRewardTarget:
						title = locales.LocationReward()
					}
					ui.Text(title).Style(style.FontWeight(style.Bold))
					switch condition.OperandKind {
					case event.ConditionScript:
						if id, created := entry.data.Dialog(
							entry.selected,
						); created {
							v.dialogueContent(state, entry, id)
						} else {
							if condition.Script == 1 {
								ui.Text(locales.LocationNativeAction())
							}
							v.locationTexts(state, entry, condition)
						}
						v.eventLinks(state, condition)
						ui.Row().
							Style(style.Wrap(true), style.Gap(8)).
							Children(func() {
								ui.Button(locales.LocationOpenScript()).
									Tooltip(locales.LocationScriptHelp()).
									Disabled(disabled || entry.data.Modified() || condition.Script < 0xC0 || condition.Address == 0 || v.nav.OpenScript == nil).
									OnClick(binding.Action(func() {
										v.nav.OpenScript(
											v.chapter,
											condition.Address+4,
										)
									}))
							})
						ui.Column().Key("change-script").Children(func() {
							v.conditionScript(state, entry, condition)
						})
					case event.RewardTarget:
						v.locationReward(state, entry, condition, fields)
					case event.ShopTarget:
						v.shopInventory(state, entry, condition)
					case event.RandomRewardTarget:
						ui.Text(locales.LocationResourceReadonly())
					case event.NoTarget:
						ui.Text(locales.LocationNativeAction())
					}
				})
		})
}

func (v *Page) locationReward(
	state *editor.State,
	entry *eventState,
	condition event.Condition,
	fields []records.Field,
) {
	location := condition.Location
	if location.Item == location.GoldItem {
		ui.Textf("%s: %d", locales.ChestGold(), location.Money)
	} else {
		ui.Textf(
			"%04X · %s",
			location.Item,
			nameOf(state.Session, records.Items, location.Item),
		)
	}
	components.FieldFlow().Children(func() {
		for _, field := range fields[3:] {
			components.FieldCell(locales.Label(field.ID), locales.ChestRewardHelp(), func() {
				v.eventNumber(state, entry, field)
			}).
				Style(style.Width(116))
		}
	})
	ui.Row().Children(func() {
		ui.Button(locales.ChestUseGold()).
			Disabled(state.Busy || !entry.data.Current(state.Session.Events) || location.Item == location.GoldItem).
			OnClick(binding.Action(func() {
				state.SetErr(entry.data.SetChestReward(
					entry.selected,
					location.GoldItem,
					max(location.GoldMinimum, location.Money),
				))
				if state.Err == nil {
					entry.preview = nil
					delete(
						entry.inputs,
						inputKey{entry.selected, event.ChestItem},
					)
					delete(
						entry.inputs,
						inputKey{entry.selected, event.ChestMoney},
					)
				}
			}))
	})
	ui.Textf("%s: %d–65535 · %s: 1–%d", locales.ChestGold(), location.GoldMinimum, locales.Label(event.ChestItem), location.ItemMaximum).
		Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted)).
		Tooltip(locales.ChestRewardHelp())
}

func (v *Page) locationTexts(
	state *editor.State,
	entry *eventState,
	condition event.Condition,
) {
	eventTexts(state, entry, condition, v.nav.OpenText)
}
