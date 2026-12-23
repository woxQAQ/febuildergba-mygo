package records

import (
	"fmt"
	"slices"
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

func (a *form) profileRelated(row records.Row) {
	ui.Column().Key("profile-related").Style(style.Gap(8)).Children(func() {
		components.SectionHeader(
			locales.RecordRelated(),
			"",
			nil,
		)
		a.relatedSupportsRow(row)
		a.relatedQuotesRow(row, true)
		a.relatedQuotesRow(row, false)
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

func (a *form) relatedSupportsRow(row records.Row) {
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
		locales.SupportRelationships(),
		summary,
		errText,
		func() {
			if a.openSupport != nil {
				a.relatedLinkButton(
					locales.SupportRelationships(),
					summary,
					func() {
						a.openSupport(row.ID)
					},
				)
			}
			if a.openSupportTalk != nil {
				a.relatedLinkButton(
					locales.SupportDialogues(),
					summary,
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

func (a *form) relatedQuotesRow(row records.Row, defeat bool) {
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

	a.relatedSummaryRow(title, summary, errText, func() {
		if a.openQuote != nil {
			a.relatedLinkButton(title, summary, func() {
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
	title, summary, errText string,
	actions func(),
) {
	ui.Row().
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Wrap(true), style.Gap(10), style.Align(style.Center), style.Padding(6, 0), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).
		Children(func() {
			ui.Text(title).
				Style(style.Width(108), style.NoShrink(true), style.FontSize(components.FontCaption), style.FontWeight(600), style.SingleLine(true))
			if errText != "" {
				ui.Text(errText).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger), style.Grow(1), style.Basis(220), style.MinWidth(0), style.SingleLine(true)).
					Tooltip(errText)
			} else {
				color := style.Palette.Text
				if summary == locales.RecordNone() {
					color = style.Palette.TextMuted
				}
				ui.Text(summary).
					Style(style.FontSize(components.FontCaption), style.TextColor(color), style.Grow(1), style.Basis(220), style.MinWidth(0), style.SingleLine(true)).
					Tooltip(summary)
			}
			if actions != nil {
				ui.Row().
					Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).
					Children(actions)
			}
		})
}

func (a *form) relatedLinkButton(
	label string,
	preview string,
	onClick func(),
) {
	btn := ui.Button("").
		Style(style.Height(26)).
		Label(locales.OpenReference(label)).
		Tooltip(locales.OpenReference(label)).
		Disabled(a.state.Busy || onClick == nil).
		OnClick(binding.Action(onClick)).
		Children(func() {
			ui.Row().
				Style(style.Gap(4), style.Align(style.Center)).
				Children(func() {
					ui.Text(label).
						Style(style.FontSize(components.FontCaption), style.SingleLine(true))
					ui.Icon(icons.Lucide.ArrowUpRight()).
						Style(style.Width(14), style.Height(14), style.NoShrink(true))
				})
		})
	if preview != "" && preview != locales.RecordNone() && !a.state.Busy && onClick != nil {
		ui.PreviewCard(btn, func(panel ui.Element) {
			panel.Style(style.MaxWidth(320))
			ui.Text(label).
				Style(style.FontSize(components.FontCaption), style.FontWeight(style.Bold))
			ui.Text(preview).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Text))
		})
	}
}
