package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type helpPopoverKey struct{}

// HelpButton renders a quiet `?` button whose light-dismissible popover holds
// format rules and contextual guidance, keeping the main workspace free of
// permanent muted helper paragraphs.
func HelpButton(c *ui.Context, title, body string) ui.Element {
	if body == "" {
		return ui.Element{}
	}
	label := title
	if label == "" {
		label = locales.Help()
	}
	t := c.Theme()
	btn := ui.ButtonBase(c).
		Size(24, 24).
		Padding(0).
		Radius(t.Radius).
		FocusRing(true).
		Shrink(0).
		Label(label).
		Tooltip(label)
	open := ui.Local(btn, helpPopoverKey{}, func() bool {
		return false
	})
	if *open {
		btn.Background(t.SurfacePressed)
	} else if btn.Hovered() {
		btn.Background(t.SurfaceHover)
	}
	iconColor := t.TextMuted
	if *open || btn.Hovered() {
		iconColor = t.Text
	}
	btn.OnClick(func() {
		*open = !*open
	}).Children(func() {
		ui.Icon(c, icons.Lucide.CircleHelp()).
			Size(14, 14).
			TextColor(iconColor)
	})
	ui.Popover(c, btn, open, func() {
		ui.Column(c).
			MaxWidth(360).
			Padding(8, 10).
			Gap(4).
			Children(func() {
				if title != "" {
					ui.Text(c, title).
						FontSize(FontCaption).
						Bold()
				}
				ui.Text(c, body).
					FontSize(FontCaption).
					TextColor(t.Text).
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
	StatusAccent ui.Color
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
func PageHeader(c *ui.Context, opts PageHeaderOptions) ui.Element {
	t := c.Theme()
	return ui.Row(c).
		Shrink(0).
		WidthPercent(100).
		MinWidth(0).
		Wrap().
		Gap(8).
		Padding(0, 0, 10, 0).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		AlignItems(ui.Center).
		Children(func() {
			if opts.ID != "" {
				ui.Text(c, opts.ID).
					FontSize(FontCaption).
					FontFeatures("tnum").
					TextColor(t.TextMuted).
					SingleLine().
					Shrink(0)
			}
			if opts.Leading != nil {
				ui.Row(c.Key("header-leading")).
					Grow(1).
					MinWidth(0).
					Gap(8).
					AlignItems(ui.Center).
					Children(opts.Leading)
			} else if opts.Title != "" {
				ui.Text(c, opts.Title).
					FontSize(FontSectionTitle).
					Bold().
					Role(ui.RoleHeading).
					Level(1).
					Tooltip(opts.Title).
					SingleLine().
					MinWidth(0).
					Grow(1)
			}
			if opts.Status != "" {
				accent := opts.StatusAccent
				if accent == (ui.Color{}) {
					accent = t.TextMuted
				}
				StatusTag(c, opts.Status, accent)
			}
			if opts.Help != "" {
				HelpButton(c.Key("page-help"), opts.HelpTitle, opts.Help)
			}
			if opts.Actions != nil {
				ui.Row(c.Key("header-actions")).
					Wrap().
					Gap(6).
					AlignItems(ui.Center).
					Shrink(0).
					Children(opts.Actions)
			}
		})
}

// SectionHeader renders a subsection heading with an optional `?` help popover
// and right-aligned actions.
func SectionHeader(
	c *ui.Context,
	title, help string,
	trailing func(),
) ui.Element {
	return ui.Row(c).
		Shrink(0).
		WidthPercent(100).
		MinWidth(0).
		Wrap().
		Gap(8).
		AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, title).Bold().SingleLine().MinWidth(0)
			if help != "" {
				HelpButton(c.Key("section-help"), title, help)
			}
			ui.Box(c).Grow(1)
			if trailing != nil {
				trailing()
			}
		})
}

// StaleBanner renders a uniform danger notice when a draft or review plan no
// longer matches the current ROM document or table layout.
func StaleBanner(c *ui.Context, message string) ui.Element {
	return NoticeBanner(c, c.Theme().Danger, message)
}

// InlineError renders a non-nil domain or validation error consistently in the
// theme's danger color with the raw error string available on hover.
func InlineError(c *ui.Context, err error) ui.Element {
	if err == nil {
		return ui.Element{}
	}
	return ui.Text(c, ErrorText(err)).
		FontSize(FontCaption).
		TextColor(c.Theme().Danger).
		Tooltip(err.Error())
}
