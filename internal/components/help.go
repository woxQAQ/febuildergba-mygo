package components

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// HelpButton renders a quiet `?` button whose light-dismissible popover holds
// format rules and contextual guidance, keeping the main workspace free of
// permanent muted helper paragraphs.
func HelpButton(title, body string) ui.Element {
	c := ui.Current()
	if body == "" {
		return ui.Element{}
	}
	label := title
	if label == "" {
		label = locales.Help()
	}
	t := ui.Untrack(c.Theme)
	btn := ui.ButtonBase().
		Style(style.Width(24), style.Height(24), style.Padding(0), style.Radius(t.Radius), style.NoShrink(true)).
		FocusRing(true).
		Label(label).
		Tooltip(label)
	open := ui.NewSignal(false)
	btn.Style(
		ghostStates(),
		style.When(open, style.Background(style.Palette.SurfacePressed)),
	)
	btn.OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Icon(icons.Lucide.CircleHelp()).
			Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.TextMuted))
	})
	ui.Popover(btn, open, func(panel ui.Element) {
		ui.Column().
			Style(style.MaxWidth(360), style.Padding(8, 10), style.Gap(4)).
			Children(func() {
				if title != "" {
					ui.Text(title).
						Style(style.FontSize(FontCaption), style.FontWeight(style.Bold))
				}
				ui.Text(body).
					Style(style.FontSize(FontCaption), style.TextColor(style.Palette.Text)).
					Selectable()
			})
	})
	return btn
}

// PageHeaderOptions describes the standard top heading bar of a detail pane.
type PageHeaderOptions struct {
	// ID is an optional leading tabular record or entry identifier.
	ID string
	// Title is the primary heading rendered in FontSectionTitle bold.
	Title string
	// Status and StatusAccent render an optional trailing StatusTag next to Title.
	Status       string
	StatusAccent style.Color
	// HelpTitle and Help open a `?` popover beside the heading instead of
	// rendering permanent muted explanation copy below it.
	HelpTitle string
	Help      string
	// Leading renders optional custom content (such as an editable title or
	// preview) instead of the default Title text.
	Leading func()
	// Actions renders optional right-aligned buttons or menus.
	Actions func()
}

// PageHeader renders the shared detail heading with consistent typography,
// bottom divider, optional status tag, contextual `?` help popover and actions.
func PageHeader(opts PageHeaderOptions) ui.Element {
	return ui.Row().
		Style(style.NoShrink(true), style.Width(style.Percent(
			100,
		)), style.MinWidth(0), style.Wrap(true), style.Gap(8), style.Padding(0, 0, 10, 0), style.BorderColor(style.Palette.Border), style.Align(style.Center), style.BorderWidth(0, 0, 1, 0)).
		Children(func() {
			if opts.ID != "" {
				ui.Text(opts.ID).
					Style(style.FontSize(FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true))
			}
			if opts.Leading != nil {
				ui.Row().Key("header-leading").
					Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).
					Children(opts.Leading)
			} else if opts.Title != "" {
				ui.Text(opts.Title).
					Style(style.FontSize(FontSectionTitle), style.FontWeight(style.Bold), style.SingleLine(true), style.MinWidth(0), style.Grow(1)).
					Role(ui.RoleHeading).
					Level(1).
					Tooltip(opts.Title)
			}
			if opts.Status != "" {
				accent := opts.StatusAccent
				if accent == (style.Color{}) {
					accent = style.Palette.TextMuted
				}
				StatusTag(opts.Status, accent)
			}
			if opts.Help != "" {
				HelpButton(opts.HelpTitle, opts.Help)
			}
			if opts.Actions != nil {
				ui.Row().Key("header-actions").
					Style(style.Wrap(true), style.Gap(6), style.Align(style.Center), style.NoShrink(true)).
					Children(opts.Actions)
			}
		})
}

// SectionHeader renders a subsection heading with an optional `?` help popover
// and right-aligned actions.
func SectionHeader(
	title, help string,
	trailing func(),
) ui.Element {
	return ui.Row().
		Style(style.NoShrink(true), style.Width(style.Percent(
			100,
		)), style.MinWidth(0), style.Wrap(true), style.Gap(8), style.Align(style.Center)).
		Children(func() {
			ui.Text(title).
				Style(style.FontWeight(style.Bold), style.SingleLine(true), style.MinWidth(0))
			if help != "" {
				HelpButton(title, help)
			}
			ui.Box().Style(style.Grow(1))
			if trailing != nil {
				trailing()
			}
		})
}

// StaleBanner renders a uniform danger notice when a draft or review plan no
// longer matches the current ROM document or table layout.
func StaleBanner(message string) ui.Element {
	return NoticeBanner(style.Palette.Danger, message)
}

// InlineError renders a non-nil domain or validation error consistently in the
// theme's danger color with the raw error string available on hover.
func InlineError(err error) ui.Element {
	if err == nil {
		return ui.Element{}
	}
	return ui.Text(ErrorText(err)).
		Style(style.FontSize(FontCaption), style.TextColor(style.Palette.Danger)).
		Tooltip(err.Error())
}
