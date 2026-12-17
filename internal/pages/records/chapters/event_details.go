package chapters

import (
	"fmt"
	"image"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (v *Page) eventDetails(
	state *editor.State,
	row records.Row,
	entry *eventState,
) {
	events := entry.data.Events()
	condition := events[entry.selected]
	objective := entry.data.Table() == event.AlwaysEvents &&
		condition.Kind != 0x0B
	ui.Column().Key(fmt.Sprintf("condition-%d", entry.selected)).
		Style(style.Gap(8)).
		Children(func() {
			v.eventFields(state, entry)
			switch {
			case objective:
				v.objectiveDetails(state, entry, condition)
			case entry.data.Table() == event.TalkEvents:
				v.talkDetails(state, entry, condition)
			default:
				v.eventLinks(state, condition)
				if unit := v.eventUnit(entry); unit != nil {
					ui.Text(locales.TurnNewUnits()).
						Style(style.FontWeight(style.Bold)).
						Tooltip(locales.TurnNewHelp())
					v.unitInspector(state, unit)
				}
			}
			if !objective && v.nav.OpenScript != nil &&
				condition.Address > 0 &&
				condition.Script >= 0xC0 {
				ui.Row().Children(func() {
					ui.Button(locales.ScriptEditor()).Disabled(state.Busy).
						OnClick(binding.Action(func() {
							v.nav.OpenScript(row.ID, condition.Address+4)
						}))
				})
			}
		})
}

func (v *Page) eventUnit(entry *eventState) *entryDraft {
	data := entry.data.Deployment(entry.selected)
	if data == nil {
		return nil
	}
	unit := entry.units[data]
	if unit == nil {
		unit = &entryDraft{
			data:         data,
			lastSelected: -1,
		}
		entry.units[data] = unit
	}
	return unit
}

func (v *Page) eventScene(
	state *editor.State,
	row records.Row,
	entry *eventState,
	selected func(),
) {
	events := entry.data.Events()
	condition := events[entry.selected]
	overlay := areaOverlay(entry, events)
	if choose := overlay.Choose; choose != nil {
		overlay.Choose = func(point image.Point) {
			choose(point)
			selected()
		}
	}
	if unit := v.eventUnit(entry); unit != nil {
		v.renderMap(state, row, v.unitMap(unit, overlay.Regions))
		v.placeActions(state, unit)
	} else {
		v.renderMap(state, row, overlay)
	}
	if entry.data.Table() == event.AlwaysEvents && condition.Kind == 0x0B {
		v.areaControls(state, entry, condition)
	}
}

func (v *Page) eventFields(
	state *editor.State,
	entry *eventState,
) {
	fields := entry.data.Fields(entry.selected)
	if len(fields) == 0 {
		ui.Text(locales.TurnOpaque()).
			Style(style.TextColor(style.Palette.TextMuted))
		return
	}
	ui.Row().Key("condition-fields").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Wrap(true), style.Gap(12), style.Align(style.Start)).
		Children(func() {
			for _, field := range fields {
				basis := float32(132)
				switch field.ID {
				case event.TalkInitiator, event.TalkTarget:
					basis = 240
				case event.TurnPhase, event.TurnRoute, event.TalkMode:
					basis = 176
				}
				ui.Column().Key(field.ID).
					Style(style.Basis(basis), style.Grow(1), style.MinWidth(0), style.MaxWidth(style.Percent(
						100)), style.Gap(4)).
					Children(func() {
						ui.Text(locales.Label(field.ID)).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted)).
							Tooltip(v.conditionHelp(entry))
						ui.Row().
							Style(style.Gap(4), style.Align(style.Center)).
							Children(func() {
								v.eventNumber(state, entry, field)
								if field.ID == event.TalkInitiator ||
									field.ID == event.TalkTarget {
									value, _ := entry.data.Value(
										entry.selected,
										field.ID,
									)
									_, target, _, err := state.Session.Records.Resolve(
										records.Units,
										int(value),
										"id",
									)
									components.ReferenceLink(
										locales.OpenReference(
											characterCaption(
												state.Session,
												int(value),
												false,
											),
										),
										state.Busy || value == 0 || err != nil ||
											v.nav.Jump == nil,
										func() {
											v.nav.Jump(records.Units, target.ID)
										},
									)
								}
							})
					})
			}
		})
}

func eventTexts(
	state *editor.State,
	entry *eventState,
	event event.Condition,
	openText func(uint16),
) {
	components.TextReferences(
		state,
		&entry.textReference,
		event.Texts,
		openText,
	)
}
