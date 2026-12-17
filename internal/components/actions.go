package components

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
)

func GhostIconButton(
	icon *ui.SVG,
	label string,
	disabled bool,
) ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	button := ui.ButtonBase().
		Style(style.Width(28), style.Height(26), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.Radius(t.Radius)).
		FocusRing(true).
		Label(label).
		Tooltip(label).
		Disabled(disabled)
	iconColor := style.Palette.TextMuted
	if disabled {
		iconColor = iconColor.Alpha(0.45)
	} else {
		button.Style(ghostStates())
	}
	return button.Children(func() {
		ui.Icon(icon).
			Style(style.Width(16), style.Height(16), style.TextColor(iconColor))
	})
}

// GhostButton blends an icon-and-label action into window chrome at rest and
// highlights with accent text when emphasized (such as Save with dirty edits).
func GhostButton(
	icon *ui.SVG,
	label string,
	accent, disabled bool,
) ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	button := ui.ButtonBase().
		Style(style.Height(26), style.Padding(0, 8), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.Radius(t.Radius)).
		FocusRing(true).
		Label(label).
		Disabled(disabled)
	iconColor, textColor := style.Palette.TextMuted, style.Palette.Text
	if disabled {
		iconColor = style.Palette.TextMuted.Alpha(0.45)
		textColor = style.Palette.TextMuted.Alpha(0.45)
	} else if accent {
		iconColor, textColor = style.Palette.Accent, style.Palette.Accent
		hoverAlpha, pressAlpha := float32(0.10), float32(0.18)
		if t.Dark {
			hoverAlpha, pressAlpha = 0.18, 0.26
		}
		button.Style(
			style.Hover(
				style.Background(style.Palette.Accent.Alpha(hoverAlpha)),
			),
			style.Pressed(
				style.Background(style.Palette.Accent.Alpha(pressAlpha)),
			),
		)
	} else {
		button.Style(ghostStates())
	}
	return button.Children(func() {
		ui.Row().
			Style(style.Gap(6), style.Align(style.Center)).
			Children(func() {
				ui.Icon(icon).
					Style(style.Width(15), style.Height(15), style.TextColor(iconColor), style.NoShrink(true))
				text := ui.Text(label).
					Style(style.SingleLine(true), style.TextColor(textColor))
				if accent && !disabled {
					text.Style(style.FontWeight(600))
				}
			})
	})
}

// ActionButton names a compact, familiar toolbar action for keyboard users and
// assistive technology. Actions with distinct consequences keep their text.
func ActionButton(icon *ui.SVG, label string) ui.Element {
	return ui.Button("").
		Style(style.Width(28), style.Height(26), style.Padding(0), style.NoShrink(true)).
		Label(label).Tooltip(label).
		Children(func() {
			ui.Icon(icon).Style(style.Width(16), style.Height(16))
		})
}

// ActionLabel pairs an action's name with an icon inside a button or segment.
func ActionLabel(icon *ui.SVG, label string) {
	ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		ui.Icon(icon).
			Style(style.Width(16), style.Height(16), style.NoShrink(true))
		ui.Text(label).Style(style.SingleLine(true))
	})
}

// ActionToggle keeps a toolbar preference visible as a pressed icon button.
func ActionToggle(
	on *bool,
	icon *ui.SVG,
	label string,
) ui.Element {
	return binding.Toggle(on, "").
		Style(style.Width(28), style.Height(26), style.Padding(0), style.NoShrink(true)).
		Label(label).Tooltip(label).
		Children(func() {
			ui.Icon(icon).Style(style.Width(16), style.Height(16))
		})
}

// IconOption names one choice in an icon-only segmented control.
type IconOption struct {
	Icon  *ui.SVG
	Label string
}

// IconSegments preserves a single Tab stop and arrow-key selection for tools.
func IconSegments(
	selected *int,
	options ...IconOption,
) ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	value := ui.NewSignal(*selected)
	parts := ui.SegmentedBase(value)
	return parts.Group.Style(style.Align(style.Stretch), style.Padding(2), style.Gap(2), style.Radius(t.Radius), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
		OnChange(func() { *selected = value.Peek(); binding.Changed() }).
		Children(func() {
			for index, option := range options {
				segment := parts.Segment().
					Style(style.Width(28), style.Height(26), style.Padding(0), style.Radius(max(t.Radius-2, 0)), style.TextColor(style.Palette.TextMuted), ghostStates()).
					Label(option.Label).
					Tooltip(option.Label)
				segment.Style(
					style.When(
						func() bool { return value.Get() == index },
						style.Background(
							style.LightDark(
								style.Palette.Background,
								style.Palette.SurfacePressed,
							),
						),
						style.BorderWidth(1),
						style.BorderColor(style.Palette.Border),
						style.TextColor(style.Palette.Text),
					),
				)
				segment.Children(
					func() { ui.Icon(option.Icon).Style(style.Width(16), style.Height(16)) },
				)
			}
		})
}

func ghostStates() style.Attr {
	return style.Of(
		style.Hover(
			style.Background(style.Palette.SurfaceHover),
			style.TextColor(style.Palette.Text),
		),
		style.Pressed(
			style.Background(style.Palette.SurfacePressed),
			style.TextColor(style.Palette.Text),
		),
	)
}
