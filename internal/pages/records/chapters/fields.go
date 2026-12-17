package chapters

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/deployment"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type inputKey struct {
	index int
	field string
}

type numberDraft struct {
	text    string
	value   int64
	invalid bool
}

func (v *Page) fields(
	state *editor.State,
	entry *entryDraft,
) {
	ui.Row().Key("unit-fields").
		Style(style.Wrap(true), style.Gap(16), style.Align(style.Start)).
		Children(func() {
			for _, group := range []string{records.GroupGeneral, "deploy_position", "items", "deploy_ai"} {
				var fields []deployment.Field
				for _, field := range entry.data.Fields() {
					if field.Group == group ||
						group == "deploy_position" &&
							field.Group == records.GroupAdvanced {
						fields = append(fields, field)
					}
				}
				basis := float32(300)
				switch group {
				case "deploy_position":
					basis = 260
				case "deploy_ai":
					basis = 220
				}
				ui.Column().Key(group).
					Style(style.Basis(basis), style.Grow(1), style.MinWidth(0), style.MaxWidth(style.Percent(
						100)), style.Gap(6)).
					Children(func() {
						ui.Text(locales.Label(group)).
							Style(style.FontWeight(style.Bold))
						if group == "deploy_position" {
							v.positionFields(state, entry, fields)
							return
						}
						ui.Row().
							Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
							Children(func() {
								for _, field := range fields {
									v.unitField(state, entry, field)
								}
							})
					})
			}
		})
}

func (v *Page) unitField(
	state *editor.State,
	entry *entryDraft,
	field deployment.Field,
) {
	kind := records.Kind("")
	switch field.ID {
	case "deploy_character", "deploy_leader":
		kind = records.Units
	case "deploy_class":
		kind = records.Classes
	case "deploy_item_1", "deploy_item_2", "deploy_item_3", "deploy_item_4":
		kind = records.Items
	}
	if kind != "" {
		ui.Row().Key(field.ID).
			Style(style.Width(style.Percent(100)), style.Gap(6), style.Align(style.Center)).
			Children(func() {
				ui.Text(locales.Label(field.ID)).
					Style(style.MinWidth(76), style.NoShrink(true))
				v.unitReference(state, entry, field, kind)
			})
		return
	}
	ui.Row().
		Key(field.ID).
		Style(style.Gap(6), style.Align(style.Center)).
		Children(func() {
			if field.ID == "deploy_autolevel" {
				value, _ := entry.data.Value(entry.selected, field.ID)
				enabled := value != 0
				binding.Checkbox(&enabled, locales.Label(field.ID)).
					Key("value").
					Label(locales.Deployments() + " / " + locales.Label(field.ID)).
					Tooltip(locales.DeployPositionHelp()).
					Disabled(state.Busy || !entry.data.Current(state.Session.Deployments)).
					OnChange(func() {
						var value int64
						if enabled {
							value = 1
						}
						state.SetErr(
							entry.data.Set(entry.selected, field.ID, value),
						)
						entry.preview = nil
					})
				return
			}
			ui.Text(locales.Label(field.ID)).
				Tooltip(locales.DeployPositionHelp())
			if field.ID == "deploy_faction" {
				v.unitFaction(state, entry, field)
			} else {
				v.number(state, entry, field)
			}
		})
}

func (v *Page) positionFields(
	state *editor.State,
	entry *entryDraft,
	fields []deployment.Field,
) {
	for _, pair := range []struct {
		label string
		x     string
		y     string
	}{
		{locales.DeployStart(), "deploy_start_x", "deploy_start_y"},
		{locales.DeployEnd(), "deploy_end_x", "deploy_end_y"},
	} {
		ui.Row().
			Key(pair.x).
			Style(style.Gap(6), style.Align(style.Center)).
			Children(func() {
				ui.Text(pair.label).
					Style(style.Width(76), style.NoShrink(true)).
					Tooltip(locales.DeployPositionHelp())
				for _, field := range fields {
					if field.ID != pair.x && field.ID != pair.y {
						continue
					}
					ui.Row().Key(field.ID).
						Style(style.Gap(4), style.Align(style.Center)).
						Children(func() {
							axis := "X"
							if field.ID == pair.y {
								axis = "Y"
							}
							ui.Text(axis)
							v.number(state, entry, field)
						})
				}
			})
	}
	for _, field := range fields {
		if field.Group != records.GroupAdvanced {
			continue
		}
		ui.Row().
			Key(field.ID).
			Style(style.Gap(6), style.Align(style.Center)).
			Children(func() {
				ui.Text(locales.Label(field.ID)).
					Style(style.Width(76)).
					Tooltip(locales.DeployPositionHelp())
				v.number(state, entry, field)
			})
	}
}

