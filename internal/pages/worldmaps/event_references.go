package worldmaps

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (p *Page) SetScriptOpener(open func(int, int)) {
	p.openScript = open
}

func (p *Page) eventChapters(entry event.WorldMapEvent) string {
	var names []string
	table := p.state.Session.Records.Table(records.Chapters)
	for _, id := range entry.Chapters {
		var caption strings.Builder
		fmt.Fprintf(&caption, "%02X", id)
		if table != nil && table.Err == nil {
			for _, row := range table.Rows {
				if row.ID == id {
					if row.Name != "" {
						caption.WriteString(" · " + row.Name)
					}
					break
				}
			}
		}
		names = append(names, caption.String())
	}
	return strings.Join(names, " / ")
}

func worldMapEventCaption(entry event.ScriptEntry) string {
	caption := locales.Label(entry.Source)
	if entry.WorldMap && entry.EventID >= 0 {
		caption += fmt.Sprintf(" %02X", entry.EventID)
	}
	return caption
}

func (p *Page) relatedEvents(
	target event.ScriptTarget,
	id int,
	open *bool,
) {
	if !p.state.Session.Events.WorldMapEventsAvailable() {
		return
	}
	ui.Collapsible(locales.Label("worldmap_related_events"), binding.Disclosure(open), func() {
		rows, complete, err := p.state.Session.Events.WorldMapUses(target, id)
		if err != nil {
			components.InlineError(err)
			return
		}
		if !complete {
			ui.Text(locales.Label("worldmap_event_partial")).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		}
		if len(rows) == 0 {
			ui.Text(locales.Label("worldmap_no_event_references")).
				Style(style.TextColor(style.Palette.TextMuted))
			return
		}
		binding.ScrollView("event-references").
			Style(style.MaxHeight(240), style.Gap(8)).
			Children(func() {
				for _, item := range rows {
					entry := item.Entry
					key := struct {
						pointer int
						source  string
					}{entry.Pointer, entry.Source}
					ui.Row().Key(key).
						Style(style.Gap(8), style.Align(style.Center)).
						Children(func() {
							ui.Column().
								Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).
								Children(func() {
									if chapters := p.eventChapters(
										item,
									); chapters != "" {
										ui.Text(chapters).
											Style(style.SingleLine(true)).
											Tooltip(chapters)
									}
									ui.Text(worldMapEventCaption(entry)).
										Style(style.SingleLine(true), style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted)).
										Tooltip(worldMapEventCaption(entry))
								})
							components.ReferenceLink(
								locales.Label(
									"worldmap_open_event",
								)+" / "+worldMapEventCaption(
									entry,
								),
								p.state.Busy || p.openScript == nil,
								func() {
									p.openScript(
										event.WorldMapScripts,
										entry.Pointer,
									)
								},
							)
						})
				}
			})
	}).
		Key("related-events").
		Disabled(p.state.Busy)
}
