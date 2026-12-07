// Package components owns window chrome, per-window editing state and shared
// UI widgets. Page content and navigation belong to pages; system interfaces
// belong to app, and pure value parsing belongs to internal/input.
package components

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

const HeaderHeight = 44

// HeaderActions connects window chrome controls to the owning workspace.
type HeaderActions struct {
	// Embedded indicates the header sits beside a full-height sidebar that
	// already occupies the leading title-bar inset.
	Embedded    bool
	Leading     func()
	Breadcrumbs func()
	Save        func(bool)
	Run         func()
	Controls    func()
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
	leftPad := bar.Left + 10
	bg := ChromeSurface(t)
	if actions.Embedded {
		leftPad = 12
		bg = t.Background
	}
	ui.Row(c.Key("document-header")).
		Height(max(HeaderHeight, bar.Height)).
		Shrink(0).
		Padding(0, bar.Right+12, 0, leftPad).
		Gap(8).
		AlignItems(ui.Center).
		Background(bg).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		DragWindow().
		Children(func() {
			if state.Session == nil {
				ui.Text(c, locales.AppTitle()).
					SingleLine().
					Grow(1).
					MinWidth(0).
					FontSize(FontWindowTitle).
					Bold()
				if actions.Controls != nil {
					ui.Row(c.Key("window-settings")).
						Gap(6).
						Shrink(0).
						AlignItems(ui.Center).
						Children(actions.Controls)
				}
				return
			}
			if actions.Leading != nil {
				ui.Row(c.Key("header-leading")).
					Gap(6).
					Shrink(0).
					AlignItems(ui.Center).
					Children(actions.Leading)
				ui.Box(c).Width(1).Height(14).Background(t.Border).Shrink(0)
			}
			ui.Row(c.Key("header-center")).
				Grow(1).
				MinWidth(0).
				Gap(8).
				AlignItems(ui.Center).
				Children(func() {
					headerDocumentIdentity(c, state, width)
					if actions.Breadcrumbs != nil {
						ui.Box(c).
							Width(1).
							Height(14).
							Background(t.Border).
							Shrink(0)
						actions.Breadcrumbs()
					}
				})
			ui.Row(c.Key("document-actions")).
				Gap(6).
				AlignItems(ui.Center).
				Shrink(0).
				Role(ui.RoleToolbar).
				Label(locales.File()).
				Children(func() {
					dirty := state.Session.Document.State().Dirty
					if actions.Save != nil {
						saveLabel := locales.Save()
						saveAs := locales.SaveAs()
						ui.Row(c.Key("save-rom")).
							Gap(1).
							AlignItems(ui.Center).
							Shrink(0).
							Children(func() {
								GhostButton(
									c.Key("save-action"),
									icons.Lucide.Save(),
									saveLabel,
									dirty,
									state.Busy || !dirty,
								).
									Tooltip(saveLabel).
									OnClick(func() {
										actions.Save(false)
									})
								GhostIconButton(
									c.Key("save-as-menu"),
									icons.Lucide.ChevronDown(),
									saveAs,
									state.Busy,
								).
									Size(22, 26).
									PopoverMenuButton(
										func(menu *ui.Menu) {
											if menu.Item(saveAs).
												Disabled(state.Busy).
												Chosen() {
												actions.Save(true)
											}
										},
										ui.PopoverMenuButtonOptions{
											At:   ui.AnchorBottomEnd,
											Self: ui.AnchorTopEnd,
										},
									)
							})
					}
					if actions.Run != nil {
						GhostButton(
							c.Key("run-rom"),
							icons.Lucide.Gamepad2(),
							locales.RunShort(),
							false,
							state.Busy,
						).
							Label(locales.Run()).
							Tooltip(locales.Run()).
							OnClick(actions.Run)
					}
				})
			if actions.Controls != nil {
				ui.Box(c).Width(1).Height(16).Background(t.Border).Shrink(0)
				ui.Row(c.Key("window-settings")).
					Gap(6).
					Shrink(0).
					AlignItems(ui.Center).
					Children(actions.Controls)
			}
		})
}

func headerDocumentIdentity(
	c *ui.Context,
	state *editor.State,
	width float32,
) {
	t := c.Theme()
	document := state.Session.Document.State()
	title := filepath.Base(document.Path)
	version := state.Session.Version()
	status := locales.Ready()
	if document.Dirty {
		status = locales.Dirty()
	}
	if state.Busy {
		status = locales.Working()
	}
	tip := fmt.Sprintf(
		"%s · %s · %.2f MiB · %s",
		title,
		version,
		float64(document.Size)/(1<<20),
		status,
	)
	maxName := float32(180)
	if width < 980 {
		maxName = 136
	}
	ui.Row(c.Key("document-identity")).
		Shrink(0).
		Gap(6).
		AlignItems(ui.Center).
		Tooltip(tip).
		Children(func() {
			ui.Text(c, title).
				SingleLine().
				MaxWidth(maxName).
				MinWidth(0).
				FontSize(FontBody).
				FontWeight(600)
			if state.Busy {
				ui.Row(c.Key("operation-status-group")).
					Gap(4).
					AlignItems(ui.Center).
					Shrink(0).
					Children(func() {
						ui.Box(c).
							Size(6, 6).
							Radius(3).
							Background(t.Accent).
							Shrink(0)
						ui.Text(c.Key("operation-status"), locales.Working()).
							Role(ui.RoleStatus).
							FontSize(FontCaption).
							SingleLine().
							TextColor(t.Accent)
					})
			} else if document.Dirty {
				ui.Box(c.Key("operation-status")).
					Size(6, 6).
					Radius(3).
					Background(t.Warning).
					Shrink(0).
					Role(ui.RoleStatus).
					Label(locales.Dirty()).
					Tooltip(locales.Dirty())
			}
			if width >= 980 {
				ui.Text(c, version).
					FontSize(FontAnnotation).
					FontWeight(600).
					TextColor(t.TextMuted).
					SingleLine().
					Shrink(0)
			}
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