func (v *Page) unitReference(
	state *editor.State,
	entry *entryDraft,
	field deployment.Field,
	kind records.Kind,
) {
	if entry.inputs == nil {
		entry.inputs = make(map[inputKey]*numberDraft)
	}
	unit := entry.selected
	value, _ := entry.data.Value(unit, field.ID)
	rows := make(map[int64]string)
	if table := state.Session.Records.Table(
		kind,
	); table != nil &&
		table.Err == nil {
		for _, row := range table.Rows {
			rows[int64(row.ID)] = row.Name
		}
	}
	choices := make([]string, 0, field.Max-field.Min+1)
	for id := field.Min; id <= field.Max; id++ {
		name := rows[id]
		if id == 0 {
			name = locales.DeployNoReference()
			if field.ID == "deploy_class" {
				name = locales.DeployInheritClass()
			}
		}
		caption := fmt.Sprintf("%02X", id)
		if name != "" {
			caption += " · " + name
		}
		choices = append(choices, caption)
	}
	key := inputKey{unit, field.ID}
	draft := entry.inputs[key]
	if draft == nil {
		draft = &numberDraft{}
		entry.inputs[key] = draft
	}
	if draft.value != value || !slices.Contains(choices, draft.text) {
		draft.text, draft.value = choices[value-field.Min], value
	}
	components.TextDraft(state,
		binding.Combobox(&draft.text, choices).Key("value").
			Style(style.Grow(1), style.MinWidth(0), style.Height(26)).
			Tooltip(draft.text).
			Label(locales.Deployments()+" / "+locales.Label(field.ID)).
			Disabled(state.Busy || !entry.data.Current(state.Session.Deployments)).
			OnChange(func() {
				if index := slices.Index(choices, draft.text); index >= 0 {
					selected := int64(index) + field.Min
					state.SetErr(entry.data.Set(unit, field.ID, selected))
					draft.value = selected
					entry.preview = nil
				}
			}),
	)
	_, target, _, err := state.Session.Records.Resolve(kind, int(value), "id")
	components.ReferenceLink(
		locales.OpenReference(fmt.Sprintf("%02X · %s", value, target.Name)),
		state.Busy || value == 0 || err != nil || v.nav.Jump == nil,
		func() {
			v.nav.Jump(kind, int(value))
		},
	)
}

func (v *Page) unitFaction(
	state *editor.State,
	entry *entryDraft,
	field deployment.Field,
) {
	if entry.inputs == nil {
		entry.inputs = make(map[inputKey]*numberDraft)
	}
	choices := []string{
		locales.DeployFactionPlayer(),
		locales.DeployFactionAlly(),
		locales.DeployFactionEnemy(),
		locales.DeployFactionReserved(),
	}
	unit := entry.selected
	value, _ := entry.data.Value(unit, field.ID)
	key := inputKey{unit, field.ID}
	draft := entry.inputs[key]
	if draft == nil {
		draft = &numberDraft{}
		entry.inputs[key] = draft
	}
	if draft.value != value || !slices.Contains(choices, draft.text) {
		draft.text, draft.value = choices[value], value
	}
	binding.Choice(&draft.text, choices).Key("value").
		Style(style.Width(110), style.MaxWidth(style.Percent(
			100))).
		Label(locales.Deployments() + " / " + locales.Label(field.ID)).
		Disabled(state.Busy || !entry.data.Current(state.Session.Deployments)).
		OnChange(func() {
			if index := slices.Index(choices, draft.text); index >= 0 {
				state.SetErr(entry.data.Set(unit, field.ID, int64(index)))
				draft.value = int64(index)
				entry.preview = nil
			}
		})
}

func (v *Page) number(
	state *editor.State,
	entry *entryDraft,
	field deployment.Field,
) {
	v.deploymentNumber(state, entry, field)
}

func (v *Page) deploymentNumber(
	state *editor.State,
	entry *entryDraft,
	field deployment.Field,
) {
	unit := entry.selected
	key := inputKey{unit, field.ID}
	value, _ := entry.data.Value(unit, field.ID)
	if entry.inputs == nil {
		entry.inputs = make(map[inputKey]*numberDraft)
	}
	draft := entry.inputs[key]
	if draft == nil {
		draft = &numberDraft{
			text:  strconv.FormatInt(value, 10),
			value: value,
		}
		entry.inputs[key] = draft
	}
	if draft.value != value {
		draft.text = strconv.FormatInt(value, 10)
		draft.value, draft.invalid = value, false
	}
	control := components.TextDraft(
		state,
		binding.Text(&draft.text, ui.TextInput).Key("value").
			Style(style.Width(58), style.Height(26), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End), style.TextColor(style.Palette.Text)).
			Label(locales.Deployments()+" / "+locales.Label(field.ID)).
			Disabled(state.Busy || !entry.data.Current(state.Session.Deployments)).
			OnChange(func() {
				parsed, err := input.ParseInteger(draft.text)
				if err != nil || parsed < field.Min || parsed > field.Max {
					draft.invalid = true
					entry.preview = nil
					return
				}
				if err := entry.data.Set(unit, field.ID, parsed); err != nil {
					state.SetErr(err)
					draft.invalid = true
					return
				}
				draft.value, draft.invalid = parsed, false
				entry.preview = nil
			}),
	)
	if draft.invalid {
		message := fmt.Sprintf(
			"%s: %d…%d",
			locales.AllowedRange(),
			field.Min,
			field.Max,
		)
		control.Error(message).Tooltip(message)
	}
}

