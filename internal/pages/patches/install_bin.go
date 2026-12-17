package patches

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// installBin previews and applies the definition's BIN/BINF payload writes.
// Free-area payloads append to the ROM; fixed targets keep resource protection.
func (p *Page) installBin(
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "BIN")
	ui.Column().Key("install").Style(style.Gap(8)).Children(func() {
		ui.Text(locales.PatchesInstall()).Style(style.FontWeight(style.Bold))
		ui.Button(locales.PatchesPreviewInstall()).
			Style(style.AlignSelf(style.Start)).
			Disabled(p.state.Busy).
			OnClick(binding.Action(func() {
				st.plan, st.err = editor.PlanBinInstall(definition)
			}))
		if st.err != nil {
			ui.Text(components.ErrorText(st.err)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
		}
		if st.plan != nil {
			p.installPlan(st.plan, locales.PatchesInstallBinScope(), func() {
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
