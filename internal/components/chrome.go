// Package components owns window chrome, per-window editing state and shared
// UI widgets. Page content and navigation belong to pages; system interfaces
// belong to app, and pure value parsing belongs to internal/input.
package components

import (
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

const HeaderHeight = 48

// HeaderActions connects window chrome controls to the owning workspace.
type HeaderActions struct {
	Leading  func()
	Save     func(bool)
	Run      func()
	Controls func()
}

func ApplyTheme(c *ui.Context) {
	t := *c.Theme()
	t.Spacing, t.Radius = 3, 5
	t.FontSize = FontBody
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	if t.Dark {
		t.Background, t.Surface = ui.Hex("#12151A"), ui.Hex("#1E232B")
		t.Border = ui.Hex("#303845")
		t.Text, t.TextMuted = ui.Hex("#E8EDF3"), ui.Hex("#95A2B3")
		t.Accent = ui.Hex("#5680E0")
		t.AccentHover = ui.Hex("#6A91EA")
		t.AccentPressed = ui.Hex("#436CCC")
		t.InactiveAccent = ui.Hex("#4B5B78")
		t.Focus = ui.Hex("#82A6F2")
		t.Success, t.Warning, t.Danger = ui.Hex(
			"#64C096",
		), ui.Hex(
			"#E0B052",
		), ui.Hex(
			"#ED7478",
		)
		t.Inverse, t.InverseText = ui.Hex("#E8EDF3"), ui.Hex("#12151A")
		t.Scrollbar = ui.RGBA(232, 237, 243, 0.24)
		t.Selection = t.Focus.Alpha(0.30)
	} else {
		t.Background, t.Surface = ui.Hex("#FAFBFC"), ui.Hex("#F2F4F7")
		t.Border = ui.Hex("#D1D7E0")
		t.Text, t.TextMuted = ui.Hex("#161C24"), ui.Hex("#55606E")
		t.Accent = ui.Hex("#23479E")
		t.AccentHover = ui.Hex("#1D3C87")
		t.AccentPressed = ui.Hex("#16306E")
		t.InactiveAccent = ui.Hex("#6D7D99")
		t.Focus = ui.Hex("#2D5CC7")
		t.Success, t.Warning, t.Danger = ui.Hex(
			"#1D6E4E",
		), ui.Hex(
			"#9A6712",
		), ui.Hex(
			"#B62B30",
		)
		t.Inverse, t.InverseText = ui.Hex("#1B222C"), ui.Hex("#F5F7FA")
		t.Scrollbar = ui.RGBA(22, 28, 36, 0.24)
		t.Selection = t.Focus.Alpha(0.22)
	}
	t.AccentText = ui.Hex("#FFFFFF")
	t.SurfaceHover = t.Surface.Mix(t.Border, 0.48)
	t.SurfacePressed = t.Surface.Mix(t.Border, 0.78)
	t.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 10,
		ThumbWidth: 5,
		MinLength:  28,
		Thumb:      t.Scrollbar,
		Hover:      t.TextMuted.Alpha(0.45),
		Active:     t.TextMuted.Alpha(0.65),
	}
	c.SetTheme(&t)
}

// ChromeSurface distinguishes the window title bar, navigation rail and footer
// from the editable canvas.
func ChromeSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#171B22")
	}
	return ui.Hex("#ECEFF3")
}

// BrowserSurface separates per-page record lists from both the outer chrome and
// the primary editing canvas.
func BrowserSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#151920")
	}
	return ui.Hex("#F5F7FA")
}

// StageSurface provides a quiet neutral backdrop for pixel-art previews,
// dialog excerpts and review insets without tinting GBA artwork.
func StageSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#1A1F27")
	}
	return ui.Hex("#F1F4F8")
}

// WorkspaceWidth returns the logical width available to the active page,
// excluding any workspace navigation rail.
func WorkspaceWidth(c *ui.Context, state *editor.State) float32 {
	width, _ := c.Size()
	if state != nil {
		width -= state.RailWidth
	}
	return max(float32(0), width)
}

