package records

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/quote"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (a *form) profileRelated(c *ui.Context, row records.Row) {
	ui.Column(c.Key("profile-related")).Gap(8).Children(func() {
		components.SectionHeader(
			c.Key("related-header"),
			locales.RecordRelated(),
			"",
			nil,
		)
		a.relatedSupportsRow(c, row)
		a.relatedQuotesRow(c, row, true)
		a.relatedQuotesRow(c, row, false)
	})
}

func (a *form) unitCaption(id int) string {
	if table := a.state.Session.Records.Table(
		records.Units,
	); table != nil &&
		table.Err == nil {
		for _, row := range table.Rows {
			if row.ID == id && strings.TrimSpace(row.Name) != "" {
				return row.Name
			}
		}
	}
	return fmt.Sprintf("%02X", id)
}

func (a *form) relatedSupportsRow(c *ui.Context, row records.Row) {
	editor := a.state.Session.Supports
	summary := locales.RecordNone()
	var errText string
	if recs, err := editor.Records(); err != nil {
		errText = components.ErrorText(err)
	} else {
		for _, r := range recs {
			if r.ID != row.ID {
				continue
			}
			if r.Err != nil {
				errText = components.ErrorText(r.Err)
				break
			}
			rels := editor.Relationships(r)
			if len(rels) == 0 {
				summary = fmt.Sprintf("0 / %d", editor.Capacity())
				break
			}
			names := make([]string, 0, min(len(rels), 5))
			for i, rel := range rels {
				if i >= 5 {
					break
				}
				names = append(names, a.unitCaption(int(rel.Unit)))
			}
			tail := strings.Join(names, ", ")
			if len(rels) > 5 {
				tail += "…"
			}
			summary = fmt.Sprintf(
				"%d / %d · %s",
				len(rels),
				editor.Capacity(),
				tail,
			)
			break
		}
	}
	a.relatedSummaryRow(
		c.Key("related-supports"),
		locales.SupportRelationships(),
		summary,
		errText,
		func() {
			if a.openSupport != nil {
				a.relatedLinkButton(
					c.Key("open-support"),
					locales.SupportRelationships(),
					func() {
						a.openSupport(row.ID)
					},
				)
			}
			if a.openSupportTalk != nil {
				a.relatedLinkButton(
					c.Key("open-support-talk"),
					locales.SupportDialogues(),
					func() {
						a.openSupportTalk(row.ID, 0)
					},
				)
			}
		},
	)
}

func isDefeatQuoteKind(kind quote.Kind) bool {
	return kind == quote.Death || kind == quote.DeathLyn ||
		kind == quote.DeathOther
}

