// Package pages composes the editor's workspace and navigation.
package pages

import (
	"runtime"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

var supportedEditions = [...]string{"FE6", "FE7J", "FE7U", "FE8J", "FE8U"}

func (w *Workspace) empty(c *ui.Context) {
	t := c.Theme()
	shortcut := "Ctrl+O"
	if runtime.GOOS == "darwin" {
		shortcut = "⌘O"
	}
	ui.Scroll(c.Key("empty-workspace")).
		Grow(1).
		Padding(32, 24).
		Children(func() {
			ui.Column(c).
				Width(560).
				MaxWidthPercent(100).
				AlignSelf(ui.Center).
				Margin(36, 0, 0, 0).
				Gap(24).
				Children(func() {
					ui.Row(c.Key("empty-lead")).
						Gap(18).
						AlignItems(ui.Start).
						Children(func() {
							emblem(c)
							ui.Column(c).
								Grow(1).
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
										TextColor(t.TextMuted).
										MaxWidth(440)
									label := locales.Open()
									if w.Editor.Busy {
										label = locales.Working()
									}
									ui.Row(c).
										Margin(6, 0, 0, 0).
										Gap(10).
										AlignItems(ui.Center).
										Children(func() {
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
											ui.Text(c, shortcut).
												FontSize(components.FontCaption).
												FontFeatures("tnum").
												TextColor(t.TextMuted)
										})
								})
						})

					ui.Column(c.Key("empty-editions")).
						Padding(18, 0, 0, 0).
						BorderWidth(1, 0, 0, 0).
						BorderColor(t.Border).
						Gap(10).
						Children(func() {
							ui.Text(c, locales.EmptyEditions()).
								FontSize(components.FontCaption).
								FontWeight(600).
								TextColor(t.TextMuted)
							ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
								for _, edition := range supportedEditions {
									ui.Box(c.Key(edition)).
										Padding(4, 10).
										Radius(max(t.Radius-1, 2)).
										Background(components.StageSurface(t)).
										Border(1, t.Border).
										Children(func() {
											ui.Text(c, edition).
												Font("monospace").
												FontSize(components.FontCaption).
												FontWeight(600).
												TextColor(t.Text)
										})
								}
							})
						})

					ui.Column(c.Key("empty-capabilities")).
						Padding(18, 0, 0, 0).
						BorderWidth(1, 0, 0, 0).
						BorderColor(t.Border).
						Gap(12).
						Children(func() {
							ui.Text(c, locales.EmptyCapabilities()).
								FontSize(components.FontCaption).
								FontWeight(600).
								TextColor(t.TextMuted)
							ui.Grid(c).
								Columns(4).
								Gap(14).
								AlignItems(ui.Start).
								Children(func() {
									for groupIndex, groupPages := range workspaceGroups {
										group := workspaceGroup(groupIndex)
										ui.Column(c.Key(group)).Gap(6).Children(func() {
											ui.Text(c, workspaceGroupLabel(group)).
												FontSize(components.FontCaption).
												FontWeight(600).
												TextColor(t.Text)
											for _, destination := range groupPages {
												ui.Text(c, locales.Label(string(destination))).
													FontSize(components.FontCaption).
													TextColor(t.TextMuted)
											}
										})
									}
								})
						})
				})
		})
}

// emblem draws a compact 3x3 tactical-map crest with a single selected tile in
// heraldic cobalt and a brass coordinate register mark.
func emblem(c *ui.Context) {
	t := c.Theme()
	stage := components.StageSurface(t)
	border := t.Border
	accent := t.Accent
	warning := t.Warning
	ui.Box(c.Key("tactical-emblem")).
		Size(48, 48).
		Shrink(0).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, stage, 6)
			p.Stroke(r, border, 6, 1)
			cell := float32(10)
			gap := float32(2)
			originX := r.X + (r.W-(3*cell+2*gap))/2
			originY := r.Y + (r.H-(3*cell+2*gap))/2
			for row := range 3 {
				for col := range 3 {
					tile := ui.Rect{
						X: originX + float32(col)*(cell+gap),
						Y: originY + float32(row)*(cell+gap),
						W: cell,
						H: cell,
					}
					switch {
					case row == 1 && col == 1:
						p.Fill(tile, accent, 2)
					case (row == 0 && col == 1) || (row == 1 && col == 0) ||
						(row == 1 && col == 2) || (row == 2 && col == 1):
						p.Fill(tile, accent.Alpha(0.24), 2)
					case row == 0 && col == 2:
						p.Fill(tile, warning.Alpha(0.75), 2)
					default:
						p.Stroke(tile, border, 2, 1)
					}
				}
			}
		})
}
