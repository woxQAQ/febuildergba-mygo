package quotes

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/quote"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (p *Page) battleDetail(
	table quote.Table,
	entry *tableState,
) {
	available := components.ContentWidth(p.state, p.sidebar.Width(), 32)
	stale := entry.draft == nil || !entry.draft.Current(p.state.Session.Quotes)
	disabled := stale || p.state.Busy
	binding.ScrollView(entry).
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12)).
		Children(func() {
			components.PageHeader(components.PageHeaderOptions{
				Title:     p.battleTitle(entry),
				HelpTitle: locales.QuoteMatchingRules(),
				Help:      p.tableHelp(table.Kind),
			})
			components.InlineError(entry.err)
			if stale && entry.draft != nil {
				components.StaleBanner(locales.DeployStale())
			}
			if entry.draft == nil {
				p.actions(entry, stale)
				return
			}
			index := entry.index()
			if index < 0 {
				ui.Text(locales.QuoteNoMatches()).
					Style(style.TextColor(style.Palette.TextMuted))
				p.actions(entry, stale)
				return
			}
			row := entry.rows[index]
			ui.Column().Key(row.ID).Style(style.Gap(16)).Children(func() {
				p.battleFields(
					entry,
					disabled,
					available,
					true,
				)
				p.battleFields(
					entry,
					disabled,
					available,
					false,
				)
				p.dialogueBody(entry, index, disabled)
			})
			p.actions(entry, stale)
		})
}

func (p *Page) battleTitle(entry *tableState) string {
	if entry.draft != nil && entry.index() >= 0 {
		if condition, err := entry.draft.BattleCondition(
			entry.index(),
		); err == nil {
			switch condition.Participants {
			case quote.Pair:
				return locales.QuotePairs()
			case quote.Attacker:
				return locales.QuoteAttackerOnly()
			case quote.Defender:
				return locales.QuoteDefenderOnly()
			case quote.Neither:
				return locales.QuoteInactive()
			}
		}
	}
	switch p.tables[p.category].Kind {
	case quote.Battle:
		return locales.QuotePairs()
	case quote.General:
		return locales.QuoteSingles()
	case quote.Triangle:
		return locales.QuoteTriangle()
	default:
		return p.tableLabel(p.tables[p.category].Kind)
	}
}

func (p *Page) battleFields(
	entry *tableState,
	disabled bool,
	available float32,
	participants bool,
) {
	index := entry.index()
	var fields []quote.Field
	for _, field := range entry.draft.Fields() {
		person := field.ID == quote.Unit || field.ID == quote.Opponent
		if person != participants || field.ID == quote.Text ||
			field.ID == quote.Script ||
			field.ID == quote.FinalText {
			continue
		}
		fields = append(fields, field)
	}
	if !participants {
		components.FieldFlow().Style(style.Align(style.Start)).Children(func() {
			for _, field := range fields {
				if field.ID == quote.Flag {
					ui.Column().Key(field.ID).
						Style(style.Width(116), style.MaxWidth(style.Percent(
							100))).
						Children(func() {
							p.field(entry, field, disabled, 116, true)
						})
					continue
				}
				ui.Column().Key(field.ID).
					Style(style.Basis(240), style.Grow(1), style.MinWidth(0), style.MaxWidth(style.Percent(
						100))).
					Children(func() {
						p.field(entry, field, disabled, 240, true)
					})
			}
		})
		return
	}
	paired := len(fields) == 2 && available >= 520
	var flow ui.Element
	if !paired {
		flow = ui.Column().Style(style.Gap(16))
	} else {
		flow = ui.Row().Style(style.Gap(16), style.Align(style.Center))
	}
	flow.Children(func() {
		for position, field := range fields {
			width := available
			switch {
			case paired:
				width = (available - 48) / 2
				if position > 0 {
					ui.Icon(icons.Lucide.Swords()).
						Style(style.Width(16), style.Height(16), style.NoShrink(true))
				}
			case len(fields) == 1:
				width = min(420, available)
			}
			ui.Row().Key(field.ID).
				Style(style.Width(width), style.MinWidth(0), style.NoShrink(true), style.MaxWidth(style.Percent(
					100)), style.Gap(8), style.Align(style.Center)).
				Children(func() {
					fieldWidth := width
					value, _ := entry.draft.Value(index, field.ID)
					if value != 0 && value <= 255 {
						portrait := p.thumbnails.Portrait(
							thumbnailSources(p.state),
							int(value),
						)
						if portrait.Available() {
							portrait.View(32, p.unitName(value))
							fieldWidth -= 40
						}
					}
					fieldWidth -= 34
					ui.Column().
						Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(4)).
						Children(func() {
							sideLabel := locales.QuoteAttackerSide()
							if field.ID == quote.Opponent {
								sideLabel = locales.QuoteDefenderSide()
							}
							ui.Text(sideLabel).
								Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
							p.field(
								entry,
								field,
								disabled,
								max(100, fieldWidth),
								false,
							)
						})
				})
		}
	})
}