func Header(
	c *ui.Context,
	state *editor.State,
	actions HeaderActions,
) {
	t := c.Theme()
	bar := c.TitleBar()
	width, _ := c.Size()
	ui.Row(c.Key("document-header")).
		Height(max(HeaderHeight, bar.Height)).
		Shrink(0).
		Padding(0, bar.Right+14, 0, bar.Left+12).
		Gap(10).
		AlignItems(ui.Center).
		Background(ChromeSurface(t)).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		DragWindow().
		Children(func() {
			if actions.Leading != nil {
				actions.Leading()
			}
			ui.Row(c.Key("document-identity")).
				Grow(1).
				MinWidth(0).
				Gap(10).
				AlignItems(ui.Center).
				Children(func() {
					title := locales.AppTitle()
					if state.Session != nil {
						title = filepath.Base(
							state.Session.Document.State().Path,
						)
					}
					ui.Text(c, title).SingleLine().Tooltip(title).MinWidth(0).
						FontSize(FontWindowTitle).Bold()
					if state.Session != nil {
						documentMetadata(c, state, width >= 860)
					}
				})
			if state.Session != nil {
				ui.Row(c.Key("document-actions")).
					Gap(6).
					AlignItems(ui.Center).
					Shrink(0).
					Role(ui.RoleToolbar).
					Label(locales.File()).
					Children(func() {
						dirty := state.Session.Document.State().Dirty
						if actions.Save != nil {
							button := ui.SplitButton
							if dirty {
								button = ui.PrimarySplitButton
							}
							parts := button(c.Key("save-rom"), "")
							parts.Group.Disabled(state.Busy)
							label := locales.Save()
							parts.Button.Label(label).
								Disabled(!dirty).
								OnClick(func() {
									actions.Save(false)
								}).
								Children(func() {
									ActionLabel(c, icons.Lucide.Save(), label)
								})
							saveAs := locales.SaveAs()
							parts.Arrow.Label(saveAs).Tooltip(saveAs).
								PopoverMenuButton(func(menu *ui.Menu) {
									if menu.Item(saveAs).
										Disabled(state.Busy).
										Chosen() {
										actions.Save(true)
									}
								})
						}
						if actions.Run != nil {
							label := locales.Run()
							if width < 760 {
								label = locales.RunShort()
							}
							ui.Button(c.Key("run-rom"), "").
								Label(locales.Run()).
								Tooltip(locales.Run()).
								Disabled(state.Busy).
								OnClick(actions.Run).
								Children(func() {
									ActionLabel(
										c,
										icons.Lucide.Gamepad2(),
										label,
									)
								})
						}
					})
				ui.Box(c).Width(1).Height(18).Background(t.Border).Shrink(0)
			}
			ui.Row(c.Key("window-settings")).
				Gap(6).
				Shrink(0).
				AlignItems(ui.Center).
				Children(func() {
					if actions.Controls != nil {
						actions.Controls()
					}
					language, tag := "English", "en"
					if i18n.Base(i18n.Locale()) != "zh" {
						language, tag = "中文", "zh-Hans"
					}
					ui.Button(c.Key("interface-language"), language).
						FontSize(FontCaption).
						OnClick(func() {
							mygo.App.SetLocale(tag)
						})
				})
		})
}

func bannerSurface(t *ui.Theme, accent ui.Color) ui.Color {
	alpha := float32(0.08)
	if t.Dark {
		alpha = 0.14
	}
	return t.Background.Mix(accent, alpha)
}

