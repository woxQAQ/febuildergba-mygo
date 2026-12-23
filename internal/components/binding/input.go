// Package binding connects editable page drafts to native controls. The
// page owns the draft even while a filter or a tab hides its controls.
package binding

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
)

// Changed publishes a user action to the window that owns the input. Tool
// windows have separate roots, even when they edit the same document.
func Changed() { ui.Current().Root().SetChanged() }

func Action(fn func()) func() {
	if fn == nil {
		return nil
	}
	return func() { fn(); Changed() }
}

// A text editor carries its caret and undo stack across a change in the
// surrounding layout only if the new input edits the very same signal. Keep
// that signal for the overlapping lifetimes of the two mounts. A programmatic
// replacement of the draft starts a new edit. Only the UI thread accesses it.
type textBinding struct {
	value     *ui.Signal[string]
	mounts    int
	element   ui.Element
	selection func() (int, int)
	restore   func(int, int)
}

func Text[E interface {
	OnChange(func()) E
	TextSelection() (int, int)
	SetTextSelection(int, int) E
	Ref(*ui.Element) ui.Element
}](dst *string, makeInput func(*ui.Signal[string]) E) E {
	w := windows[ui.Current()]
	editors := make(map[*string]*textBinding)
	if w != nil {
		editors = w.editors
	}
	field := editors[dst]
	if field == nil || field.value.Peek() != *dst {
		field = &textBinding{value: ui.NewSignal(*dst)}
		editors[dst] = field
	}
	field.mounts++
	input := makeInput(field.value)
	var el ui.Element
	input.Ref(&el)
	field.element, field.selection = el, input.TextSelection
	field.restore = func(start, end int) { input.SetTextSelection(start, end) }
	if w != nil {
		w.follow(el)
	}
	ui.OnCleanup(func() {
		field.mounts--
		if field.mounts == 0 && editors[dst] == field {
			delete(editors, dst)
		}
	})
	return input.OnChange(func() {
		*dst = field.value.Peek()
		Changed()
	})
}

func Combobox(dst *string, labels []string) *ui.TextInputElement {
	return Text(
		dst,
		func(v *ui.Signal[string]) *ui.TextInputElement { return ui.Combobox(v, labels) },
	)
}

func Autocomplete(dst *string, labels []string) *ui.TextInputElement {
	return Text(
		dst,
		func(v *ui.Signal[string]) *ui.TextInputElement { return ui.Autocomplete(v, labels) },
	)
}

// Use OnChange for user edits only. In particular, reading a ROM or
// restoring a selection must never run the edit command.
func edit[T comparable](
	dst *T,
	control func(*ui.Signal[T]) ui.Element,
) ui.Element {
	v := ui.NewSignal(*dst)
	return control(v).OnChange(func() { *dst = v.Peek(); Changed() })
}

func Choice(dst *string, labels []string) ui.Element {
	return edit(
		dst,
		func(v *ui.Signal[string]) ui.Element { return ui.Select(v, labels) },
	)
}

func Checkbox(dst *bool, label string) ui.Element {
	return edit(
		dst,
		func(v *ui.Signal[bool]) ui.Element { return ui.Checkbox(v, label) },
	)
}

func Toggle(dst *bool, label string) ui.Element {
	return edit(
		dst,
		func(v *ui.Signal[bool]) ui.Element { return ui.Toggle(v, label) },
	)
}

func Segmented(dst *int, labels ...string) ui.Element {
	return edit(
		dst,
		func(v *ui.Signal[int]) ui.Element { return ui.Segmented(v, labels...).Element },
	)
}

func Tabs(dst *int, labels ...string) ui.Element {
	return edit(
		dst,
		func(v *ui.Signal[int]) ui.Element { return ui.Tabs(v, labels...).Element },
	)
}

func Disclosure(dst *bool) *ui.Signal[bool] {
	v := ui.NewSignal(*dst)
	ui.Watch(v.Get, func(value, _ bool) { *dst = value })
	return v
}

func DisclosureChanged(dst *bool) *ui.Signal[bool] {
	v := ui.NewSignal(*dst)
	ui.Watch(v.Get, func(value, _ bool) {
		if value != *dst {
			*dst = value
			Changed()
		}
	})
	return v
}

func MultiSelect(dst *[]string, options []string) *ui.MultiSelectElement {
	v := ui.NewSignalFunc(slices.Clone(*dst), slices.Equal[[]string])
	el := ui.MultiSelect(v, options)
	el.OnChange(func() {
		*dst = slices.Clone(v.Peek())
		Changed()
	})
	return el
}

func StepperInt(dst *int64, lo, hi, step int64) ui.Element {
	v := ui.NewSignal(float64(*dst))
	return ui.Stepper(v, float64(lo), float64(hi), float64(step)).
		OnChange(func() {
			*dst = int64(math.Round(v.Peek()))
			Changed()
		})
}

func NumberInt(dst *int64, lo, hi, step int64) ui.Element {
	v := ui.NewSignal(float64(*dst))
	return ui.NumberInput(v, float64(lo), float64(hi), float64(step)).
		OnChange(func() {
			*dst = int64(math.Round(v.Peek()))
			Changed()
		})
}

func Slider(dst *float64, lo, hi float64) ui.Element {
	return edit(
		dst,
		func(v *ui.Signal[float64]) ui.Element { return ui.Slider(v, lo, hi) },
	)
}

// Position lets the split own the drag. Persist its latest size without
// replacing the divider while it still has the pointer.
func Position(dst *float32) *ui.Signal[float32] {
	v := ui.NewSignal(*dst)
	ui.Watch(v.Get, func(value, _ float32) { *dst = value })
	return v
}
