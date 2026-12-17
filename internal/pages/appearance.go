package pages

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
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

func (w *Workspace) settingsControl() {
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
		icons.Lucide.SlidersHorizontal(),
		locales.InterfaceSettings(),
		false,
	).PopoverMenuButton(func(menu *ui.Menu) {
		menu.Submenu(locales.InterfaceZoom(), func(sub *ui.Menu) {
			for index, percent := range zoomLevels {
				sub.Item(fmt.Sprintf("%d%%", percent)).
					Radio(index == w.zoomLevel).
					OnClick(binding.Action(func() {
						w.zoomLevel = index
					}))
			}
		}).Trailing(zoomValue)
		if w.Actions.SetAppearance != nil {
			menu.Submenu(locales.InterfaceAppearance(), func(sub *ui.Menu) {
				for _, option := range options {
					sub.Item(option.label).
						Radio(option.source == source).
						OnClick(binding.Action(func() {
							w.Actions.SetAppearance(option.source)
						}))
				}
			}).Trailing(appearanceValue)
		}
		menu.Submenu(locales.InterfaceLanguage(), func(sub *ui.Menu) {
			sub.Item("中文").Radio(isZh).OnClick(binding.Action(func() {
				mygo.App.SetLocale("zh-Hans")
			}))
			sub.Item("English").Radio(!isZh).OnClick(binding.Action(func() {
				mygo.App.SetLocale("en")
			}))
		}).Trailing(langValue)
	}, ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{
			Side:   ui.SideBottom,
			Align:  style.End,
			Offset: 4,
		},
	})
}