func ErrorBanner(c *ui.Context, state *editor.State) {
	if state.Err == nil {
		return
	}
	t := c.Theme()
	ui.Row(c.Key("error-banner")).Shrink(0).Role(ui.RoleAlert).
		AlignItems(ui.Stretch).
		Background(bannerSurface(t, t.Danger)).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		Children(func() {
			ui.Box(c).Width(3).Background(t.Danger).Shrink(0)
			ui.Row(c).
				Grow(1).
				MinWidth(0).
				Padding(8, 14, 8, 12).
				Gap(8).
				AlignItems(ui.Center).
				Children(func() {
					ui.Icon(c, icons.Lucide.AlertCircle()).
						Size(15, 15).
						TextColor(t.Danger).
						Shrink(0)
					ui.Text(c, locales.ErrorTitle()).Bold().TextColor(t.Danger).Shrink(0)
					ui.Text(c, ErrorText(state.Err)).
						Grow(1).
						MinWidth(0).
						Selectable().
						Tooltip(state.Err.Error())
					ActionButton(c, icons.Lucide.X(), locales.Dismiss()).
						OnClick(func() {
							state.SetErr(nil)
						})
				})
		})
}

func ExternalChangeBanner(c *ui.Context, state *editor.State, reload func()) {
	if !state.External {
		return
	}
	t := c.Theme()
	ui.Row(c.Key("external-change-banner")).Shrink(0).
		AlignItems(ui.Stretch).
		Background(bannerSurface(t, t.Warning)).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		Children(func() {
			ui.Box(c).Width(3).Background(t.Warning).Shrink(0)
			ui.Row(c).
				Grow(1).
				MinWidth(0).
				Padding(8, 14, 8, 12).
				Gap(10).
				AlignItems(ui.Center).
				Children(func() {
					ui.Icon(c, icons.Lucide.RefreshCw()).
						Size(15, 15).
						TextColor(t.Warning).
						Shrink(0)
					ui.Text(c, locales.External()).Grow(1).MinWidth(0)
					ui.Button(c, locales.Reload()).
						Disabled(state.Busy || reload == nil).
						OnClick(func() {
							if reload != nil {
								reload()
							}
						})
				})
		})
}

// Footer keeps document or table controls outside the scrolling editor.
func Footer(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c.Key("workspace-footer")).Shrink(0).MinWidth(0).
		Padding(6, 14).Background(ChromeSurface(t)).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
}

// DocumentStatus is used by the byte editor, which has its own system title bar.
func DocumentStatus(c *ui.Context, state *editor.State) {
	Footer(c).Children(func() {
		documentMetadata(c, state, true)
	})
}

func documentMetadata(c *ui.Context, state *editor.State, showSize bool) {
	document := state.Session.Document.State()
	t := c.Theme()
	status, color := locales.Ready(), t.TextMuted
	dotColor := ui.Transparent
	if document.Dirty {
		status, color, dotColor = locales.Dirty(), t.Warning, t.Warning
	}
	if state.Busy {
		status, color, dotColor = locales.Working(), t.Accent, t.Accent
	}
	ui.Row(c.Key("document-metadata")).
		MinWidth(0).
		Shrink(0).
		Gap(8).
		AlignItems(ui.Center).
		Children(func() {
			ui.Box(c).
				Padding(2, 6).
				Radius(max(t.Radius-1, 2)).
				Background(t.Surface).
				Border(1, t.Border).
				Shrink(0).
				Children(func() {
					ui.Text(c, state.Session.Version()).
						FontSize(FontAnnotation).
						FontWeight(600).
						TextColor(t.Text).
						SingleLine()
				})
			if showSize {
				ui.Textf(c, "%.2f MiB", float64(document.Size)/(1<<20)).
					FontSize(FontCaption).
					FontFeatures("tnum").
					TextColor(t.TextMuted).
					SingleLine().
					Shrink(0)
			}
			ui.Box(c).Width(1).Height(12).Background(t.Border).Shrink(0)
			ui.Row(c.Key("operation-status-group")).
				Gap(5).
				AlignItems(ui.Center).
				Shrink(0).
				Children(func() {
					if dotColor != ui.Transparent {
						ui.Box(c).
							Size(6, 6).
							Radius(3).
							Background(dotColor).
							Shrink(0)
					}
					ui.Text(c.Key("operation-status"), status).Role(ui.RoleStatus).
						FontSize(FontCaption).SingleLine().TextColor(color)
				})
		})
}
