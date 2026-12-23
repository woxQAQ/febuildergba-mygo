// Package components owns window chrome, per-window editing state and shared
// UI widgets. Page content and navigation belong to pages; system interfaces
// belong to app, and pure value parsing belongs to internal/input.
package components

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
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
	Command     func()
	Save        func(bool)
	Run         func()
	Controls    func()
}

func ApplyTheme() {
	ui.Current().SetThemes(theme(ui.LightTheme()), theme(ui.DarkTheme()))
}

// SetupToastViewport positions transient toasts in the bottom-right corner
// above any document footer so notifications stay legible without covering
// editing controls or table layout bars.
func SetupToastViewport() {
	ui.ToastViewport(func(v ui.Element) {
		v.Style(
			style.AlignSelf(style.End),
			style.Margin(0, 16, 44, 0),
		)
	})
}

func theme(t *ui.Theme) *ui.Theme {
	t.Spacing, t.Radius = 3, 5
	t.FontSize = FontBody
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	if t.Dark {
		t.Background, t.Surface = style.Hex("#12151A"), style.Hex("#1E232B")
		t.Border = style.Hex("#303845")
		t.Text, t.TextMuted = style.Hex("#E8EDF3"), style.Hex("#95A2B3")
		t.Accent = style.Hex("#5680E0")
		t.AccentHover = style.Hex("#6A91EA")
		t.AccentPressed = style.Hex("#436CCC")
		t.InactiveAccent = style.Hex("#4B5B78")
		t.Focus = style.Hex("#82A6F2")
		t.Success, t.Warning, t.Danger = style.Hex(
			"#64C096",
		), style.Hex(
			"#E0B052",
		), style.Hex(
			"#ED7478",
		)
		t.Inverse, t.InverseText = style.Hex("#E8EDF3"), style.Hex("#12151A")
		t.Scrollbar = style.RGBA(232, 237, 243, 0.24)
		t.Selection = t.Focus.Alpha(0.30)
	} else {
		t.Background, t.Surface = style.Hex("#FAFBFC"), style.Hex("#F2F4F7")
		t.Border = style.Hex("#D1D7E0")
		t.Text, t.TextMuted = style.Hex("#161C24"), style.Hex("#55606E")
		t.Accent = style.Hex("#23479E")
		t.AccentHover = style.Hex("#1D3C87")
		t.AccentPressed = style.Hex("#16306E")
		t.InactiveAccent = style.Hex("#6D7D99")
		t.Focus = style.Hex("#2D5CC7")
		t.Success, t.Warning, t.Danger = style.Hex(
			"#1D6E4E",
		), style.Hex(
			"#9A6712",
		), style.Hex(
			"#B62B30",
		)
		t.Inverse, t.InverseText = style.Hex("#1B222C"), style.Hex("#F5F7FA")
		t.Scrollbar = style.RGBA(22, 28, 36, 0.24)
		t.Selection = t.Focus.Alpha(0.22)
	}
	t.AccentText = style.Hex("#FFFFFF")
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
	return t
}

// ChromeSurface distinguishes the window title bar, navigation rail and footer
// from the editable canvas.
func ChromeSurface(t *ui.Theme) style.Color {
	if t.Dark {
		return style.Hex("#171B22")
	}
	return style.Hex("#ECEFF3")
}

// BrowserSurface separates per-page record lists from both the outer chrome and
// the primary editing canvas.
func BrowserSurface(t *ui.Theme) style.Color {
	if t.Dark {
		return style.Hex("#151920")
	}
	return style.Hex("#F5F7FA")
}

// StageSurface provides a quiet neutral backdrop for pixel-art previews,
// dialog excerpts and review insets without tinting GBA artwork.
func StageSurface(t *ui.Theme) style.Color {
	if t.Dark {
		return style.Hex("#1A1F27")
	}
	return style.Hex("#F1F4F8")
}

// WorkspaceWidth returns the logical width available to the active page,
// excluding any workspace navigation rail.
func WorkspaceWidth(state *editor.State) float32 {
	c := ui.Current()
	width := c.Size().Peek().Width
	if state != nil {
		width -= state.RailWidth
	}
	return max(float32(0), width)
}

