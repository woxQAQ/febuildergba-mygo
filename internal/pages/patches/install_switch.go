package patches

import (
	"slices"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// installSwitch picks one SWITCH preset and previews its fixed writes.
func (p *Page) installSwitch(
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "SWITCH")
	if st.switchDraft != nil && !st.switchDraft.Current(editor) &&
		!st.switchDraft.Modified() {
		st.switchDraft, st.plan, st.preset = nil, nil, ""
	}
	if st.switchDraft == nil && st.err == nil {
		st.switchDraft, st.err = editor.NewSwitchDraft(definition)
		if st.switchDraft != nil {
			options := st.switchDraft.Options()
			captions := switchCaptions(options, i18n.Base(i18n.Locale()))
			st.preset = captions[st.switchDraft.Selected()]
		}
	}
	ui.Column().Key("install").Style(style.Gap(8)).Children(func() {
		ui.Text(locales.PatchesInstall()).Style(style.FontWeight(style.Bold))
		if st.err != nil && st.switchDraft == nil {
			ui.Text(components.ErrorText(st.err)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			return
		}
		draft := st.switchDraft
		current := draft.Current(editor)
		options := draft.Options()
		captions := switchCaptions(options, i18n.Base(i18n.Locale()))
		// The selection is bound as a caption, so a language change or a rebuilt
		// draft has to resolve it again instead of keeping the old text.
		if !slices.Contains(captions, st.preset) {
			st.preset = captions[draft.Selected()]
		}
		ui.Row().
			Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Wrap(true), style.Gap(8), style.Align(style.End)).
			Children(func() {
				components.FieldCell(
					locales.PatchesInstallPreset(),
					locales.PatchesInstallPresetHelp(),
					func() {
						binding.Choice(&st.preset, captions).Key("preset").
							Style(style.Width(style.Fill)).
							Label(locales.PatchesInstallPreset()).
							Tooltip(locales.PatchesInstallPresetHelp()).
							Disabled(p.state.Busy || !current).
							OnChange(func() {
								st.plan = nil
								st.err = draft.Set(
									slices.Index(captions, st.preset),
								)
							})
					},
				).Style(style.Basis(260)).Style(style.Grow(1)).Style(style.MaxWidth(420)).Style(style.MaxWidth(style.Percent(100)))
				ui.Button(locales.PatchesPreviewInstall()).
					Disabled(p.state.Busy || !current || !draft.Modified()).
					OnClick(binding.Action(func() {
						st.plan, st.err = editor.PlanSwitchInstall(draft)
					}))
				if draft.Modified() || !current {
					ui.Button(locales.DeployReload()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							st.switchDraft, st.plan, st.err, st.preset = nil, nil, nil, ""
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
					st.switchDraft, st.plan, st.preset = nil, nil, ""
				}
			}, func() {
				st.plan = nil
			})
		}
	})
}

// switchCaptions resolves each preset's label, disambiguating identical labels
// by their keyword so a selection maps back to one preset.
func switchCaptions(options []patch.Option, lang string) []string {
	counts := make(map[string]int, len(options))
	for _, option := range options {
		counts[option.LabelText(lang)]++
	}
	captions := make([]string, len(options))
	for index, option := range options {
		caption := option.LabelText(lang)
		if counts[caption] > 1 {
			caption += " (" + option.Keyword + ")"
		}
		captions[index] = caption
	}
	return captions
}
