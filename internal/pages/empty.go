// Package pages composes the editor's workspace and navigation.
package pages

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (w *Workspace) empty(c *ui.Context) {
	ui.Column(c.Key("empty-workspace")).
		Grow(1).
		Center().
		Padding(16).
		Children(func() {
			ui.Row(c).
				MaxWidthPercent(100).
				Gap(16).
				AlignItems(ui.Start).
				Children(func() {
					t := c.Theme()
					ui.Box(c).Size(52, 52).Shrink(0).Center().Radius(t.Radius).
						Background(components.ChromeSurface(t)).
						Children(func() {
							ui.Icon(c, icons.Lucide.Cpu()).
								Size(28, 28).
								TextColor(t.TextMuted)
						})
					ui.Column(c).
						Width(340).
						MinWidth(0).
						Gap(8).
						AlignItems(ui.Start).
						Children(func() {
							ui.Text(c, locales.EmptyTitle()).
								FontSize(components.FontTitle).
								Bold().
								Role(ui.RoleHeading).
								Level(1)
							ui.Text(c, locales.EmptyDetail()).
								TextColor(t.TextMuted)
							label := locales.Open()
							if w.Editor.Busy {
								label = locales.Working()
							}
							ui.PrimaryButton(c.Key("open-rom"), "").
								Label(label).
								Disabled(w.Editor.Busy || w.Actions.Open == nil).
								OnClick(w.Actions.Open).
								Children(func() {
									components.ActionLabel(
										c,
										icons.Lucide.FolderOpen(),
										label,
									)
								})
						})
				})
		})
}
