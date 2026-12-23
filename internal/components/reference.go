package components

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
)

// ReferenceLink is the trailing open action of a resource field. Its parent row
// scopes Alt+Enter to that field, including the selector's editing focus.
func ReferenceLink(
	label string,
	disabled bool,
	open func(),
) ui.Element {
	return ReferenceLinkPreview(label, disabled, open, nil)
}

// ReferenceLinkPreview attaches an optional rich ui.PreviewCard to a reference
// open button so hovering or focusing the link surfaces contextual details.
func ReferenceLinkPreview(
	label string,
	disabled bool,
	open func(),
	preview func(panel ui.Element),
) ui.Element {
	disabled = disabled || open == nil
	if !disabled {
		ui.Shortcut(ui.Alt, ui.KeyEnter, binding.Action(open))
	}
	btn := ActionButton(
		icons.Lucide.ArrowUpRight(),
		label,
	).
		Style(style.Width(26)).
		Tooltip(label + "\nAlt+Enter").
		Disabled(disabled).
		OnClick(binding.Action(open))
	if !disabled && preview != nil {
		ui.PreviewCard(btn, preview)
	}
	return btn
}
