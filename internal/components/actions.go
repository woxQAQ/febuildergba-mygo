package components

import "github.com/egoist/mygo/ui"

// GhostIconButton blends an icon action into window chrome at rest and only
// reveals a surface fill on hover or press.
func GhostIconButton(
	c *ui.Context,
	icon *ui.SVG,
	label string,
	disabled bool,
) ui.Element {
	t := c.Theme()
	button := ui.ButtonBase(c).
		Size(28, 26).
		Shrink(0).
		Justify(ui.Center).
		AlignItems(ui.Center).
		Radius(t.Radius).
		FocusRing(true).
		Label(label).
		Tooltip(label).
		Disabled(disabled)
	iconColor := t.TextMuted
	if disabled {
		iconColor = t.TextMuted.Alpha(0.45)
	} else if button.Pressed() {
		button.Background(t.SurfacePressed)
		iconColor = t.Text
	} else if button.Hovered() {
		button.Background(t.SurfaceHover)
		iconColor = t.Text
	}
	return button.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(iconColor)
	})
}

// GhostButton blends an icon-and-label action into window chrome at rest and
// highlights with accent text when emphasized (such as Save with dirty edits).
func GhostButton(
	c *ui.Context,
	icon *ui.SVG,
	label string,
	accent, disabled bool,
) ui.Element {
	t := c.Theme()
	button := ui.ButtonBase(c).
		Height(26).
		Padding(0, 8).
		Shrink(0).
		Justify(ui.Center).
		AlignItems(ui.Center).
		Radius(t.Radius).
		FocusRing(true).
		Label(label).
		Disabled(disabled)
	iconColor, textColor := t.TextMuted, t.Text
	if disabled {
		iconColor = t.TextMuted.Alpha(0.45)
		textColor = t.TextMuted.Alpha(0.45)
	} else if accent {
		iconColor, textColor = t.Accent, t.Accent
		hoverAlpha, pressAlpha := float32(0.10), float32(0.18)
		if t.Dark {
			hoverAlpha, pressAlpha = 0.18, 0.26
		}
		if button.Pressed() {
			button.Background(t.Accent.Alpha(pressAlpha))
		} else if button.Hovered() {
			button.Background(t.Accent.Alpha(hoverAlpha))
		}
	} else if button.Pressed() {
		button.Background(t.SurfacePressed)
		iconColor = t.Text
	} else if button.Hovered() {
		button.Background(t.SurfaceHover)
		iconColor = t.Text
	}
	return button.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(15, 15).TextColor(iconColor).Shrink(0)
			text := ui.Text(c, label).SingleLine().TextColor(textColor)
			if accent && !disabled {
				text.FontWeight(600)
			}
		})
	})
}

// ActionButton names a compact, familiar toolbar action for keyboard users and
// assistive technology. Actions with distinct consequences keep their text.
func ActionButton(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	return ui.Button(c, "").
		Size(28, 26).Padding(0).Shrink(0).
		Label(label).Tooltip(label).
		Children(func() {
			ui.Icon(c, icon).Size(16, 16)
		})
}

// ActionLabel pairs an action's name with an icon inside a button or segment.
func ActionLabel(c *ui.Context, icon *ui.SVG, label string) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icon).Size(16, 16).Shrink(0)
		ui.Text(c, label).SingleLine()
	})
}

// ActionToggle keeps a toolbar preference visible as a pressed icon button.
func ActionToggle(
	c *ui.Context,
	on *bool,
	icon *ui.SVG,
	label string,
) ui.Element {
	return ui.Toggle(c, on, "").
		Size(28, 26).Padding(0).Shrink(0).
		Label(label).Tooltip(label).
		Children(func() {
			ui.Icon(c, icon).Size(16, 16)
		})
}

// IconOption names one choice in an icon-only segmented control.
type IconOption struct {
	Icon  *ui.SVG
	Label string
}

// IconSegments preserves a single Tab stop and arrow-key selection for tools.
func IconSegments(
	c *ui.Context,
	selected *int,
	options ...IconOption,
) ui.Element {
	t := c.Theme()
	parts := ui.SegmentedBase(c, selected, len(options))
	return parts.Track.
		AlignItems(ui.Stretch).Padding(2).Gap(2).
		Radius(t.Radius).Background(t.Surface).Border(1, t.Border).
		Children(func() {
			for index, option := range options {
				segment := parts.Segment(index).
					Size(28, 26).Padding(0).Radius(max(t.Radius-2, 0)).
					Label(option.Label).Tooltip(option.Label)
				if index == *selected {
					background := t.Background
					if t.Dark {
						background = t.SurfacePressed
					}
					segment.Background(background).Border(1, t.Border).TextColor(t.Text)
				} else {
					segment.TextColor(t.TextMuted)
					if segment.Hovered() {
						segment.Background(t.SurfaceHover).TextColor(t.Text)
					}
				}
				segment.Children(
					func() {
						ui.Icon(c, option.Icon).Size(16, 16)
					},
				)
			}
		})
}