func Header(
	state *editor.State,
	actions HeaderActions,
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	bar := c.TitleBar().Peek()
	width := c.Size().Peek().Width
	leftPad := bar.Left + 10
	bg := ChromeSurface(t)
	if actions.Embedded {
		leftPad = 12
		bg = style.Palette.Background
	}
	ui.Row().Key("document-header").
		Style(style.Height(max(HeaderHeight, bar.Height)), style.NoShrink(true), style.Padding(0, bar.Right+12, 0, leftPad), style.Gap(8), style.Align(style.Center), style.Background(bg), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).
		DragWindow().
		Children(func() {
			if state.Session == nil {
				ui.Text(locales.AppTitle()).
					Style(style.SingleLine(true), style.Grow(1), style.MinWidth(0), style.FontSize(FontWindowTitle), style.FontWeight(style.Bold))
				if actions.Controls != nil {
					ui.Row().Key("window-settings").
						Style(style.Gap(6), style.NoShrink(true), style.Align(style.Center)).
						Children(actions.Controls)
				}
				return
			}
			if actions.Leading != nil {
				ui.Row().Key("header-leading").
					Style(style.Gap(6), style.NoShrink(true), style.Align(style.Center)).
					Children(actions.Leading)
				ui.Divider().Style(style.Height(14), style.NoShrink(true))
			}
			ui.Row().Key("header-center").
				Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).
				Children(func() {
					headerDocumentIdentity(state, width)
					if actions.Breadcrumbs != nil {
						ui.Divider().Style(style.Height(14), style.NoShrink(true))
						actions.Breadcrumbs()
					}
				})
			ui.Toolbar(func() {
				if actions.Command != nil {
					actions.Command()
				}
				dirty := state.Session.Document.State().Dirty
				if actions.Save != nil {
					saveLabel := locales.Save()
					saveAs := locales.SaveAs()
					var save ui.SplitButtonParts
					if dirty && !state.Busy {
						save = ui.PrimarySplitButton(saveLabel)
					} else {
						save = ui.SplitButton(saveLabel)
					}
					save.Group.Key("save-rom").
						Style(style.Height(26)).
						Disabled(state.Busy)
					save.Button.
						Style(style.Padding(0, 10)).
						Tooltip(saveLabel).
						Disabled(state.Busy || !dirty).
						OnClick(binding.Action(func() {
							actions.Save(false)
						}))
					save.Arrow.
						Style(style.Padding(0, 7)).
						Label(saveAs).
						Tooltip(saveAs).
						PopoverMenuButton(
							func(menu *ui.Menu) {
								menu.Item(saveAs).
									Disabled(state.Busy).
									OnClick(binding.Action(func() {
										actions.Save(true)
									}))
							},
							ui.PopoverMenuButtonOptions{
								Placement: ui.Placement{
									Side:   ui.SideBottom,
									Align:  style.End,
									Offset: 4,
								},
							},
						)
				}
				if actions.Run != nil {
					GhostButton(
						icons.Lucide.Gamepad2(),
						locales.RunShort(),
						false,
						state.Busy,
					).
						Label(locales.Run()).
						Tooltip(locales.Run()).
						OnClick(binding.Action(actions.Run))
				}
			}).Key("document-actions").
				Style(style.Padding(0), style.Gap(6), style.NoShrink(true)).
				Label(locales.File())
			if actions.Controls != nil {
				ui.Divider().Style(style.Height(16), style.NoShrink(true))
				ui.Row().Key("window-settings").
					Style(style.Gap(6), style.NoShrink(true), style.Align(style.Center)).
					Children(actions.Controls)
			}
		})
}

func headerDocumentIdentity(
	state *editor.State,
	width float32,
) {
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
	ui.Row().Key("document-identity").
		Style(style.NoShrink(true), style.Gap(6), style.Align(style.Center)).
		Tooltip(tip).
		Children(func() {
			ui.Text(title).
				Style(style.SingleLine(true), style.MaxWidth(maxName), style.MinWidth(0), style.FontSize(FontBody), style.FontWeight(600))
			if state.Busy {
				ui.Row().Key("operation-status-group").
					Style(style.Gap(5), style.Align(style.Center), style.NoShrink(true)).
					Children(func() {
						ui.Spinner().
							Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.Accent)).
							Label(locales.Working())
						ui.Text(locales.Working()).Key("operation-status").
							Role(ui.RoleStatus).
							Style(style.FontSize(FontCaption), style.SingleLine(true), style.TextColor(style.Palette.Accent))
					})
			} else if document.Dirty {
				ui.Box().Key("operation-status").
					Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(style.Palette.Warning), style.NoShrink(true)).
					Role(ui.RoleStatus).
					Label(locales.Dirty()).
					Tooltip(locales.Dirty())
			}
			if width >= 980 {
				ui.Text(version).
					Style(style.FontSize(FontAnnotation), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true))
			}
		})
}

func bannerSurface(t *ui.Theme, accent style.Color) style.Color {
	alpha := float32(0.08)
	if t.Dark {
		alpha = 0.14
	}
	return t.Background.Mix(accent, alpha)
}

