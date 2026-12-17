package records

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type itemFieldChoice struct {
	choiceDraft

	custom bool
	focus  bool
}

func (a *form) itemOptionField(
	row records.Row,
	field records.Field,
) ui.Element {
	value, err := a.state.Session.Records.Value(records.Items, row.ID, field.ID)
	if err != nil {
		return ui.Text(components.ErrorText(err)).
			Style(style.TextColor(style.Palette.Danger))
	}
	options, err := a.state.Session.Records.ItemChoices(field.ID)
	if err != nil {
		return ui.Text(components.ErrorText(err)).
			Style(style.TextColor(style.Palette.Danger))
	}
	key := fieldKey{records.Items, row.ID, field.ID}
	if a.itemChoices == nil {
		a.itemChoices = make(map[fieldKey]*itemFieldChoice)
	}
	draft := a.itemChoices[key]
	if draft == nil {
		draft = &itemFieldChoice{}
		a.itemChoices[key] = draft
	}
	effect := field.ID == "use_effect" || field.ID == "weapon_effect"
	caption := locales.ItemCustomValue(fmt.Sprintf("0x%02X", value))
	var help string
	labels := make([]string, 0, len(options)+2)
	values := make(map[string]int64)
	for _, option := range options {
		label := locales.Label(option.Name)
		if effect {
			label = fmt.Sprintf("%02X · %s", option.Value, label)
		}
		labels = append(labels, label)
		values[label] = option.Value
		if option.Value == value {
			caption, help = label, option.Help
		}
	}
	if _, known := values[caption]; !known {
		labels = append(labels, caption)
	}
	labels = append(labels, locales.ItemCustomCode())
	if !draft.initialized || draft.value != value || draft.text == draft.label {
		draft.text, draft.label, draft.value, draft.initialized = caption, caption, value, true
	}
	label := locales.Label(field.ID)
	if field.ID == "combat.range" {
		label = locales.ItemRange()
	}
	return ui.Column().Key(field.ID).
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(4)).
		Children(func() {
			ui.Text(label).Style(style.FontSize(components.FontCaption))
			if draft.custom {
				ui.Row().Style(style.Gap(4)).Children(func() {
					if field.ID == "combat.range" {
						field.Hex = true
					}
					// The custom value commits immediately like any
					// number field; undo belongs to the document
					// history, so no TextDraft claim here.
					a.numberField(records.Items, row, field, value).
						Style(style.Grow(1), style.MinWidth(0))
					ui.Button("▾").Style(style.Width(26), style.Padding(0)).
						Label(locales.ItemUsePresets()).
						Tooltip(locales.ItemUsePresets()).
						Disabled(a.state.Busy).
						OnClick(binding.Action(func() {
							draft.custom, draft.focus = false, true
						}))
				})
				if draft.focus {
					a.textReferenceDraft(key).input.Focus()
					draft.focus = false
				}
				return
			}
			var choice ui.Element
			if effect {
				choice = binding.Combobox(&draft.text, labels).Element
			} else {
				choice = binding.Choice(&draft.text, labels)
			}
			control := choice.Style(style.Width(style.Percent(100))).
				Style(style.Height(26)).
				Label(a.fieldLabel(records.Items, field)).
				Tooltip(fmt.Sprintf("%s\n0x%02X", label, value)).
				Ref(&a.textReferenceDraft(key).input).
				Disabled(a.state.Busy).
				OnChange(func() {
					if draft.text == locales.ItemCustomCode() {
						draft.custom, draft.focus = true, true
						draft.text = draft.label
						return
					}
					if next, exists := values[draft.text]; exists {
						a.state.SetErr(a.state.Edit(func() error {
							return a.state.Session.Records.Set(
								records.Items,
								[]int{row.ID},
								field.ID,
								next,
							)
						}))
					}
				})
			if help != "" {
				ui.Text(locales.Label(help)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
			if effect {
				components.TextDraft(a.state, control)
			}
			if draft.focus {
				a.textReferenceDraft(key).input.Focus()
				draft.focus = false
			}
		})
}
