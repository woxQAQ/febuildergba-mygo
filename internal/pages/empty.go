// Package pages composes the editor's workspace and navigation.
package pages

import (
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

var supportedEditions = [...]string{"FE6", "FE7J", "FE7U", "FE8J", "FE8U"}

func (w *Workspace) empty() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	shortcut := "Ctrl+O"
	if runtime.GOOS == "darwin" {
		shortcut = "⌘O"
	}
	binding.ScrollView("empty-workspace").
		Style(style.Grow(1), style.Padding(32, 24)).
		Children(func() {
			ui.Column().
				Style(style.Width(560), style.MaxWidth(style.Percent(
					100,
				)), style.AlignSelf(style.Center), style.Margin(36, 0, 0, 0), style.Gap(24)).
				Children(func() {
					ui.Row().Key("empty-lead").
						Style(style.Gap(18), style.Align(style.Start)).
						Children(func() {
							emblem()
							ui.Column().
								Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Start)).
								Children(func() {
									ui.Text(locales.EmptyTitle()).
										Style(style.FontSize(components.FontTitle), style.FontWeight(style.Bold)).
										Role(ui.RoleHeading).
										Level(1)
									ui.Text(locales.EmptyDetail()).
										Style(style.TextColor(style.Palette.TextMuted), style.MaxWidth(440))
									label := locales.Open()
									if w.Editor.Busy {
										label = locales.Working()
									}
									ui.Row().
										Style(style.Margin(6, 0, 0, 0), style.Gap(10), style.Align(style.Center)).
										Children(func() {
											ui.PrimaryButton("").
												Key("open-rom").
												Label(label).
												Disabled(w.Editor.Busy || w.Actions.Open == nil).
												OnClick(binding.Action(w.Actions.Open)).
												Children(func() {
													components.ActionLabel(
														icons.Lucide.FolderOpen(),
														label,
													)
												})
											ui.Text(shortcut).
												Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
										})
								})
						})

					ui.Column().Key("empty-editions").
						Style(style.Padding(18, 0, 0, 0), style.BorderColor(style.Palette.Border), style.Gap(10), style.BorderWidth(1, 0, 0, 0)).
						Children(func() {
							ui.Text(locales.EmptyEditions()).
								Style(style.FontSize(components.FontCaption), style.FontWeight(600), style.TextColor(style.Palette.TextMuted))
							ui.Row().
								Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
								Children(func() {
									for _, edition := range supportedEditions {
										ui.Box().Key(edition).
											Style(style.Padding(4, 10), style.Radius(max(t.Radius-1, 2)), style.Background(components.StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
											Children(func() {
												ui.Text(edition).
													Style(style.Font("monospace"), style.FontSize(components.FontCaption), style.FontWeight(600), style.TextColor(style.Palette.Text))
											})
									}
								})
						})

					ui.Column().Key("empty-capabilities").
						Style(style.Padding(18, 0, 0, 0), style.BorderColor(style.Palette.Border), style.Gap(12), style.BorderWidth(1, 0, 0, 0)).
						Children(func() {
							ui.Text(locales.EmptyCapabilities()).
								Style(style.FontSize(components.FontCaption), style.FontWeight(600), style.TextColor(style.Palette.TextMuted))
							ui.Box().
								Style(style.Columns(style.Repeat(4, style.Fr(1))), style.Gap(14), style.Align(style.Start)).
								Children(func() {
									for groupIndex, groupPages := range workspaceGroups {
										group := workspaceGroup(groupIndex)
										ui.Column().
											Key(group).
											Style(style.Gap(6)).
											Children(func() {
												ui.Text(workspaceGroupLabel(group)).
													Style(style.FontSize(components.FontCaption), style.FontWeight(600), style.TextColor(style.Palette.Text))
												for _, destination := range groupPages {
													ui.Text(locales.Label(string(destination))).
														Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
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
func emblem() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	stage := components.StageSurface(t)
	border := style.Palette.Border
	accent := style.Palette.Accent
	warning := style.Palette.Warning
	ui.Box().Key("tactical-emblem").
		Style(style.Width(48), style.Height(48), style.NoShrink(true)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, stage, 6)
			p.Border(r, border, 1, 6)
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
						p.Border(tile, border, 1, 2)
					}
				}
			}
		})
}
