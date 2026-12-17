package chapters

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (v *Page) changeReview(
	state *editor.State,
	row records.Row,
	entry *mapChangesState,
) {
	plan := entry.preview
	ui.Column().Key("changes-review").Style(style.Gap(16)).Children(func() {
		ui.Column().Key("summary").Style(style.Gap(6)).Children(func() {
			ui.Text(locales.MapChangesReview()).
				Style(style.FontSize(components.FontPanelTitle), style.FontWeight(style.Bold))
			ui.Textf(locales.MapChangesCount(), plan.Before(), plan.After()).
				Style(style.FontFeatures("tnum"))
		})
		mapUses(state, plan.Uses(), locales.MapChangesScope(), v.nav.Jump)
		ui.Column().Key("references").
			Style(style.Gap(6)).
			Children(func() {
				v.changeReferences(state, entry, plan.References())
			})
		if !plan.Applicable() {
			ui.Text(components.ErrorText(maps.ErrMapChangeReference)).
				Style(style.TextColor(style.Palette.Danger))
		}
		ui.Column().Key("details").Style(style.Gap(6)).Children(func() {
			binding.Checkbox(&entry.details, locales.MapReviewDetails())
			if entry.details {
				ui.Textf("0x%08X → 0x%08X · %d B", plan.Source(), plan.Destination(), plan.Length()).
					Style(style.FontFeatures("tnum")).
					Selectable()
				ui.Textf(locales.MapChangesPayloads(), plan.Payloads())
				ui.Text(locales.MapChangesScope())
				ui.Text(locales.MapChangesReferencesScope())
			}
		})
		ui.Column().Key("apply").Style(style.Gap(6)).Children(func() {
			ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
				ui.PrimaryButton(locales.MapChangesApply()).
					Disabled(state.Busy || !entry.data.Current(state.Session.Maps) || !plan.Applicable()).
					OnClick(binding.Action(func() {
						state.SetErr(
							state.ApplyDraft(
								func() error {
									return state.Session.Maps.ApplyChanges(plan)
								},
							),
						)
						if state.Err == nil {
							delete(v.changeDrafts, row.ID)
						}
					}))
				ui.Button(locales.MapBackToEdit()).
					Ref(&entry.reviewFocus).
					Disabled(state.Busy).
					OnClick(binding.Action(func() {
						entry.preview = nil
						entry.editFocus.Focus()
					}))
			})
			ui.Text(locales.MapEditScope()).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		})
	})
}

func (v *Page) changeReferenceRows(
	state *editor.State,
	entry *mapChangesState,
	references []maps.ChangeReference,
) {
	c := ui.Current()
	entry.referenceList.Selected = &entry.referenceSelected
	entry.referenceList.Key = func(index int) any {
		return index
	}
	columns := []ui.TableColumn{
		{
			ID:    "chapter",
			Title: locales.Chapters(),
			Width: 90,
			Fixed: true,
		},
		{
			ID:    "script",
			Title: locales.ScriptEditor(),
		},
		{
			ID:    "selector",
			Title: locales.MapChangeSelector(),
		},
		{
			ID:    "result",
			Title: locales.MapChangeTarget(),
		},
	}
	binding.Table(&entry.referenceList, columns, len(references), func(index, column int) {
		ref := references[index]
		text := ""
		switch column {
		case 0:
			text = fmt.Sprintf("%02X", ref.ScriptChapter)
		case 1:
			text = fmt.Sprintf("0x%08X", ref.Address)
		case 2:
			if ref.ByPosition {
				text = fmt.Sprintf("%d,%d", ref.Position.X, ref.Position.Y)
			} else {
				text = fmt.Sprintf("ID %02X", ref.ID)
			}
		case 3:
			before, after := locales.MapChangeMissing(), locales.MapChangeMissing()
			if ref.Before >= 0 {
				before = fmt.Sprintf("%02X", ref.ID)
			}
			if ref.After >= 0 {
				after = fmt.Sprintf("%02X", ref.AfterID)
			}
			text = before
			if before != after {
				text += " → " + after
			} else if ref.Retargeted {
				text += " · " + locales.MapChangeRetargeted()
			}
		}
		ui.Text(text).
			Style(style.SingleLine(true), style.FontFeatures("tnum")).
			Tooltip(text)
	}).
		Key("change-references").
		Style(style.Height(min(180, float32(len(references)+1)*max(28, ui.Untrack(c.Theme).Space(8))))).
		Label(locales.MapChangesReferences() + " / " + locales.ScriptEditor())
	if entry.referenceSelected >= 0 &&
		entry.referenceSelected < len(references) {
		ref := references[entry.referenceSelected]
		ui.Button(locales.MapChangeOpenScript()).
			Disabled(state.Busy || v.nav.OpenScript == nil).
			OnClick(binding.Action(func() {
				v.nav.OpenScript(ref.ScriptChapter, ref.Pointer)
			}))
	}
}

func (v *Page) changeReferences(
	state *editor.State,
	entry *mapChangesState,
	report maps.ChangeReferences,
) {
	ui.Text(locales.MapChangesReferences()).
		Style(style.FontWeight(style.Bold)).
		Tooltip(locales.MapChangesReferencesScope())
	if len(report.References) == 0 {
		ui.Text(locales.MapChangesNoReferences()).
			Style(style.TextColor(style.Palette.TextMuted))
	} else {
		v.changeReferenceRows(state, entry, report.References)
	}
	if len(report.Warnings) > 0 {
		ui.Column().
			Key("incomplete").
			Style(style.Padding(8, 0, 0)).
			Style(style.Gap(6)).
			Children(func() {
				ui.Text(locales.MapImpactWarnings()).
					Style(style.FontWeight(style.Bold))
				ui.ScrollView().
					Style(style.MaxHeight(130), style.Gap(6)).
					Children(func() {
						for _, warning := range report.Warnings {
							ui.Textf("%02X · 0x%08X: %s", warning.Chapter, warning.Address, components.ErrorText(warning.Err)).
								Tooltip(components.ErrorText(warning.Err))
						}
					})
			})
	}
}
