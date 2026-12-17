package chapters

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/deployment"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/shop"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/shopview"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type eventKey struct {
	chapter int
	table   event.Table
}

type eventState struct {
	data          *event.ConditionDraft
	preview       *event.ConditionPlan
	selected      int
	lastSelected  int
	list          binding.Cursor
	inputs        map[inputKey]*numberDraft
	units         map[*deployment.Draft]*entryDraft
	generations   map[*deployment.Draft]uint64
	content       components.DialogueContent
	topology      uint64
	editText      *dialogueTextNavigation
	textReference string
	location      locationInteraction
	positionFocus ui.Element
	shops         map[*shop.Draft]*shopview.View
}

type eventLabels struct {
	title        string
	add          string
	remove       string
	scope        string
	preview      string
	reload       string
	apply        string
	previewScope string
	help         string
}

func (v *Page) labelsFor(table event.Table) eventLabels {
	if table == event.LocationEvents {
		return eventLabels{
			title:        locales.LocationEvents(),
			add:          locales.LocationAdd(),
			remove:       locales.LocationRemove(),
			scope:        locales.LocationScope(),
			preview:      locales.LocationPreview(),
			reload:       locales.LocationReload(),
			apply:        locales.LocationApply(),
			previewScope: locales.LocationPreviewScope(),
			help:         locales.LocationHelp(),
		}
	}
	if table == event.TalkEvents {
		return eventLabels{
			title:        locales.TalkEvents(),
			add:          locales.TalkAdd(),
			remove:       locales.TalkRemove(),
			scope:        locales.TalkScope(),
			preview:      locales.TalkPreview(),
			reload:       locales.TalkReload(),
			apply:        locales.TalkApply(),
			previewScope: locales.TalkPreviewScope(),
			help:         locales.TalkConditionHelp(),
		}
	}
	if table == event.AlwaysEvents {
		return eventLabels{
			title:        locales.ChapterAlwaysConditions(),
			add:          locales.AreaAdd(),
			remove:       locales.AreaRemove(),
			scope:        locales.AreaScope(),
			preview:      locales.ChapterConditionsPreview(),
			reload:       locales.ChapterConditionsReload(),
			apply:        locales.ChapterConditionsApply(),
			previewScope: locales.AreaPreviewScope(),
			help:         locales.AreaConditionHelp(),
		}
	}
	return eventLabels{
		title:        locales.TurnEvents(),
		add:          locales.TurnAdd(),
		remove:       locales.TurnRemove(),
		scope:        locales.TurnScope(),
		preview:      locales.TurnPreview(),
		reload:       locales.TurnReload(),
		apply:        locales.TurnApply(),
		previewScope: locales.TurnPreviewScope(),
		help:         locales.TurnConditionHelp(),
	}
}

func (v *Page) eventDraft(
	state *editor.State,
	key eventKey,
) (*eventState, error) {
	entry := v.events[key]
	pendingCell := false
	if entry != nil {
		for _, unit := range entry.units {
			pendingCell = pendingCell || unit.pendingPathInput()
		}
	}
	if entry != nil && !pendingCell && !entry.data.Modified() &&
		!entry.invalid() &&
		!entry.data.Current(state.Session.Events) {
		delete(v.events, key)
		entry = nil
	}
	if entry == nil {
		data, err := state.Session.Events.NewConditions(key.chapter, key.table)
		if err != nil {
			return nil, err
		}
		entry = &eventState{
			data:         data,
			lastSelected: -1,
			units:        make(map[*deployment.Draft]*entryDraft),
		}
		for i := range data.Events() {
			if len(data.Fields(i)) > 0 &&
				(key.table != event.AlwaysEvents || data.Events()[i].Kind == 11) {
				entry.selected = i
				break
			}
		}
		v.events[key] = entry
	}
	for units, generation := range entry.generations {
		if units.Generation() != generation {
			entry.preview = nil
			break
		}
	}
	return entry, nil
}

func (e *eventState) invalid() bool {
	for i := range e.data.Events() {
		if inventory, err := e.data.Shop(i); err == nil {
			if state := e.shops[inventory]; state != nil && state.Invalid() {
				return true
			}
		}
		if id, created := e.data.Dialog(i); created && id == 0 {
			return true
		}
	}
	for _, input := range e.inputs {
		if input.invalid {
			return true
		}
	}
	for _, unit := range e.units {
		if unit.invalid() {
			return true
		}
	}
	return false
}

func (e *eventState) removeSelected() error {
	units := e.data.Deployment(e.selected)
	inventory, _ := e.data.Shop(e.selected)
	if err := e.data.Remove(e.selected); err != nil {
		return err
	}
	e.topology++
	e.editText = nil
	delete(e.units, units)
	delete(e.shops, inventory)
	delete(e.generations, units)
	inputs := make(map[inputKey]*numberDraft, len(e.inputs))
	for key, draft := range e.inputs {
		if key.index == e.selected {
			continue
		}
		if key.index > e.selected {
			key.index--
		}
		inputs[key] = draft
	}
	e.preview, e.inputs = nil, inputs
	e.lastSelected = -1
	e.location = locationInteraction{}
	return nil
}

