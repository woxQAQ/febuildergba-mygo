package pages

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (w *Workspace) appearanceControl(c *ui.Context) {
	if w.Actions.SetAppearance == nil {
		return
	}
	options := [...]struct {
		source mygo.ThemeSource
		label  string
	}{
		{mygo.ThemeSystem, locales.AppearanceSystem()},
		{mygo.ThemeLight, locales.AppearanceLight()},
		{mygo.ThemeDark, locales.AppearanceDark()},
	}
	source := mygo.Theme.Source()
	value := options[0].label
	for _, option := range options {
		if option.source == source {
			value = option.label
			break
		}
	}
	label := locales.InterfaceAppearance()
	icon := icons.Lucide.SunMoon()
	width, _ := c.Size()
	var button ui.Element
	if width < 1040 {
		button = components.ActionButton(
			c.Key("interface-appearance"),
			icon,
			label,
		)
	} else {
		button = ui.Button(c.Key("interface-appearance"), "").
			Label(label).
			Tooltip(label).
			Children(func() {
				components.ActionLabel(c, icon, label)
			})
	}
	button.Value(value).PopoverMenuButton(func(menu *ui.Menu) {
		for _, option := range options {
			if menu.Item(option.label).Radio(option.source == source).Chosen() {
				w.Actions.SetAppearance(option.source)
			}
		}
	})
}
