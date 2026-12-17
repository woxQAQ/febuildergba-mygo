package quotes

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/quote"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (p *Page) refreshTables() {
	p.tables = p.state.Session.Quotes.Tables()
}

func (p *Page) selectIndex(entry *tableState, index int) {
	entry.filtered = nil
	p.filter(entry)
	for i, physical := range entry.filtered {
		if physical == index {
			entry.selected = i
			break
		}
	}
	entry.list = binding.Cursor{}
	entry.list.ScrollTo(entry.selected, style.Center)
}

func (p *Page) conditions(entry *tableState, index int) string {
	var parts []string
	if chapter, err := entry.draft.Value(index, quote.Chapter); err == nil {
		name := p.name(records.Chapters, chapter)
		if chapter == p.state.Session.Quotes.AnyChapter() {
			name = locales.QuoteAnyChapter()
		} else if triangle, ok := p.state.Session.Quotes.TriangleChapter(entry.draft.Kind()); ok && chapter == triangle {
			name = locales.QuoteTriangle()
		}
		if name == "" {
			name = fmt.Sprintf("%s %02X", locales.Label(quote.Chapter), chapter)
		}
		parts = append(parts, name)
	}
	if route, err := entry.draft.Value(index, quote.Route); err == nil {
		labels := map[uint32]string{
			0:   locales.QuoteRouteCommon(),
			1:   locales.QuoteRouteEirika(),
			2:   locales.QuoteRouteEphraim(),
			255: locales.QuoteAnyRoute(),
		}
		if label := labels[route]; label != "" {
			parts = append(parts, label)
		}
	}
	return strings.Join(parts, " · ")
}

func (p *Page) listRow(entry *tableState, index int) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		ui.Row().
			Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).
			Children(func() {
				unit, _ := entry.draft.Value(index, quote.Unit)
				if condition, err := entry.draft.BattleCondition(
					index,
				); err == nil {
					switch condition.Participants {
					case quote.Attacker:
						p.person(unit)
						ui.Text(locales.QuoteAttackerOnly()).
							Style(style.FontSize(components.FontCaption))
						return
					case quote.Defender:
						other, _ := entry.draft.Value(index, quote.Opponent)
						p.person(other)
						ui.Text(locales.QuoteDefenderOnly()).
							Style(style.FontSize(components.FontCaption))
						return
					case quote.Neither:
						ui.Text(locales.QuoteInactive())
						return
					}
				}
				p.person(unit)
				if other, err := entry.draft.Value(
					index,
					quote.Opponent,
				); err == nil {
					ui.Icon(icons.Lucide.Swords()).
						Style(style.Width(14), style.Height(14), style.NoShrink(true))
					p.person(other)
				}
			})
		ui.Text(p.conditions(entry, index)).
			Style(style.FontSize(components.FontAnnotation), style.SingleLine(true))
	})
}

func (p *Page) person(id uint32) {
	name := p.unitName(id)
	ui.Row().
		Style(style.Gap(4), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Align(style.Center)).
		Children(func() {
			if id != 0 && id <= 255 {
				portrait := p.thumbnails.Portrait(
					thumbnailSources(p.state),
					int(id),
				)
				portrait.Inline(24, name)
			}
			ui.Text(name).
				Style(style.SingleLine(true), style.Grow(1), style.MinWidth(0)).
				Tooltip(name)
		})
}
