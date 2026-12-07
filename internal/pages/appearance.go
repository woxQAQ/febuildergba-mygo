package pages

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type appearanceOption struct {
	source mygo.ThemeSource
	label  string
}

func appearanceOptions() [3]appearanceOption {
	return [3]appearanceOption{
		{mygo.ThemeSystem, locales.AppearanceSystem()},
		{mygo.ThemeLight, locales.AppearanceLight()},
		{mygo.ThemeDark, locales.AppearanceDark()},
	}
}

func (w *Workspace) settingsControl(c *ui.Context) {
	options := appearanceOptions()
	source := mygo.Theme.Source()
	appearanceValue := options[0].label
	for _, option := range options {
		if option.source == source {
			appearanceValue = option.label
			break
		}
	}
	zoomValue := fmt.Sprintf("%d%%", w.ZoomPercent())
	isZh := i18n.Base(i18n.Locale()) == "zh"
	langValue := "English"
	if isZh {
		langValue = "中文"
	}
	components.GhostIconButton(
		c.Key("interface-settings"),
		icons.Lucide.SlidersHorizontal(),
		locales.InterfaceSettings(),
		false,
	).PopoverMenuButton(func(menu *ui.Menu) {
		menu.Submenu(locales.InterfaceZoom(), func(sub *ui.Menu) {
			for index, percent := range zoomLevels {
				if sub.Item(fmt.Sprintf("%d%%", percent)).
					Radio(index == w.zoomLevel).
					Chosen() {
					w.zoomLevel = index
				}
			}
		}).Trailing(zoomValue)
		if w.Actions.SetAppearance != nil {
			menu.Submenu(locales.InterfaceAppearance(), func(sub *ui.Menu) {
				for _, option := range options {
					if sub.Item(option.label).
						Radio(option.source == source).
						Chosen() {
						w.Actions.SetAppearance(option.source)
					}
				}
			}).Trailing(appearanceValue)
		}
		menu.Submenu(locales.InterfaceLanguage(), func(sub *ui.Menu) {
			if sub.Item("中文").Radio(isZh).Chosen() {
				mygo.App.SetLocale("zh-Hans")
			}
			if sub.Item("English").Radio(!isZh).Chosen() {
				mygo.App.SetLocale("en")
			}
		}).Trailing(langValue)
	}, ui.PopoverMenuButtonOptions{
		At:   ui.AnchorBottomEnd,
		Self: ui.AnchorTopEnd,
	})
}