func ErrorBanner(state *editor.State) {
	c := ui.Current()
	if state.Err == nil {
		return
	}
	t := ui.Untrack(c.Theme)
	ui.Row().
		Key("error-banner").
		Style(style.NoShrink(true), style.Align(style.Stretch), style.Background(bannerSurface(t, style.Palette.Danger)), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).
		Role(ui.RoleAlert).
		Children(func() {
			ui.Box().
				Style(style.Width(3), style.Background(style.Palette.Danger), style.NoShrink(true))
			ui.Row().
				Style(style.Grow(1), style.MinWidth(0), style.Padding(8, 14, 8, 12), style.Gap(8), style.Align(style.Center)).
				Children(func() {
					ui.Icon(icons.Lucide.AlertCircle()).
						Style(style.Width(15), style.Height(15), style.TextColor(style.Palette.Danger), style.NoShrink(true))
					ui.Text(locales.ErrorTitle()).
						Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Danger), style.NoShrink(true))
					ui.Text(ErrorText(state.Err)).
						Style(style.Grow(1), style.MinWidth(0)).
						Selectable().
						Tooltip(state.Err.Error())
					ActionButton(icons.Lucide.X(), locales.Dismiss()).
						OnClick(binding.Action(func() {
							state.SetErr(nil)
						}))
				})
		})
}

func ExternalChangeBanner(state *editor.State, reload func()) {
	c := ui.Current()
	if !state.External {
		return
	}
	t := ui.Untrack(c.Theme)
	ui.Row().
		Key("external-change-banner").
		Style(style.NoShrink(true), style.Align(style.Stretch), style.Background(bannerSurface(t, style.Palette.Warning)), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).
		Children(func() {
			ui.Box().
				Style(style.Width(3), style.Background(style.Palette.Warning), style.NoShrink(true))
			ui.Row().
				Style(style.Grow(1), style.MinWidth(0), style.Padding(8, 14, 8, 12), style.Gap(10), style.Align(style.Center)).
				Children(func() {
					ui.Icon(icons.Lucide.RefreshCw()).
						Style(style.Width(15), style.Height(15), style.TextColor(style.Palette.Warning), style.NoShrink(true))
					ui.Text(locales.External()).
						Style(style.Grow(1), style.MinWidth(0))
					ui.Button(locales.Reload()).
						Disabled(state.Busy || reload == nil).
						OnClick(binding.Action(func() {
							if reload != nil {
								reload()
							}
						}))
				})
		})
}

// Footer keeps document or table controls outside the scrolling editor.
func Footer() ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	return ui.Column().
		Key("workspace-footer").
		Style(style.NoShrink(true), style.MinWidth(0), style.Padding(6, 14), style.Background(ChromeSurface(t)), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0))
}

// DocumentStatus is used by the byte editor, which has its own system title bar.
func DocumentStatus(state *editor.State) {
	Footer().Children(func() {
		documentMetadata(state, true)
	})
}

func documentMetadata(state *editor.State, showSize bool) {
	c := ui.Current()
	document := state.Session.Document.State()
	t := ui.Untrack(c.Theme)
	status, color := locales.Ready(), style.Palette.TextMuted
	dotColor := style.Transparent
	if document.Dirty {
		status, color, dotColor = locales.Dirty(), style.Palette.Warning, style.Palette.Warning
	}
	if state.Busy {
		status, color, dotColor = locales.Working(), style.Palette.Accent, style.Palette.Accent
	}
	ui.Row().Key("document-metadata").
		Style(style.MinWidth(0), style.NoShrink(true), style.Gap(8), style.Align(style.Center)).
		Children(func() {
			ui.Box().
				Style(style.Padding(2, 6), style.Radius(max(t.Radius-1, 2)), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.NoShrink(true)).
				Children(func() {
					ui.Text(state.Session.Version()).
						Style(style.FontSize(FontAnnotation), style.FontWeight(600), style.TextColor(style.Palette.Text), style.SingleLine(true))
				})
			if showSize {
				ui.Textf("%.2f MiB", float64(document.Size)/(1<<20)).
					Style(style.FontSize(FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true))
			}
			ui.Divider().Style(style.Height(12), style.NoShrink(true))
			ui.Row().Key("operation-status-group").
				Style(style.Gap(5), style.Align(style.Center), style.NoShrink(true)).
				Children(func() {
					if state.Busy {
						ui.Spinner().
							Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.Accent)).
							Label(locales.Working())
					} else if dotColor != style.Transparent {
						ui.Box().
							Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(dotColor), style.NoShrink(true))
					}
					ui.Text(status).Key("operation-status").Role(ui.RoleStatus).
						Style(style.FontSize(FontCaption), style.SingleLine(true), style.TextColor(color))
				})
		})
}
