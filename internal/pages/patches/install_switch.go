package patches

import (
	"slices"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// installSwitch picks one SWITCH preset and previews its fixed writes.
func (p *Page) installSwitch(
	c *ui.Context,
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
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstall()).Bold()
		if st.err != nil && st.switchDraft == nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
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
		ui.Row(c).WidthPercent(100).MinWidth(0).Wrap().Gap(8).AlignItems(ui.End).Children(func() {
			components.FieldCell(
				c.Key("preset-field"),
				locales.PatchesInstallPreset(),
				locales.PatchesInstallPresetHelp(),
				func() {
					ui.Select(c.Key("preset"), &st.preset, captions).
						FillWidth().
						Label(locales.PatchesInstallPreset()).
						Tooltip(locales.PatchesInstallPresetHelp()).
						Disabled(p.state.Busy || !current).
						OnChange(func() {
							st.plan = nil
							st.err = draft.Set(slices.Index(captions, st.preset))
						})
				},
			).Basis(260).Grow(1).MaxWidth(420).MaxWidthPercent(100)
			ui.Button(c, locales.PatchesPreviewInstall()).
				Disabled(p.state.Busy || !current || !draft.Modified()).
				OnClick(func() {
					st.plan, st.err = editor.PlanSwitchInstall(draft)
				})
			if draft.Modified() || !current {
				ui.Button(c, locales.DeployReload()).
					Disabled(p.state.Busy).
					OnClick(func() {
						st.switchDraft, st.plan, st.err, st.preset = nil, nil, nil, ""
					})
			}
		})
		if st.err != nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
		if !current && st.plan == nil {
			ui.Text(c, components.ErrorText(rom.ErrStale)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
		if st.plan != nil {
			p.installPlan(c, st.plan, locales.PatchesInstallScope(), func() {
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
