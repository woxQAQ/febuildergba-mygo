package chapters

import (
	"fmt"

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

type triggerState struct {
	table    event.Table
	index    int
	selected int
	list     binding.Cursor
	newType  string
}

type triggerRow struct {
	table     event.Table
	index     int
	condition event.Condition
}

func triggerCaption(row triggerRow) (kind, condition string) {
	if row.table == event.TurnEvents {
		if row.condition.Kind != 2 {
			return locales.DeployTurnEvent(), fmt.Sprintf(
				"0x%02X",
				row.condition.Kind,
			)
		}
		return locales.TurnEvents(), turnInterval(
			row.condition.Start,
			row.condition.End,
		) + " / " + phaseLabel(
			row.condition.Phase,
		)
	}
	if row.condition.Kind == 0x0B {
		return locales.AreaEvents(), fmt.Sprintf(
			"%d,%d → %d,%d",
			row.condition.X1,
			row.condition.Y1,
			row.condition.X2,
			row.condition.Y2,
		)
	}
	return locales.ChapterAlwaysConditions(), objectiveConditionCaption(
		row.condition,
	)
}

func (v *Page) triggerEditor(
	state *editor.State,
	row records.Row,
	width float32,
) {
	selection := v.triggers[row.ID]
	if selection == nil {
		selection = &triggerState{}
		v.triggers[row.ID] = selection
	}
	entries := make(map[event.Table]*eventState, 2)
	var rows []triggerRow
	for _, table := range []event.Table{event.TurnEvents, event.AlwaysEvents} {
		entry, err := v.eventDraft(state, eventKey{row.ID, table})
		if err != nil {
			ui.Text(v.labelsFor(table).title + ": " + components.ErrorText(err)).
				Style(style.TextColor(style.Palette.Danger)).
				Tooltip(err.Error())
			continue
		}
		entries[table] = entry
		for index, condition := range entry.data.Events() {
			rows = append(rows, triggerRow{table, index, condition})
		}
	}
	selection.selected = min(selection.selected, max(0, len(rows)-1))
	for index, item := range rows {
		if item.table == selection.table && item.index == selection.index {
			selection.selected = index
			break
		}
	}
	if len(rows) > 0 {
		item := rows[selection.selected]
		selection.table, selection.index = item.table, item.index
		entries[item.table].selected = item.index
	}
	ui.Column().Key(selection).Style(style.Gap(12)).Children(func() {
		if entry := entries[event.AlwaysEvents]; entry != nil {
			v.objectiveSummary(state, row, entry)
		}
		mapWorkspace(width, func() {
			if len(rows) == 0 {
				v.renderMap(state, row, mapview.Overlay{})
				return
			}
			entry := entries[selection.table]
			v.eventScene(state, row, entry, func() {
				selection.index = entry.selected
			})
		}, func() {
			c := ui.Current()
			ui.Text(locales.ChapterTriggers()).
				Style(style.FontWeight(style.Bold))
			if len(rows) > 0 {
				selection.list.Selected = &selection.selected
				selection.list.Key = func(index int) any {
					return struct {
						table event.Table
						index int
					}{rows[index].table, rows[index].index}
				}
				binding.Table(&selection.list, []ui.TableColumn{
					{
						ID:    "type",
						Title: locales.ChapterTriggerType(),
						Width: 110,
						Fixed: true,
					},
					{
						ID:    "condition",
						Title: locales.ChapterTriggerCondition(),
					},
					{
						ID:    "flag",
						Title: locales.Label(event.EventFlag),
						Width: 76,
						Fixed: true,
					},
				}, len(rows), func(index, column int) {
					kind, condition := triggerCaption(rows[index])
					switch column {
					case 0:
						ui.Text(kind).Style(style.SingleLine(true))
					case 1:
						ui.Text(condition).
							Style(style.SingleLine(true)).
							Tooltip(condition)
					case 2:
						ui.Textf("0x%04X", rows[index].condition.Flag).
							Style(style.FontFeatures("tnum"))
					}
				}).Key("triggers").
					Style(style.Height(min(220, ui.Untrack(c.Theme).Space(9)*float32(len(rows)+1)))).
					Label(locales.ChapterTriggers()).OnChange(func() {
					item := rows[selection.selected]
					selection.table, selection.index = item.table, item.index
					entries[item.table].selected = item.index
				})
			}
			v.triggerActions(state, selection, entries, len(rows) > 0)
			if entry := entries[selection.table]; entry != nil &&
				len(entry.data.Events()) > 0 {
				ui.Column().Key(eventKey{row.ID, selection.table}).
					Style(style.Gap(8)).
					Children(func() {
						if !entry.data.Current(state.Session.Events) {
							ui.Text(locales.DeployStale()).
								Style(style.TextColor(style.Palette.Danger))
						}
						v.eventDetails(state, row, entry)
					})
			}
			for _, table := range []event.Table{event.TurnEvents, event.AlwaysEvents} {
				entry := entries[table]
				if entry == nil ||
					!entry.data.Modified() && !entry.invalid() &&
						entry.data.Current(state.Session.Events) {
					continue
				}
				ui.Column().Key(table).Style(style.Gap(8)).Children(func() {
					ui.Text(v.labelsFor(table).title).
						Style(style.FontWeight(style.Bold))
					v.eventActions(state, row, entry)
				})
			}
		})
	})
}

func (v *Page) triggerActions(
	state *editor.State,
	selection *triggerState,
	entries map[event.Table]*eventState,
	hasSelection bool,
) {
	templates := []struct {
		label     string
		help      string
		table     event.Table
		objective bool
		template  event.ObjectiveTemplate
	}{
		{locales.TurnAdd(), locales.TurnNewHelp(), event.TurnEvents, false, 0},
		{locales.AreaAdd(), locales.AreaScope(), event.AlwaysEvents, false, 0},
		{
			locales.ObjectiveAddBoss(),
			locales.ObjectiveBossHelp(),
			event.AlwaysEvents,
			true,
			event.BossVictory,
		},
		{
			locales.ObjectiveAddRout(),
			locales.ObjectiveRoutHelp(),
			event.AlwaysEvents,
			true,
			event.RoutVictory,
		},
		{
			locales.ObjectiveAddFailure(),
			locales.ObjectiveFailureHelp(),
			event.AlwaysEvents,
			true,
			event.FlagFailure,
		},
	}
	labels := make([]string, len(templates))
	choice := 0
	for index, template := range templates {
		labels[index] = template.label
		if selection.newType == template.label {
			choice = index
		}
	}
	selection.newType = labels[choice]
	item := templates[choice]
	entry := entries[item.table]
	available := entry != nil && entry.data.Current(state.Session.Events)
	if available && item.objective {
		available = false
		kind := event.ChapterEndingScript
		if item.template == event.FlagFailure {
			kind = event.GameOverScript
		}
		for _, script := range entry.data.Scripts() {
			available = available || script.Kind == kind
		}
	}
	ui.Row().
		Key("trigger-actions").
		Style(style.Wrap(true), style.Gap(6)).
		Children(func() {
			binding.Choice(&selection.newType, labels).Key("new-type").
				Label(locales.ChapterTriggerNewType()).
				Style(style.Width(210), style.MaxWidth(style.Percent(100))).
				Disabled(state.Busy)
			components.ActionButton(icons.Lucide.Plus(), item.label).
				Tooltip(item.help).
				Disabled(state.Busy || !available).
				OnClick(binding.Action(func() {
					var err error
					if item.objective {
						err = entry.data.AddObjective(
							state.Session.Events,
							item.template,
						)
					} else {
						err = entry.data.Add(state.Session.Events)
					}
					if state.SetErr(err); err == nil {
						entry.selected = len(entry.data.Events()) - 1
						entry.preview = nil
						selection.table, selection.index = item.table, entry.selected
					}
				}))
			selected := entries[selection.table]
			components.ActionButton(icons.Lucide.Trash(), locales.EventDeleteSelected()).
				Disabled(state.Busy || !hasSelection || selected == nil || !selected.data.Current(state.Session.Events)).
				OnClick(binding.Action(func() {
					if state.SetErr(
						selected.removeSelected(),
					); state.Err == nil {
						selection.index = min(
							selection.index,
							max(0, len(selected.data.Events())-1),
						)
					}
				}))
		})
}
