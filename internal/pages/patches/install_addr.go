package patches

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// installAddr edits one ADDR patch's value and applies it atomically.
func (p *Page) installAddr(
	index int,
	definition *patch.Definition,
) {
	if definition.Install == nil {
		return
	}
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "ADDR")
	if st.draft != nil && !st.draft.Current(editor) && !st.draft.Modified() &&
		st.input == formatInstallValue(st.draft) {
		st.draft, st.plan = nil, nil
	}
	if st.draft == nil && st.err == nil {
		st.draft, st.err = editor.NewAddrDraft(definition)
		if st.draft != nil {
			st.input = formatInstallValue(st.draft)
		}
	}
	ui.Column().Key("install").Style(style.Gap(8)).Children(func() {
		ui.Text(locales.PatchesInstall()).Style(style.FontWeight(style.Bold))
		if st.err != nil && st.draft == nil {
			ui.Text(components.ErrorText(st.err)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			return
		}
		draft := st.draft
		current := draft.Current(editor)
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.End)).
			Children(func() {
				ui.Column().Style(style.Gap(3)).Children(func() {
					ui.Text(locales.PatchesInstallValue()).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
					components.TextDraft(
						p.state,
						binding.Text(&st.input, ui.TextInput).
							Style(style.Width(110), style.Height(26), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).
							Label(locales.PatchesInstallValue()).
							Tooltip(locales.PatchesInstallValueHelp()).
							Disabled(p.state.Busy || !current).
							OnChange(func() {
								st.plan = nil
								value, err := input.ParseInteger(st.input)
								if err != nil {
									st.err = err
									return
								}
								st.err = draft.Set(value)
							}),
					)
				})
				if draft.ValueType() != "" {
					ui.Text(draft.ValueType()).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
				}
				ui.Textf("×%d B", draft.Size()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
				ui.Button(locales.PatchesPreviewInstall()).
					Disabled(p.state.Busy || !current || !draft.Modified()).
					OnClick(binding.Action(func() {
						st.plan, st.err = editor.PlanAddrInstall(draft)
					}))
				if draft.Modified() || !current {
					ui.Button(locales.DeployReload()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							st.draft, st.plan, st.err, st.input = nil, nil, nil, ""
						}))
				}
			})
		if st.err != nil {
			ui.Text(components.ErrorText(st.err)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
		}
		if !current && st.plan == nil {
			ui.Text(components.ErrorText(rom.ErrStale)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
		}
		if st.plan != nil {
			p.installPlan(st.plan, locales.PatchesInstallScope(), func() {
				st.err = p.commitInstall(st.plan)
				if st.err == nil {
					st.draft, st.plan, st.input = nil, nil, ""
				}
			}, func() {
				st.plan = nil
			})
		}
	})
}
