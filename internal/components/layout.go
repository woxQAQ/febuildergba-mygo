package components

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// ReviewSurface frames a draft or file-import review consistently across pages
// so pending changes, warnings and apply actions stand apart from normal form
// controls without heavy visual weight.
func ReviewSurface() ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	return ui.Column().
		Style(style.NoShrink(true), style.Gap(8), style.Padding(12), style.Background(StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius))
}

// NoticeBanner renders a restrained semantic notice inside a page or review
// panel, reusing the same tint recipe as top-level document banners.
func NoticeBanner(accent style.Color, message string) ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	return ui.Row().
		Style(style.NoShrink(true), style.Padding(6, 10), style.Gap(6), style.Align(style.Center), style.Background(bannerSurface(t, accent)), style.BorderWidth(1), style.BorderColor(accent.Alpha(0.35)), style.Radius(t.Radius)).
		Children(func() {
			ui.Text(message).
				Style(style.FontSize(FontCaption), style.TextColor(accent), style.Grow(1), style.MinWidth(0))
		})
}

// RecordCount renders the standard tabular record summary at the foot of a
// resource browser sidebar.
func RecordCount(count int) ui.Element {
	return ui.Text(locales.RecordSummary(count)).
		Style(style.FontSize(FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
}

// EmptyPane renders a quiet muted state when a detail pane has no selected or
// matching item, avoiding an unlabelled blank canvas.
func EmptyPane(message string) ui.Element {
	return ui.Column().
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16)).
		Children(func() {
			ui.Text(message).Style(style.TextColor(style.Palette.TextMuted))
		})
}

// StatusTag renders a compact, restrained status label tinted by semantic role.
func StatusTag(label string, accent style.Color) ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	bg := style.Palette.Surface
	border := style.Palette.Border
	if accent != style.Palette.TextMuted {
		bg = bannerSurface(t, accent)
		border = accent.Alpha(0.35)
	}
	return ui.Box().
		Style(style.Padding(2, 7), style.Radius(max(t.Radius-1, 2)), style.Background(bg), style.BorderWidth(1), style.BorderColor(border), style.NoShrink(true)).
		Children(func() {
			ui.Text(label).
				Style(style.FontSize(FontAnnotation), style.FontWeight(600), style.TextColor(accent), style.SingleLine(true))
		})
}

// LinkButton renders a keyboard-focusable navigation link styled quietly so
// clickable addresses and cross-references remain discoverable and accessible.
func LinkButton(
	label string,
	mono, disabled bool,
	onClick func(),
) ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	disabled = disabled || onClick == nil
	button := ui.ButtonBase().
		Style(style.Padding(2, 6), style.Radius(max(t.Radius-1, 2))).
		FocusRing(true).
		Label(label).
		Disabled(disabled).
		OnClick(binding.Action(onClick))
	if !disabled {
		button.Style(ghostStates())
	}
	color := style.Palette.Accent
	if disabled {
		color = style.Palette.TextMuted
	}
	return button.Children(func() {
		text := ui.Text(label).
			Style(style.FontSize(FontCaption), style.TextColor(color), style.SingleLine(true))
		if mono {
			text.Style(style.Font("monospace"))
		}
	})
}
