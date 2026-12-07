package hexeditor

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/references"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// referenceLimit bounds each list. A payload can be named by hundreds of record
// rows; the count stays visible while the list stays readable.
const referenceLimit = 8

// referenceView caches the graph for one document revision and the report for one
// region, because building the graph walks every declared place and scanning for
// candidates walks the image.
type referenceView struct {
	revision uint64
	graph    *references.Graph
	free     []romwrite.FreeRange
	address  int
	length   int
	report   references.Report
	ready    bool
}

// refresh rebuilds what the region report needs and nothing else.
func (a *Page) refresh() {
	if a.state.Session == nil || a.raw.region == nil {
		a.refs = referenceView{}
		return
	}
	revision := a.state.Session.Document.State().Revision
	address, length := a.raw.region.Address(), len(a.raw.region.Bytes())
	if a.refs.graph == nil || a.refs.revision != revision {
		data := a.state.Session.Document.Snapshot().Data
		a.refs.graph = a.state.Session.ReferenceGraph(data)
		// The proven-unused intervals answer the same question from the other
		// side, and cost one scan, so they are refreshed with the graph.
		a.refs.free = a.state.Session.FreeRanges(data)
		a.refs.revision = revision
		a.refs.ready = false
	}
	if a.refs.ready && a.refs.address == address && a.refs.length == length {
		return
	}
	a.refs.report = a.refs.graph.Report(romwrite.Range{
		Start: address,
		End:   address + length,
	})
	a.refs.address, a.refs.length = address, length
	a.refs.ready = true
}

// jump moves the draft to a place the report names, so a reference is navigable
// rather than only reported.
func (a *Page) jump(address int) {
	a.raw.address = fmt.Sprintf("%08X", address)
	a.raw.length = fmt.Sprintf("%d", a.refs.length)
	a.readRaw()
}

// referencesSection reports the three answers separately: what the session
// declares here, what declared places name, and what only looks like it does.
func (a *Page) referencesSection(c *ui.Context) {
	if !a.refs.ready {
		return
	}
	report := a.refs.report
	t := c.Theme()
	muted := t.TextMuted
	ui.Scroll(c.Key("references")).
		Shrink(0).
		MaxHeight(160).
		Padding(8, 10).
		Gap(4).
		Background(components.StageSurface(t)).
		Border(1, t.Border).
		Radius(t.Radius).
		Children(func() {
			ui.Text(c, locales.HexDeclaredRegions()).
				FontSize(components.FontCaption).
				TextColor(muted)
			if len(report.Covered) == 0 {
				ui.Text(c, locales.HexDeclaredNone()).
					FontSize(components.FontCaption).
					TextColor(muted)
			}
			for index, node := range report.Covered {
				if index == referenceLimit {
					ui.Textf(c, "+%d", len(report.Covered)-referenceLimit).
						FontSize(components.FontCaption).
						TextColor(muted)
					break
				}
				label := fmt.Sprintf(
					"0x%08X–0x%08X  %s",
					node.Start,
					node.End-1,
					components.OwnerLabel(node.Owner),
				)
				ui.Row(c.Key(fmt.Sprintf("covered-%d", index))).Gap(8).AlignItems(ui.Center).Children(func() {
					components.LinkButton(
						c,
						label,
						true,
						a.state.Busy,
						func() {
							a.jump(node.Start)
						},
					)
				})
			}
			ui.Text(c, locales.HexUses()).
				FontSize(components.FontCaption).
				TextColor(muted)
			if len(report.Uses) == 0 {
				ui.Text(c, locales.HexUsesNone()).
					FontSize(components.FontCaption).
					TextColor(muted)
			}
			for index, use := range report.Uses {
				if index == referenceLimit {
					ui.Textf(c, "+%d", len(report.Uses)-referenceLimit).
						FontSize(components.FontCaption).
						TextColor(muted)
					break
				}
				ui.Row(c.Key(fmt.Sprintf("use-%d", index))).Gap(8).AlignItems(ui.Center).Children(func() {
					components.LinkButton(
						c,
						useLabel(use),
						true,
						a.state.Busy,
						func() {
							a.jump(use.Address)
						},
					)
				})
			}
			ui.Text(c, locales.HexCandidates()).
				FontSize(components.FontCaption).
				TextColor(muted)
			if len(report.Candidates) == 0 {
				ui.Text(c, locales.HexCandidatesNone()).
					FontSize(components.FontCaption).
					TextColor(muted)
			} else {
				// A candidate is not navigable: the word may be data that happens to
				// resolve here, so the list only says the bytes are not provably unused.
				ui.Textf(
					c,
					"%d · %s",
					len(report.Candidates),
					offsets(report.Candidates),
				).Font("monospace").FontSize(components.FontCaption)
			}
			a.reuseNote(c)
		})
}

// reuseNote names the proven interval the read bytes belong to. Silence means the
// session cannot prove anything here, which is not the same as claiming the bytes
// are in use, so nothing is said.
func (a *Page) reuseNote(c *ui.Context) {
	region := romwrite.Range{
		Start: a.refs.address,
		End:   a.refs.address + a.refs.length,
	}
	for _, free := range a.refs.free {
		if free.Start <= region.Start && region.End <= free.End {
			ui.Textf(
				c,
				"%s 0x%08X–0x%08X · %s",
				locales.HexReusable(),
				free.Start,
				free.End-1,
				free.Source,
			).TextColor(c.Theme().TextMuted)
			return
		}
	}
}

// useLabel spells where a reference sits and what holds it.
func useLabel(use references.Use) string {
	site := fmt.Sprintf("0x%08X", use.Address)
	if owner := components.OwnerLabel(use.Owner); owner != "" {
		site += " → " + owner
	}
	if host := components.OwnerLabel(use.Host); host != "" {
		site += " · " + host
	}
	if use.Field != "" {
		site += " · " + use.Field
	}
	return site
}

// offsets lists the first few candidate sites, since the page shows the count
// separately.
func offsets(candidates []int) string {
	shown := candidates
	if len(shown) > referenceLimit/2 {
		shown = shown[:referenceLimit/2]
	}
	var text strings.Builder
	for index, at := range shown {
		if index > 0 {
			text.WriteString(", ")
		}
		fmt.Fprintf(&text, "0x%08X", at)
	}
	if len(candidates) > len(shown) {
		text.WriteString(", …")
	}
	return text.String()
}