func (a *form) relatedQuotesRow(c *ui.Context, row records.Row, defeat bool) {
	tables := a.state.Session.Quotes.Tables()
	count := 0
	var firstKind quote.Kind
	var errText string
	var opponents []string
	var firstPreview string

	for _, table := range tables {
		if isDefeatQuoteKind(table.Kind) != defeat {
			continue
		}
		if firstKind == "" {
			firstKind = table.Kind
		}
		if table.Err != nil {
			if errText == "" {
				errText = components.ErrorText(table.Err)
			}
			continue
		}
		for i := range table.Entries {
			unit, hasUnit := table.Value(i, quote.Unit)
			opponent, hasOpp := table.Value(i, quote.Opponent)
			matched := hasUnit && int(unit) == row.ID
			if !defeat && hasOpp && int(opponent) == row.ID {
				matched = true
			}
			if !matched {
				continue
			}
			if count == 0 {
				firstKind = table.Kind
				if defeat {
					firstPreview = a.defeatQuoteSnippet(table, i)
				}
			}
			count++
			if !defeat {
				other := uint32(0)
				if hasUnit && int(unit) == row.ID && hasOpp {
					other = opponent
				} else if hasOpp && int(opponent) == row.ID && hasUnit {
					other = unit
				}
				if other != 0 && other <= 255 {
					name := a.unitCaption(int(other))
					if !slices.Contains(opponents, name) {
						opponents = append(opponents, name)
					}
				}
			}
		}
	}

	if firstKind == "" {
		if defeat {
			firstKind = quote.Death
		} else {
			firstKind = quote.Battle
		}
	}

	title := locales.QuoteEditor()
	if defeat {
		title = locales.Label(string(quote.Death))
	}

	summary := locales.RecordNone()
	if count > 0 {
		if defeat {
			if firstPreview != "" {
				summary = fmt.Sprintf(
					"%s · %s",
					locales.RecordSummary(count),
					firstPreview,
				)
			} else {
				summary = locales.RecordSummary(count)
			}
		} else {
			if len(opponents) > 0 {
				shown := opponents
				suffix := ""
				if len(shown) > 5 {
					shown = shown[:5]
					suffix = "…"
				}
				summary = fmt.Sprintf(
					"%s · %s%s",
					locales.RecordSummary(count),
					strings.Join(shown, ", "),
					suffix,
				)
			} else {
				summary = locales.RecordSummary(count)
			}
		}
	}

	key := "related-battle"
	if defeat {
		key = "related-defeat"
	}
	a.relatedSummaryRow(c.Key(key), title, summary, errText, func() {
		if a.openQuote != nil {
			a.relatedLinkButton(c.Key("open-quote"), title, func() {
				a.openQuote(firstKind, row.ID)
			})
		}
	})
}

func (a *form) defeatQuoteSnippet(table quote.Table, index int) string {
	textID, hasText := table.Value(index, quote.Text)
	script, hasScript := table.Value(index, quote.Script)
	if hasText && textID > 0 && textID <= 65535 {
		if val, err := a.state.Session.Texts.Value(uint16(textID)); err == nil {
			snippet := strings.Join(strings.Fields(val.Plain), " ")
			if runes := []rune(snippet); len(runes) > 48 {
				return string(runes[:48]) + "…"
			}
			if snippet != "" {
				return snippet
			}
		}
		return fmt.Sprintf("0x%04X", textID)
	}
	if hasScript && script != 0 {
		return locales.QuoteUsingScript()
	}
	if a.state.Session.Quotes.SilentDeath() {
		return locales.DefeatSilent()
	}
	return ""
}

func (a *form) relatedSummaryRow(
	c *ui.Context,
	title, summary, errText string,
	actions func(),
) {
	t := c.Theme()
	ui.Row(c).
		WidthPercent(100).
		MinWidth(0).
		Wrap().
		Gap(10).
		AlignItems(ui.Center).
		Padding(6, 0).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		Children(func() {
			ui.Text(c, title).
				Width(108).
				Shrink(0).
				FontSize(components.FontCaption).
				FontWeight(600).
				SingleLine()
			if errText != "" {
				ui.Text(c, errText).
					FontSize(components.FontCaption).
					TextColor(t.Danger).
					Grow(1).
					Basis(220).
					MinWidth(0).
					SingleLine().
					Tooltip(errText)
			} else {
				color := t.Text
				if summary == locales.RecordNone() {
					color = t.TextMuted
				}
				ui.Text(c, summary).
					FontSize(components.FontCaption).
					TextColor(color).
					Grow(1).
					Basis(220).
					MinWidth(0).
					SingleLine().
					Tooltip(summary)
			}
			if actions != nil {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(actions)
			}
		})
}

func (a *form) relatedLinkButton(
	c *ui.Context,
	label string,
	onClick func(),
) {
	ui.Button(c, "").
		Height(26).
		Label(locales.OpenReference(label)).
		Tooltip(locales.OpenReference(label)).
		Disabled(a.state.Busy || onClick == nil).
		OnClick(onClick).
		Children(func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).
					FontSize(components.FontCaption).
					SingleLine()
				ui.Icon(c, icons.Lucide.ArrowUpRight()).
					Size(14, 14).
					Shrink(0)
			})
		})
}