func phaseLabel(value int) string {
	switch value {
	case 0:
		return locales.TurnPhasePlayer()
	case 0x40:
		return locales.TurnPhaseAlly()
	case 0x80:
		return locales.TurnPhaseEnemy()
	default:
		return fmt.Sprintf("0x%04X", value)
	}
}

func (v *Page) talkEditor(
	state *editor.State,
	row records.Row,
) {
	key := eventKey{row.ID, event.TalkEvents}
	entry, err := v.eventDraft(state, key)
	if err != nil {
		ui.Text(components.ErrorText(err)).
			Style(style.TextColor(style.Palette.Danger)).
			Tooltip(err.Error())
		return
	}
	labels := v.labelsFor(event.TalkEvents)
	stale := !entry.data.Current(state.Session.Events)
	events := entry.data.Events()
	entry.selected = min(entry.selected, max(0, len(events)-1))
	ui.Column().Key(key).Style(style.Gap(12)).Children(func() {
		if stale {
			ui.Text(locales.DeployStale()).
				Style(style.TextColor(style.Palette.Danger))
		}
		ui.Row().
			Style(style.Wrap(true), style.Gap(6), style.Align(style.Center)).
			Children(func() {
				ui.Text(labels.title).
					Style(style.FontWeight(style.Bold), style.Grow(1))
				ui.Button(labels.add).Tooltip(labels.scope).
					Disabled(state.Busy || stale).
					OnClick(binding.Action(func() {
						if state.SetErr(
							entry.data.Add(state.Session.Events),
						); state.Err == nil {
							entry.topology++
							entry.editText = nil
							entry.selected = len(entry.data.Events()) - 1
							entry.preview = nil
						}
					}))
				components.ActionButton(icons.Lucide.Trash(), labels.remove).
					Disabled(state.Busy || stale || len(events) == 0).
					OnClick(binding.Action(func() {
						state.SetErr(entry.removeSelected())
					}))
			})
		v.eventTable(entry, events, state.Session)
		if len(events) > 0 {
			v.eventDetails(state, row, entry)
		} else {
			ui.Text(locales.TalkEmpty()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		}
		v.eventActions(state, row, entry)
	})
	v.dialogueChoiceView(state)
}

func (v *Page) eventTable(
	entry *eventState,
	events []event.Condition,
	session *game.Session,
) {
	c := ui.Current()
	if len(events) == 0 {
		return
	}
	entry.list.Selected = &entry.selected
	entry.list.Key = func(index int) any {
		return index
	}
	columns := []ui.TableColumn{
		{
			ID:    "index",
			Title: "#",
			Width: 30,
			Fixed: true,
		},
		{
			ID:    "condition",
			Title: locales.TurnInterval(),
		},
		{
			ID:    "phase",
			Title: locales.TurnPhase(),
		},
		{
			ID:    "flag",
			Title: locales.Label(event.EventFlag),
			Width: 76,
			Fixed: true,
		},
	}
	talk := entry.data.Table() == event.TalkEvents
	location := entry.data.Table() == event.LocationEvents
	if location {
		columns[1].Title = locales.LocationType()
		columns[2].Title = locales.DeployPosition()
	}
	if talk {
		columns[1].Title = locales.Label(event.TalkInitiator)
		columns[2].Title = locales.Label(event.TalkTarget)
	}
	binding.Table(&entry.list, columns, len(events), func(index, column int) {
		condition := events[index]
		switch column {
		case 0:
			ui.Textf("%02X", index).Style(style.FontFeatures("tnum"))
		case 1:
			switch {
			case location:
				ui.Text(locationCaption(condition)).
					Style(style.SingleLine(true))
			case talk && len(entry.data.Fields(index)) > 0:
				ui.Text(characterCaption(session, condition.Initiator, len(entry.data.Fields(index)) > 3)).
					Style(style.SingleLine(true))
			default:
				ui.Textf("0x%02X", condition.Kind)
			}
		case 2:
			switch {
			case location:
				if condition.Location.Kind != "" {
					ui.Textf("%d, %d", condition.Location.Position.X, condition.Location.Position.Y).
						Style(style.FontFeatures("tnum"))
				} else {
					ui.Text("—")
				}
			case talk && len(entry.data.Fields(index)) > 0:
				ui.Text(characterCaption(session, condition.Target, false)).
					Style(style.SingleLine(true))
			case talk:
				ui.Textf("0x%08X", condition.Script).
					Style(style.FontFeatures("tnum"))
			default:
				ui.Text(phaseLabel(condition.Phase)).
					Style(style.SingleLine(true))
			}
		case 3:
			ui.Textf("0x%04X", condition.Flag).Style(style.FontFeatures("tnum"))
		}
	}).Key("conditions").
		Style(style.Height(min(160, ui.Untrack(c.Theme).Space(9)*float32(len(events)+1)))).
		Label(v.labelsFor(entry.data.Table()).title)
}

func (v *Page) eventLinks(
	state *editor.State,
	condition event.Condition,
) {
	if len(condition.Warnings) > 0 {
		ui.Text(locales.GameIncompleteDeploymentScript()).
			Style(style.FontSize(components.FontCaption)).
			Tooltip(condition.Warnings[0].Error())
	}
	ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		for _, group := range condition.Groups {
			ui.Button(fmt.Sprintf("%s · %d · 0x%08X", locales.TurnOpenUnits(), len(group.Units), group.Pointer)).
				Tooltip(locales.TurnExistingScript()).
				Disabled(state.Busy || group.Err != nil).
				OnClick(binding.Action(func() {
					found := false
					for _, known := range v.resource.Groups {
						if known.Pointer == group.Pointer {
							found = true
							break
						}
					}
					if !found {
						v.resource.Groups = append(v.resource.Groups, group)
					}
					v.selections[v.chapter] = &chapterSelection{
						pointer: group.Pointer,
					}
					v.selectMode(deploymentMode)
				}))
		}
	})
}

