package patches

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// installAddr edits one ADDR patch's value and applies it atomically.
func (p *Page) installAddr(
	c *ui.Context,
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
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstall()).Bold()
		if st.err != nil && st.draft == nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
			return
		}
		draft := st.draft
		current := draft.Current(editor)
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, locales.PatchesInstallValue()).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted)
				components.TextDraft(
					p.state,
					ui.TextInput(c, &st.input).
						Width(110).
						Height(26).
						Padding(3, 6).
						FontFeatures("tnum").TextAlign(ui.End).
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
				ui.Text(c, draft.ValueType()).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted)
			}
			ui.Textf(c, "×%d B", draft.Size()).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
			ui.Button(c, locales.PatchesPreviewInstall()).
				Disabled(p.state.Busy || !current || !draft.Modified()).
				OnClick(func() {
					st.plan, st.err = editor.PlanAddrInstall(draft)
				})
			if draft.Modified() || !current {
				ui.Button(c, locales.DeployReload()).
					Disabled(p.state.Busy).
					OnClick(func() {
						st.draft, st.plan, st.err, st.input = nil, nil, nil, ""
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
					st.draft, st.plan, st.input = nil, nil, ""
				}
			}, func() {
				st.plan = nil
			})
		}
	})
}
