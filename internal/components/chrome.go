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

const HeaderHeight = 60

func ApplyTheme(c *ui.Context) {
	t := *c.Theme()
	t.Spacing, t.Radius = 3, 4
	t.FontSize = FontBody
	if t.Dark {
		t.Background, t.Surface = ui.Hex("#171F28"), ui.Hex("#263541")
		t.Border = ui.Hex("#405363")
		t.Text, t.TextMuted = ui.Hex("#E7EEF4"), ui.Hex("#AABCCB")
		t.Accent = ui.Hex("#3E6685")
		t.Focus = ui.Hex("#8DBBE0")
		t.Success, t.Warning, t.Danger = ui.Hex(
			"#8CC7A6",
		), ui.Hex(
			"#E6B573",
		), ui.Hex(
			"#F08D86",
		)
	} else {
		t.Background, t.Surface = ui.Hex("#FCFDFE"), ui.Hex("#EDF2F6")
		t.Border = ui.Hex("#CDD8E0")
		t.Text, t.TextMuted = ui.Hex("#20313F"), ui.Hex("#526879")
		t.Accent = ui.Hex("#2B5876")
		t.Focus = ui.Hex("#326F9A")
		t.Success, t.Warning, t.Danger = ui.Hex(
			"#31674E",
		), ui.Hex(
			"#855014",
		), ui.Hex(
			"#A32E29",
		)
	}
	t.AccentText = ui.Hex("#FFFFFF")
	t.SurfaceHover = t.Surface.Mix(t.Border, 0.45)
	t.SurfacePressed = t.Surface.Mix(t.Border, 0.7)
	t.AccentHover = t.Accent.Mix(t.AccentText, 0.07)
	t.AccentPressed = t.Accent.Mix(ui.RGB(0, 0, 0), 0.15)
	t.Selection = t.Focus.Alpha(0.28)
	c.SetTheme(&t)
}

// ChromeSurface distinguishes the window controls from the editable canvas.
func ChromeSurface(t *ui.Theme) ui.Color {
	return t.Surface.Mix(t.Border, 0.18)
}

func Header(
	c *ui.Context,
	state *editor.State,
	save func(bool),
	run, controls func(),
) {
	t := c.Theme()
	bar := c.TitleBar()
	width, _ := c.Size()
	ui.Row(c.Key("document-header")).
		Height(max(HeaderHeight, bar.Height)).
		Shrink(0).
		Padding(0, bar.Right+16, 0, bar.Left+16).
		Gap(12).
		AlignItems(ui.Center).
		Background(ChromeSurface(t)).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		DragWindow().
		Children(func() {
			ui.Column(c.Key("document-identity")).
				Grow(1).
				MinWidth(0).
				Gap(3).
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
						documentMetadata(c, state)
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
						if save != nil {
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
									save(false)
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
										save(true)
									}
								})
						}
						if run != nil {
							label := locales.Run()
							if width < 680 {
								label = locales.RunShort()
							}
							ui.Button(c.Key("run-rom"), "").
								Label(locales.Run()).
								Tooltip(locales.Run()).
								Disabled(state.Busy).
								OnClick(run).
								Children(func() {
									ActionLabel(
										c,
										icons.Lucide.Gamepad2(),
										label,
									)
								})
						}
					})
			}
			ui.Row(c.Key("window-settings")).
				Gap(6).
				Shrink(0).
				AlignItems(ui.Center).
				Children(func() {
					controls()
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

func ErrorBanner(c *ui.Context, state *editor.State) {
	if state.Err == nil {
		return
	}
	t := c.Theme()
	ui.Row(c.Key("error-banner")).Shrink(0).Role(ui.RoleAlert).
		Padding(10, 16).
		Gap(8).
		AlignItems(ui.Center).
		Background(t.Background).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		Children(func() {
			ui.Text(c, locales.ErrorTitle()).Bold().TextColor(t.Danger)
			ui.Text(c, ErrorText(state.Err)).
				Grow(1).
				Selectable().
				Tooltip(state.Err.Error())
			ActionButton(c, icons.Lucide.X(), locales.Dismiss()).
				OnClick(func() {
					state.SetErr(nil)
				})
		})
}

func ExternalChangeBanner(c *ui.Context, state *editor.State, reload func()) {
	if !state.External {
		return
	}
	t := c.Theme()
	ui.Row(c.Key("external-change-banner")).Shrink(0).
		Padding(10, 16).
		Gap(12).
		AlignItems(ui.Center).
		Background(t.Background).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		Children(func() {
			ui.Text(c, locales.External()).Grow(1)
			ui.Button(c, locales.Reload()).
				Disabled(state.Busy || reload == nil).
				OnClick(func() {
					if reload != nil {
						reload()
					}
				})
		})
}

// Footer keeps document or table controls outside the scrolling editor.
func Footer(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c.Key("workspace-footer")).Shrink(0).MinWidth(0).
		Padding(6, 16).Background(ChromeSurface(t)).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border)
}

// DocumentStatus is used by the byte editor, which has its own system title bar.
func DocumentStatus(c *ui.Context, state *editor.State) {
	Footer(c).Children(func() {
		documentMetadata(c, state)
	})
}

func documentMetadata(c *ui.Context, state *editor.State) {
	document := state.Session.Document.State()
	t := c.Theme()
	status, color := locales.Ready(), t.TextMuted
	if document.Dirty {
		status, color = locales.Dirty(), t.Warning
	}
	if state.Busy {
		status, color = locales.Working(), t.TextMuted
	}
	ui.Row(c.Key("document-metadata")).
		MinWidth(0).
		Gap(8).
		AlignItems(ui.Center).
		Children(func() {
			ui.Textf(c, "%s  %.2f MiB", state.Session.Version(), float64(document.Size)/(1<<20)).
				FontSize(FontCaption).
				FontFeatures("tnum").
				TextColor(t.TextMuted).
				SingleLine().
				Shrink(0)
			ui.Box(c).Width(1).Height(10).Background(t.Border).Shrink(0)
			ui.Text(c.Key("operation-status"), status).Role(ui.RoleStatus).
				FontSize(FontCaption).SingleLine().TextColor(color).MinWidth(0)
		})
}
