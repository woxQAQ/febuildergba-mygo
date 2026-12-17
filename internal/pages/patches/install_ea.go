package patches

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// installEA assembles the definition's source and previews the writes it makes.
func (p *Page) installEA(
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "EA")
	ui.Column().Key("install").Style(style.Gap(8)).Children(func() {
		ui.Text(locales.PatchesInstall()).Style(style.FontWeight(style.Bold))
		ui.Button(locales.PatchesPreviewInstall()).
			Style(style.AlignSelf(style.Start)).
			Disabled(p.state.Busy).
			OnClick(binding.Action(func() {
				st.plan, st.err = editor.PlanEAInstall(definition)
			}))
		if st.err != nil {
			ui.Text(components.ErrorText(st.err)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger)).
				Selectable()
		}
		if st.plan != nil {
			p.installPlan(st.plan, locales.PatchesInstallEaScope(), func() {
				st.err = p.commitInstall(st.plan)
				if st.err == nil {
					st.plan = nil
				}
			}, func() {
				st.plan = nil
			})
		}
	})
}
