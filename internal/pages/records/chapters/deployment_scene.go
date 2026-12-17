package chapters

import (
	"image"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/deployment"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/mapview"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (v *Page) overlay(
	entry *entryDraft,
	units []deployment.Unit,
) mapview.Overlay {
	var markers []mapview.Marker
	for i, unit := range units {
		point := unit.Start
		if v.positionMode == 1 {
			point = unit.End
		}
		markers = append(
			markers,
			mapview.Marker{
				Index:    i,
				Position: point,
				Faction:  unit.Faction,
				Selected: i == entry.selected,
			},
		)
	}
	slices.SortStableFunc(markers, func(a, b mapview.Marker) int {
		if a.Selected == b.Selected {
			return 0
		}
		if a.Selected {
			return 1
		}
		return -1
	})
	return mapview.Overlay{
		Markers: markers,
		Choose: func(point image.Point) {
			for offset := 1; offset <= len(units); offset++ {
				index := (entry.selected + offset) % len(units)
				unit := units[index]
				position := unit.Start
				if v.positionMode == 1 {
					position = unit.End
				}
				if position == point {
					entry.selected = index
					return
				}
			}
		},
	}
}

func (v *Page) unitList(
	state *editor.State,
	entry *entryDraft,
	units []deployment.Unit,
) {
	c := ui.Current()
	if len(units) == 0 {
		ui.Text(locales.DeployEmpty()).
			Style(style.TextColor(style.Palette.TextMuted))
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
			ID:    "name",
			Title: locales.Name(),
		},
		{
			ID:    "position",
			Title: locales.DeployPosition(),
			Width: 62,
			Fixed: true,
		},
	}
	binding.Table(&entry.list, columns, len(units), func(row, col int) {
		unit := units[row]
		switch col {
		case 0:
			ui.Textf("%02X", row).Style(style.FontFeatures("tnum"))
		case 1:
			ui.Text(nameOf(state.Session, records.Units, unit.Character)).
				Style(style.SingleLine(true))
		case 2:
			point := unit.Start
			if v.positionMode == 1 {
				point = unit.End
			}
			ui.Textf("%d, %d", point.X, point.Y).
				Style(style.FontFeatures("tnum"))
		}
	}).Key("deployment-units").
		Style(style.Height(min(180, ui.Untrack(c.Theme).Space(9)*float32(len(units)+1)))).
		Label(locales.Deployments() + " · " + locales.Name()).
		Tooltip(locales.DeployPickHelp())
}

func (v *Page) place(
	state *editor.State,
	entry *entryDraft,
	point image.Point,
	end bool,
) {
	x, y := "deploy_start_x", "deploy_start_y"
	if end {
		x, y = "deploy_end_x", "deploy_end_y"
	}
	if err := entry.data.Set(entry.selected, x, int64(point.X)); err != nil {
		state.SetErr(err)
		return
	}
	state.SetErr(entry.data.Set(entry.selected, y, int64(point.Y)))
	entry.preview, entry.inputs = nil, nil
}

func (v *Page) unitMap(
	entry *entryDraft,
	regions []mapview.Region,
) mapview.Overlay {
	units := entry.data.Units()
	if entry.selected >= len(units) {
		entry.selected = max(0, len(units)-1)
	}
	overlay := v.overlay(entry, units)
	overlay.Regions = regions
	if entry.selected != entry.lastSelected && entry.selected < len(units) {
		entry.lastSelected = entry.selected
		entry.list.ScrollIntoView(entry.selected)
		if entry.pathMode == 1 {
			entry.pathState().lastSelected = -1
		}
		point := units[entry.selected].Start
		if v.positionMode == 1 {
			point = units[entry.selected].End
		}
		overlay.Focus = new(point)
	}
	v.pathOverlay(entry, &overlay, units)
	overlay.Tools = func() {
		binding.Segmented(&v.positionMode, locales.DeployStart(), locales.DeployEnd()).
			Key("position-mode").
			Label(locales.DeployPosition()).
			OnChange(func() {
				entry.lastSelected = -1
			})
	}
	return overlay
}

func (v *Page) unitScene(
	state *editor.State,
	row records.Row,
	entry *entryDraft,
	width float32,
) {
	mapWorkspace(width, func() {
		v.renderMap(state, row, v.unitMap(entry, nil))
		v.placeActions(state, entry)
	}, func() {
		v.unitInspector(state, entry)
	})
}

func (v *Page) unitInspector(
	state *editor.State,
	entry *entryDraft,
) {
	units := entry.data.Units()
	ui.Row().Key("unit-list-tools").
		Style(style.Wrap(true), style.Gap(6), style.Align(style.Center)).
		Children(func() {
			ui.Text(locales.MoveUnits()).
				Style(style.FontWeight(style.Bold), style.Grow(1))
			v.unitActions(state, entry)
		})
	v.unitList(state, entry, units)
	v.unitSidebar(state, entry, units)
}

func (v *Page) unitActions(
	state *editor.State,
	entry *entryDraft,
) {
	disabled := state.Busy || !entry.data.Current(state.Session.Deployments)
	components.CrudBar(disabled, components.CrudActions{
		Add: components.CrudAction{
			Label: locales.DeployAdd(),
			OnClick: func() {
				state.SetErr(entry.data.Add())
				entry.selected = max(0, entry.data.Count()-1)
				entry.paths = nil
				entry.preview, entry.inputs = nil, nil
			},
		},
		Duplicate: components.CrudAction{
			Label:    locales.DeployDuplicate(),
			Disabled: entry.data.Count() == 0,
			OnClick: func() {
				state.SetErr(entry.data.Duplicate(entry.selected))
				entry.selected = max(0, entry.data.Count()-1)
				entry.paths = nil
				entry.preview, entry.inputs = nil, nil
			},
		},
		Remove: components.CrudAction{
			Label:    locales.DeployRemove(),
			Disabled: entry.data.Count() == 0,
			OnClick: func() {
				state.SetErr(entry.data.Remove(entry.selected))
				entry.selected = min(
					entry.selected,
					max(0, entry.data.Count()-1),
				)
				entry.paths = nil
				entry.preview, entry.inputs = nil, nil
			},
		},
	})
}

func (v *Page) placeActions(
	state *editor.State,
	entry *entryDraft,
) {
	disabled := state.Busy || !entry.data.Current(state.Session.Deployments)
	ui.Row().
		Key("place-unit").
		Style(style.Wrap(true), style.Gap(8)).
		Children(func() {
			point, selected := v.mapView.Selection()
			ui.Button(locales.DeployPlaceStart()).
				Disabled(disabled || !selected || entry.data.Count() == 0).
				OnClick(binding.Action(func() {
					v.place(state, entry, point, false)
				}))
			ui.Button(locales.DeployPlaceEnd()).
				Disabled(disabled || !selected || entry.data.Count() == 0).
				OnClick(binding.Action(func() {
					v.place(state, entry, point, true)
				}))
		})
}
