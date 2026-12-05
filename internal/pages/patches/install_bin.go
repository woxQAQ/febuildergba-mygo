package patches

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// installBin previews and applies the definition's BIN/BINF payload writes.
// Free-area payloads append to the ROM; fixed targets keep resource protection.
func (p *Page) installBin(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "BIN")
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstall()).Bold()
		ui.Button(c, locales.PatchesPreviewInstall()).
			AlignSelf(ui.Start).
			Disabled(p.state.Busy).
			OnClick(func() {
				st.plan, st.err = editor.PlanBinInstall(definition)
			})
		if st.err != nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
		if st.plan != nil {
			p.installPlan(c, st.plan, locales.PatchesInstallBinScope(), func() {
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
