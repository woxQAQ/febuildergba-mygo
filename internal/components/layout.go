package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// ReviewSurface frames a draft or file-import review consistently across pages
// so pending changes, warnings and apply actions stand apart from normal form
// controls without heavy visual weight.
func ReviewSurface(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c).
		Shrink(0).
		Gap(8).
		Padding(12).
		Background(StageSurface(t)).
		Border(1, t.Border).
		Radius(t.Radius)
}

// NoticeBanner renders a restrained semantic notice inside a page or review
// panel, reusing the same tint recipe as top-level document banners.
func NoticeBanner(c *ui.Context, accent ui.Color, message string) ui.Element {
	t := c.Theme()
	return ui.Row(c).
		Shrink(0).
		Padding(6, 10).
		Gap(6).
		AlignItems(ui.Center).
		Background(bannerSurface(t, accent)).
		Border(1, accent.Alpha(0.35)).
		Radius(t.Radius).
		Children(func() {
			ui.Text(c, message).
				FontSize(FontCaption).
				TextColor(accent).
				Grow(1).
				MinWidth(0)
		})
}

// RecordCount renders the standard tabular record summary at the foot of a
// resource browser sidebar.
func RecordCount(c *ui.Context, count int) ui.Element {
	return ui.Text(c, locales.RecordSummary(count)).
		FontSize(FontCaption).
		FontFeatures("tnum").
		TextColor(c.Theme().TextMuted).
		Shrink(0)
}

// EmptyPane renders a quiet muted state when a detail pane has no selected or
// matching item, avoiding an unlabelled blank canvas.
func EmptyPane(c *ui.Context, message string) ui.Element {
	return ui.Column(c).Fill().Padding(16).Children(func() {
		ui.Text(c, message).TextColor(c.Theme().TextMuted)
	})
}

// StatusTag renders a compact, restrained status label tinted by semantic role.
func StatusTag(c *ui.Context, label string, accent ui.Color) ui.Element {
	t := c.Theme()
	bg := t.Surface
	border := t.Border
	if accent != t.TextMuted {
		bg = bannerSurface(t, accent)
		border = accent.Alpha(0.35)
	}
	return ui.Box(c).
		Padding(2, 7).
		Radius(max(t.Radius-1, 2)).
		Background(bg).
		Border(1, border).
		Shrink(0).
		Children(func() {
			ui.Text(c, label).
				FontSize(FontAnnotation).
				FontWeight(600).
				TextColor(accent).
				SingleLine()
		})
}

// LinkButton renders a keyboard-focusable navigation link styled quietly so
// clickable addresses and cross-references remain discoverable and accessible.
func LinkButton(
	c *ui.Context,
	label string,
	mono, disabled bool,
	onClick func(),
) ui.Element {
	t := c.Theme()
	disabled = disabled || onClick == nil
	button := ui.ButtonBase(c).
		Padding(2, 6).
		Radius(max(t.Radius-1, 2)).
		FocusRing(true).
		Label(label).
		Disabled(disabled).
		OnClick(onClick)
	if !disabled {
		if button.Pressed() {
			button.Background(t.SurfacePressed)
		} else if button.Hovered() {
			button.Background(t.SurfaceHover)
		}
	}
	color := t.Accent
	if disabled {
		color = t.TextMuted
	}
	return button.Children(func() {
		text := ui.Text(c, label).
			FontSize(FontCaption).
			TextColor(color).
			SingleLine()
		if mono {
			text.Font("monospace")
		}
	})
}
