package quotes

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/quote"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (p *Page) battleDetail(
	c *ui.Context,
	table quote.Table,
	entry *tableState,
) {
	width := components.WorkspaceWidth(c, p.state)
	// WorkspaceWidth excludes the navigation rail; columns use the editor's remaining width.
	available := min(float32(880), max(0, width-p.sidebar.Width()-40))
	stale := entry.draft == nil || !entry.draft.Current(p.state.Session.Quotes)
	disabled := stale || p.state.Busy
	ui.Scroll(c.Key(entry)).Fill().Children(func() {
		ui.Column(c).
			FillWidth().
			MaxWidth(920).
			Padding(16).
			Gap(12).
			Children(func() {
				components.PageHeader(c.Key("battle-header"), components.PageHeaderOptions{
					Title:     p.battleTitle(entry),
					HelpTitle: locales.QuoteMatchingRules(),
					Help:      p.tableHelp(table.Kind) + "\n\n" + locales.QuoteDefeatHint(),
				})
				components.InlineError(c, entry.err)
				if stale && entry.draft != nil {
					components.StaleBanner(c.Key("stale"), locales.DeployStale())
				}
				if entry.draft == nil {
					p.actions(c, entry, stale)
					return
				}
				index := entry.index()
				if index < 0 {
					ui.Text(c, locales.QuoteNoMatches()).
						TextColor(c.Theme().TextMuted)
					p.actions(c, entry, stale)
					return
				}
				row := entry.rows[index]
				ui.Column(c.Key(row.ID)).Gap(16).Children(func() {
					p.battleFields(
						c.Key("participants"),
						entry,
						disabled,
						available,
						true,
					)
					p.battleFields(
						c.Key("conditions"),
						entry,
						disabled,
						available,
						false,
					)
					p.dialogueBody(c.Key("dialog"), entry, index, disabled)
				})
				p.actions(c, entry, stale)
			})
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
	c *ui.Context,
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
		components.FieldFlow(c).AlignItems(ui.Start).Children(func() {
			for _, field := range fields {
				if field.ID == quote.Flag {
					ui.Column(c.Key(field.ID)).
						Width(116).
						MaxWidthPercent(100).
						Children(func() {
							p.field(c, entry, field, disabled, 116, true)
						})
					continue
				}
				ui.Column(c.Key(field.ID)).
					Basis(240).
					Grow(1).
					MinWidth(0).
					MaxWidth(340).
					MaxWidthPercent(100).
					Children(func() {
						p.field(c, entry, field, disabled, 240, true)
					})
			}
		})
		return
	}
	paired := len(fields) == 2 && available >= 520
	var flow ui.Element
	if !paired {
		flow = ui.Column(c).Gap(16)
	} else {
		flow = ui.Row(c).Gap(16).AlignItems(ui.Center)
	}
	flow.Children(func() {
		for position, field := range fields {
			width := available
			switch {
			case paired:
				width = (available - 48) / 2
				if position > 0 {
					ui.Icon(c, icons.Lucide.Swords()).Size(16, 16).Shrink(0)
				}
			case len(fields) == 1:
				width = min(420, available)
			}
			ui.Row(c.Key(field.ID)).
				Width(width).
				MinWidth(0).
				Shrink(0).
				MaxWidthPercent(100).
				Gap(8).
				AlignItems(ui.Center).
				Children(func() {
					fieldWidth := width
					value, _ := entry.draft.Value(index, field.ID)
					if value != 0 && value <= 255 {
						portrait := p.thumbnails.Portrait(
							thumbnailSources(p.state),
							int(value),
						)
						if portrait.Available() {
							portrait.View(c, 32, p.unitName(value))
							fieldWidth -= 40
						}
					}
					fieldWidth -= 34
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
						sideLabel := locales.QuoteAttackerSide()
						if field.ID == quote.Opponent {
							sideLabel = locales.QuoteDefenderSide()
						}
						ui.Text(c, sideLabel).
							FontSize(components.FontCaption).
							TextColor(c.Theme().TextMuted)
						p.field(
							c,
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
