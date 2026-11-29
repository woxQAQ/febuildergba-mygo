package hexeditor

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/references"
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
	revision        uint64
	graph           *references.Graph
	free            []romwrite.FreeRange
	address, length int
	report          references.Report
	ready           bool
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

// ownerLabel names a resource without interpreting it: the catalog already holds
// one label per claimed resource, and the ID distinguishes the row.
func ownerLabel(owner romwrite.Owner) string {
	if owner.Resource == "" {
		return ""
	}
	name := locales.Label(owner.Resource)
	if owner.ID >= 0 {
		return fmt.Sprintf("%s %d", name, owner.ID)
	}
	return name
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
	muted := c.Theme().TextMuted
	ui.Column(c.Key("references")).Gap(4).Children(func() {
		ui.Text(c, locales.HexDeclaredRegions()).TextColor(muted)
		if len(report.Covered) == 0 {
			ui.Text(c, locales.HexDeclaredNone()).TextColor(muted)
		}
		for index, node := range report.Covered {
			if index == referenceLimit {
				ui.Textf(c, "+%d", len(report.Covered)-referenceLimit).
					TextColor(muted)
				break
			}
			label := fmt.Sprintf(
				"0x%08X–0x%08X  %s",
				node.Start,
				node.End-1,
				ownerLabel(node.Owner),
			)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).
					Font("monospace").
					OnClick(func() { a.jump(node.Start) })
			})
		}
		ui.Text(c, locales.HexUses()).TextColor(muted)
		if len(report.Uses) == 0 {
			ui.Text(c, locales.HexUsesNone()).TextColor(muted)
		}
		for index, use := range report.Uses {
			if index == referenceLimit {
				ui.Textf(c, "+%d", len(report.Uses)-referenceLimit).
					TextColor(muted)
				break
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, useLabel(use)).Font("monospace").
					OnClick(func() { a.jump(use.Address) })
			})
		}
		ui.Text(c, locales.HexCandidates()).TextColor(muted)
		if len(report.Candidates) == 0 {
			ui.Text(c, locales.HexCandidatesNone()).TextColor(muted)
			return
		}
		// A candidate is not navigable: the word may be data that happens to
		// resolve here, so the list only says the bytes are not provably unused.
		ui.Textf(
			c,
			"%d · %s",
			len(report.Candidates),
			offsets(report.Candidates),
		).Font("monospace")
	})
	a.reuseNote(c)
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
	site := fmt.Sprintf("0x%08X → %s", use.Address, ownerLabel(use.Owner))
	if host := ownerLabel(use.Host); host != "" {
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