func (v *Page) eventNumber(
	state *editor.State,
	entry *eventState,
	field records.Field,
) {
	if field.ID == event.TalkInitiator || field.ID == event.TalkTarget {
		v.talkCharacter(state, entry, field)
		return
	}
	if field.ID == event.TurnPhase || field.ID == event.TurnRoute ||
		field.ID == event.TalkMode {
		v.eventChoice(state, entry, field)
		return
	}
	if entry.inputs == nil {
		entry.inputs = make(map[inputKey]*numberDraft)
	}
	key := inputKey{entry.selected, field.ID}
	value, _ := entry.data.Value(entry.selected, field.ID)
	draft := entry.inputs[key]
	if draft == nil {
		text := strconv.FormatInt(value, 10)
		if field.Hex {
			text = fmt.Sprintf("0x%X", value)
		}
		draft = &numberDraft{
			text:  text,
			value: value,
		}
		entry.inputs[key] = draft
	}
	low, high := field.Bounds()
	if entry.data.Table() == event.LocationEvents {
		location := entry.data.Events()[entry.selected].Location
		if field.ID == event.ChestItem {
			low, high = 1, int64(location.ItemMaximum)
		}
		if field.ID == event.ChestMoney && location.Item == location.GoldItem {
			low = int64(location.GoldMinimum)
		}
	}
	control := components.TextDraft(
		state,
		binding.Text(&draft.text, ui.TextInput).Key("value").
			Style(style.Width(92), style.Height(26), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).
			Label(v.labelsFor(entry.data.Table()).title+" / "+locales.Label(field.ID)).
			Disabled(state.Busy || !entry.data.Current(state.Session.Events)).
			OnChange(func() {
				parsed, err := input.ParseInteger(draft.text)
				entry.preview = nil
				if err != nil || parsed < low || parsed > high {
					draft.invalid = true
					return
				}
				if state.SetErr(entry.data.Set(
					entry.selected,
					field.ID,
					parsed,
				)); state.Err != nil {
					draft.invalid = true
					return
				}
				draft.value, draft.invalid = parsed, false
			}),
	)
	if draft.invalid {
		control.Error(
			fmt.Sprintf("%s: %d…%d", locales.AllowedRange(), low, high),
		)
	}
}

func (v *Page) eventChoice(
	state *editor.State,
	entry *eventState,
	field records.Field,
) {
	if entry.inputs == nil {
		entry.inputs = make(map[inputKey]*numberDraft)
	}
	values := []int64{0, 0x40, 0x80}
	labels := []string{
		locales.TurnPhasePlayer(),
		locales.TurnPhaseAlly(),
		locales.TurnPhaseEnemy(),
	}
	if field.ID == event.TalkMode {
		values = []int64{0, 3}
		labels = []string{locales.TalkModeNone(), locales.TalkModeFlag()}
		if field.Width == 1 {
			values = []int64{0, 1, 2, 3}
			labels = []string{
				locales.TalkModeNone(),
				locales.TurnRouteEliwood(),
				locales.TurnRouteHector(),
				locales.TalkModeFlag(),
			}
		}
	}
	if field.ID == event.TurnRoute {
		values = []int64{0, 1, 2, 3, 4, 5}
		labels = []string{
			locales.TurnRouteAny(),
			locales.TurnRouteEliwood(),
			locales.TurnRouteHector(),
			locales.TurnRouteEliwoodHard(),
			locales.TurnRouteHectorHard(),
			locales.TurnRouteHard(),
		}
	}
	value, _ := entry.data.Value(entry.selected, field.ID)
	selected := slices.Index(values, value)
	if selected < 0 {
		selected = len(values)
		values = append(values, value)
		labels = append(labels, fmt.Sprintf("0x%X", value))
	}
	key := inputKey{entry.selected, field.ID}
	draft := entry.inputs[key]
	if draft == nil {
		draft = &numberDraft{}
		entry.inputs[key] = draft
	}
	// Resolve captions each frame so locale switches preserve the encoded value.
	if draft.value != value || !slices.Contains(labels, draft.text) {
		draft.text, draft.value = labels[selected], value
	}
	binding.Choice(&draft.text, labels).Key("value").
		Style(style.Width(180), style.MaxWidth(style.Percent(
			100))).
		Label(v.labelsFor(entry.data.Table()).title + " / " + locales.Label(field.ID)).
		Disabled(state.Busy || !entry.data.Current(state.Session.Events)).
		OnChange(func() {
			if index := slices.Index(labels, draft.text); index >= 0 {
				state.SetErr(entry.data.Set(
					entry.selected,
					field.ID,
					values[index],
				))
				entry.preview = nil
			}
		})
}
