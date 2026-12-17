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
	disabled = disabled || open == nil
	if !disabled {
		ui.Shortcut(ui.Alt, ui.KeyEnter, binding.Action(open))
	}
	return ActionButton(
		icons.Lucide.ArrowUpRight(),
		label,
	).
		Style(style.Width(26)).
		Tooltip(label + "\nAlt+Enter").
		Disabled(disabled).
		OnClick(binding.Action(open))
}
