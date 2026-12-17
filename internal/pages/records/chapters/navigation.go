package chapters

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type chapterMode int

const (
	configurationMode chapterMode = iota
	mapMode
	mapChangesMode
	deploymentMode
	triggerMode
	talkMode
	locationMode
	graphicsMode
	paletteMode
)

type chapterNavigation struct {
	selected int
	previous int
	width    float32
	locale   string
}

func (v *Page) mode() chapterMode {
	return chapterMode(v.navigation.selected)
}

// Mode returns the currently selected chapter sub-view index.
func (v *Page) Mode() int {
	return v.navigation.selected
}

// ModeLabel returns the localized title of the active chapter sub-view.
func (v *Page) ModeLabel() string {
	labels := chapterModeLabels()
	if v.navigation.selected >= 0 && v.navigation.selected < len(labels) {
		return labels[v.navigation.selected]
	}
	return labels[0]
}

// SetMode switches to a chapter sub-view by index.
func (v *Page) SetMode(mode int) {
	if mode < 0 || mode >= len(chapterModeLabels()) {
		mode = 0
	}
	v.selectMode(chapterMode(mode))
}

func chapterModeLabels() []string {
	return []string{
		locales.DeployConfiguration(),
		locales.MapEditor(),
		locales.MapChangesEditor(),
		locales.Deployments(),
		locales.ChapterTriggers(),
		locales.TalkEvents(),
		locales.LocationEvents(),
		locales.MapGraphicsEditor(),
		locales.MapPaletteEditor(),
	}
}

func (v *Page) selectMode(mode chapterMode) {
	if v.mode() != mode {
		v.resourceEpoch++
	}
	v.navigation.selected = int(mode)
}

func (v *Page) tabs(width float32) {
	c := ui.Current()
	labels := chapterModeLabels()
	navigation := &v.navigation
	follow := navigation.previous != navigation.selected ||
		navigation.width != width ||
		navigation.locale != c.Locale()
	binding.ScrollView("chapter-navigation").
		Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(width), style.MaxWidth(style.Percent(
			100))).
		Scrollbars(false).
		Children(func() {
			choice := ui.NewSignal(navigation.selected)
			tabs := ui.TabsBase(choice)

			items := make([]ui.Element, len(labels))
			tabs.List.Key("chapter-mode").
				Label(locales.Chapters()).
				Style(style.Gap(ui.Untrack(c.Theme).Space(1))).
				OnChange(func() {
					v.selectMode(chapterMode(choice.Peek()))
					binding.Changed()
				}).
				Children(func() {
					for index, label := range labels {
						tab := tabs.Tab().
							Style(style.Padding(ui.Untrack(c.Theme).Space(2), ui.Untrack(c.Theme).Space(3))).
							Label(label).
							Style(style.BorderWidth(0, 0, 2, 0), style.BorderColor(style.Transparent), style.TextColor(style.Palette.TextMuted), style.Hover(style.TextColor(style.Palette.Text)), style.Pressed(style.TextColor(style.Palette.Text)))
						if index == navigation.selected {
							tab.Style(
								style.FontWeight(style.Bold),
								style.TextColor(style.Palette.Text),
								style.BorderColor(style.Palette.Accent),
							)
						}
						items[index] = tab
						tab.Children(func() {
							ui.Text(label).Style(style.SingleLine(true))
						})
					}
				})
			if follow || navigation.previous != navigation.selected {
				items[navigation.selected].ScrollIntoView(
					ui.ScrollIntoViewOptions{},
				)
			}
		})
	navigation.previous, navigation.width, navigation.locale = navigation.selected, width, c.Locale()
}
