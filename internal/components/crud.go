package components

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
)

// CrudAction describes one compact icon action in a collection toolbar.
type CrudAction struct {
	Label    string
	Disabled bool
	OnClick  func()
}

// CrudActions defines the standard add, duplicate, reorder and remove controls
// attached to an editable list or table. Nil OnClick omits the button.
type CrudActions struct {
	Leading   func()
	Add       CrudAction
	Duplicate CrudAction
	MoveUp    CrudAction
	MoveDown  CrudAction
	Remove    CrudAction
	Trailing  func()
}

// CrudBar renders a consistent, compact icon-only collection toolbar in a fixed
// order (Leading, Add, Duplicate, MoveUp, MoveDown, Remove, Trailing) backed by
// ui.Toolbar for single Tab-stop roving keyboard focus and automatic overflow.
func CrudBar(
	disabled bool,
	actions CrudActions,
) ui.Element {
	return ui.Toolbar(func() {
		if actions.Leading != nil {
			actions.Leading()
		}
		items := []struct {
			key    string
			icon   *ui.SVG
			action CrudAction
		}{
			{"add", icons.Lucide.Plus(), actions.Add},
			{"duplicate", icons.Lucide.Copy(), actions.Duplicate},
			{"up", icons.Lucide.ArrowUp(), actions.MoveUp},
			{"down", icons.Lucide.ArrowDown(), actions.MoveDown},
			{"remove", icons.Lucide.Trash2(), actions.Remove},
		}
		for _, item := range items {
			if item.action.OnClick == nil {
				continue
			}
			ActionButton(item.icon, item.action.Label).
				Disabled(disabled || item.action.Disabled).
				OnClick(binding.Action(item.action.OnClick))
		}
		if actions.Trailing != nil {
			actions.Trailing()
		}
	}).Style(style.Padding(0), style.Gap(4))
}