func (v *Page) eventActions(
	state *editor.State,
	row records.Row,
	entry *eventState,
) {
	stale := !entry.data.Current(state.Session.Events)
	v.checkDialogueNavigation(state, entry)
	if !entry.data.Modified() && !stale && !entry.invalid() {
		return
	}
	table := entry.data.Table()
	key := eventKey{row.ID, table}
	labels := v.labelsFor(table)
	ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		ui.Button(labels.preview).Key("preview").
			Disabled(state.Busy || stale || entry.invalid() || !entry.data.Modified()).
			OnClick(binding.Action(func() {
				entry.editText = nil
				preview, err := state.Session.Events.PlanConditions(
					entry.data,
				)
				entry.preview = preview
				state.SetErr(err)
				entry.generations = make(map[*deployment.Draft]uint64)
				for data := range entry.units {
					entry.generations[data] = data.Generation()
				}
			}))
		reload, help := labels.reload, ""
		if table == event.LocationEvents {
			help = locales.LocationReloadHelp()
			if entry.data.Modified() || entry.invalid() {
				reload = locales.LocationDiscardReload()
			}
		}
		ui.Button(reload).Key("reload").
			Tooltip(help).
			Disabled(state.Busy).
			OnClick(binding.Action(func() {
				delete(v.events, key)
			}))
	})
	if entry.preview == nil {
		return
	}
	preview := entry.preview
	components.ReviewSurface().Children(func() {
		ui.Textf("%s: %d → %d · 0x%08X · %d B", labels.title, preview.Before(), preview.After(), preview.Destination(), preview.Length()).
			Selectable().
			Style(style.FontFeatures("tnum"))
		ui.Text(labels.previewScope).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		for _, chapter := range preview.Uses() {
			ui.Textf("%02X %s", chapter, nameOf(state.Session, records.Chapters, chapter)).
				Style(style.FontSize(components.FontCaption))
		}
		for _, change := range preview.Inventories() {
			ui.Textf("%s %02X · %d/%d · 0x%08X → 0x%08X", locales.ShopInventory(), change.Location, change.Count, shop.MaxItems, change.Before, change.After).
				Selectable()
			ui.Text(locales.ShopPreviewScope()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			if len(change.Uses) > 0 {
				ui.Text(locales.ShopKnownUses()).
					Style(style.FontSize(components.FontCaption))
				for _, use := range change.Uses {
					ui.Text(shopview.Caption(use)).
						Style(style.FontSize(components.FontCaption))
				}
			}
		}
		applyLabel := labels.apply
		if entry.editText != nil {
			applyLabel = locales.QuoteApplyAndEdit()
		}
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				ui.PrimaryButton(applyLabel).Key("apply").
					Disabled(state.Busy || stale || entry.invalid()).
					OnClick(binding.Action(func() {
						next := entry.editText
						if state.SetErr(state.ApplyDraft(func() error {
							return state.Session.Events.ApplyConditions(
								preview,
							)
						})); state.Err != nil {
							return
						}
						fresh, err := state.Session.Events.NewConditions(
							row.ID,
							table,
						)
						state.SetErr(err)
						if err == nil {
							v.events[key] = &eventState{
								data:         fresh,
								selected:     entry.selected,
								lastSelected: -1,
								units: make(
									map[*deployment.Draft]*entryDraft,
								),
							}
						}

						if next != nil && next.open != nil {
							next.open(next.id)
						}
					}))
				ui.Button(locales.Cancel()).Key("cancel-preview").
					Disabled(state.Busy).
					OnClick(binding.Action(func() {
						entry.preview, entry.editText = nil, nil
					}))
			})
	})
}

func turnInterval(start, end int) string {
	if end == 0 || end == start {
		return fmt.Sprintf("%d", start)
	}
	if end == 255 {
		return fmt.Sprintf("%d → ∞", start)
	}
	return fmt.Sprintf("%d → %d", start, end)
}
