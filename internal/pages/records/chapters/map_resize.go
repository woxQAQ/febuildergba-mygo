package chapters

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (entry *mapState) resizeDimensions() (int, int, bool) {
	width, werr := input.ParseInteger(entry.resizeWidth)
	height, herr := input.ParseInteger(entry.resizeHeight)
	if werr != nil || herr != nil || width < 1 || width > maps.MaxMapWidth ||
		height < 1 ||
		height > maps.MaxMapHeight ||
		width*height > maps.MaxMapCells {
		return 0, 0, false
	}
	return int(width), int(height), true
}

func (entry *mapState) resizePending() bool {
	width, height, valid := entry.resizeDimensions()
	return !valid || width != entry.data.Width() ||
		height != entry.data.Height()
}

func (entry *mapState) resizeControls(
	state *editor.State,
	disabled bool,
) {
	options := []string{
		locales.MapAnchorTopLeft(),
		locales.MapAnchorTop(),
		locales.MapAnchorTopRight(),
		locales.MapAnchorLeft(),
		locales.MapAnchorCenter(),
		locales.MapAnchorRight(),
		locales.MapAnchorBottomLeft(),
		locales.MapAnchorBottom(),
		locales.MapAnchorBottomRight(),
	}
	if !slices.Contains(options, entry.anchorChoice) {
		entry.anchorChoice = options[entry.anchor]
	}
	width, height, valid := entry.resizeDimensions()
	ui.Column().Key("map-resize").Style(style.Gap(6)).Children(func() {
		ui.Row().
			Style(style.Wrap(true), style.Gap(10), style.Align(style.Center)).
			Children(func() {
				for _, field := range []struct {
					label string
					text  *string
				}{
					{locales.MapWidth(), &entry.resizeWidth},
					{locales.MapHeight(), &entry.resizeHeight},
				} {
					ui.Row().Key(field.label).
						Style(style.Gap(6), style.Align(style.Center)).
						Children(func() {
							ui.Text(field.label)
							components.TextDraft(
								state,
								binding.Text(field.text, ui.TextInput).
									Style(style.Width(60)).
									Label(locales.MapEditor()+" / "+field.label).
									Disabled(disabled).
									OnChange(func() {
										entry.preview = nil
									}),
							)
						})
				}
				binding.Choice(&entry.anchorChoice, options).Key("anchor").
					Label(locales.MapAnchor()).
					Tooltip(locales.MapAnchorHelp()).
					Disabled(disabled).
					OnChange(func() {
						index := slices.Index(options, entry.anchorChoice)
						if index >= 0 && index <= int(maps.MapBottomRight) {
							entry.anchor = maps.Anchor(index)
							entry.preview = nil
						}
					})
				ui.Button(locales.MapResize()).
					Disabled(disabled || !valid || (width == entry.data.Width() && height == entry.data.Height())).
					OnClick(binding.Action(func() {
						w, h, ok := entry.resizeDimensions()
						if !ok {
							state.SetErr(edit.ErrValue)
							return
						}
						if state.SetErr(entry.data.Resize(
							w,
							h,
							entry.anchor,
							entry.tile.Tile,
						)); state.Err == nil {
							entry.refresh()
							entry.resizing = false
							entry.editFocus.Focus()
						}
					}))
				if entry.resizePending() {
					ui.Button(locales.MapResizeReset()).Key("resize-reset").
						Disabled(disabled).
						OnClick(binding.Action(func() {
							entry.resizeWidth = strconv.Itoa(entry.data.Width())
							entry.resizeHeight = strconv.Itoa(
								entry.data.Height(),
							)
							entry.preview = nil
						}))
				}
			})
		ui.Textf(locales.MapLimits(), maps.MaxMapWidth, maps.MaxMapHeight, maps.MaxMapCells).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		ui.Text(locales.MapResizeHelp()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		if entry.resizePending() {
			ui.Text(locales.MapResizePending()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		}
	})
}

func (v *Page) mapImpacts(
	state *editor.State,
	entry *mapState,
) {
	c := ui.Current()
	if !entry.preview.Resized() {
		return
	}
	items := entry.preview.Impacts()
	ui.Text(locales.MapImpactTitle()).
		Style(style.FontWeight(style.Bold)).
		Tooltip(locales.MapImpactScope())
	if len(items) == 0 {
		ui.Text(locales.MapImpactNone()).
			Style(style.TextColor(style.Palette.TextMuted))
	} else {
		entry.impactList.Selected = &entry.impactSelected
		entry.impactList.Key = func(index int) any {
			return index
		}
		columns := []ui.TableColumn{
			{
				ID:    "chapter",
				Title: locales.Chapters(),
				Width: 80,
				Fixed: true,
			},
			{
				ID:    "kind",
				Title: locales.MapImpactKind(),
			},
			{
				ID:    "record",
				Title: locales.MapImpactIndex(),
				Width: 116,
				Fixed: true,
			},
			{
				ID:    "bounds",
				Title: locales.MapImpactBounds(),
			},
			{
				ID:    "status",
				Title: locales.MapImpactStatus(),
			},
		}
		binding.Table(&entry.impactList, columns, len(items), func(index, column int) {
			item := items[index]
			text := ""
			switch column {
			case 0:
				text = fmt.Sprintf("%02X", item.Chapter)
			case 1:
				text = locales.Label(string(item.Kind))
			case 2:
				text = fmt.Sprintf("%02X", item.Index)
				if item.Step >= 0 {
					text += fmt.Sprintf(" / %d", item.Step)
				}
			case 3:
				text = fmt.Sprintf(
					"%d,%d",
					item.Bounds.Min.X,
					item.Bounds.Min.Y,
				)
				if item.Bounds.Dx() != 1 || item.Bounds.Dy() != 1 {
					text += fmt.Sprintf(
						"…%d,%d",
						item.Bounds.Max.X-1,
						item.Bounds.Max.Y-1,
					)
				}
			case 4:
				text = mapImpactStatus(item)
			}
			ui.Text(text).
				Style(style.SingleLine(true), style.FontFeatures("tnum")).
				Tooltip(text)
		}).
			Key("map-impacts").
			Style(style.Height(min(220, float32(len(items)+1)*max(28, ui.Untrack(c.Theme).Space(8))))).
			Label(locales.MapImpactTitle())
		if entry.impactSelected >= 0 && entry.impactSelected < len(items) {
			item := items[entry.impactSelected]
			canJump := v.nav.Jump != nil
			switch item.Kind {
			case maps.ScriptPosition, maps.ScriptPath:
				canJump = v.nav.OpenScript != nil
			case maps.ChangeArea:
				canJump = v.nav.OpenHex != nil
			}
			ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
				ui.Textf("0x%08X · %s", item.Address, mapImpactStatus(item)).
					Style(style.FontFeatures("tnum")).
					Selectable()
				ui.Button(locales.Jump()).
					Disabled(state.Busy || !canJump).
					OnClick(binding.Action(func() {
						switch item.Kind {
						case maps.UnitStart,
							maps.UnitEnd,
							maps.MovementNode:
							v.OpenDeployment(
								state,
								item.Chapter,
								item.Reference,
							)
							v.nav.Jump(records.Chapters, item.Chapter)
						case maps.TriggerLocation:
							v.selectMode(locationMode)
							v.nav.Jump(records.Chapters, item.Chapter)
						case maps.TriggerArea:
							v.selectMode(triggerMode)
							v.nav.Jump(records.Chapters, item.Chapter)
						case maps.ScriptPosition, maps.ScriptPath:
							v.nav.OpenScript(item.Chapter, item.Reference)
						default:
							v.nav.OpenHex(item.Address, 12)
						}
					}))
			})
		}
	}
	warnings := entry.preview.ImpactWarnings()
	if len(warnings) == 0 {
		return
	}
	ui.Column().Key("map-impact-incomplete").Style(style.Padding(8, 0, 0)).
		Style(style.Gap(6)).
		Children(func() {
			ui.Text(locales.MapImpactWarnings()).
				Style(style.FontWeight(style.Bold))
			binding.ScrollView("map-impact-warnings").
				Style(style.MaxHeight(160), style.Gap(6)).
				Children(func() {
					for _, warning := range warnings {
						ui.Textf("%02X · %s · 0x%08X: %s", warning.Chapter, locales.Label(string(warning.Kind)), warning.Address, components.ErrorText(warning.Err)).
							Tooltip(components.ErrorText(warning.Err))
					}
				})
		})
}

func mapImpactStatus(item maps.Impact) string {
	switch {
	case item.LostCells > 0:
		return fmt.Sprintf(locales.MapImpactNew(), item.LostCells)
	case !item.AfterOutside:
		return locales.MapImpactResolved()
	case item.GainedCells > 0:
		return locales.MapImpactPartial()
	default:
		return locales.MapImpactExisting()
	}
}
