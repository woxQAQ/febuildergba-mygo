package patches

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// installEA assembles the definition's source and previews the writes it makes.
func (p *Page) installEA(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "EA")
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstall()).Bold()
		ui.Button(c, locales.PatchesPreviewInstall()).
			AlignSelf(ui.Start).
			Disabled(p.state.Busy).
			OnClick(func() {
				st.plan, st.err = editor.PlanEAInstall(definition)
			})
		if st.err != nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger).
				Selectable()
		}
		if st.plan != nil {
			p.installPlan(c, st.plan, locales.PatchesInstallEaScope(), func() {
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
