// Package diagnostic owns the scan window: it asks the session for a report and
// shows the findings, without interpreting them itself.
package diagnostic

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/diagnostic"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// findingRow is one line of the list, bound to the report so a rescan replaces it
// rather than accumulating.
type findingRow struct {
	finding diagnostic.Finding
}

// group is one resource the scan reported against, with how much it reported.
// Reading a few hundred notes needs an order, and a resource is the order an
// operator works in.
type group struct {
	resource string
	count    int
}

// Page is the scan window. The report is a snapshot: it never changes under the
// list, and a rescan replaces it whole.
type Page struct {
	state *editor.State
	// OpenHex shows a finding's bytes in the byte window.
	OpenHex func(address, length int)
	// OpenOwner reveals the resource a finding belongs to in the page that edits it. It
	// reports false when this build has no page for that resource.
	OpenOwner func(owner romwrite.Owner) bool
	onlyErr   bool
	scanned   bool
	err       error
	report    diagnostic.Report
	// groups counts the report per resource; active is the selected entry, zero
	// meaning every resource.
	groups    []group
	active    int
	navPicked int
	navList   ui.ListState
	sidebar   components.Sidebar
	rows      []findingRow
	list      ui.ListState
	selected  int
	split     float32
}

// New binds the window to the session it scans.
func New(state *editor.State) *Page {
	return &Page{
		state: state,
		split: 66,
	}
}

// Scan asks the session for a fresh report of the current document.
func (p *Page) Scan() {
	if p.state.Session == nil || p.state.Busy {
		return
	}
	p.err = nil
	data := p.state.Session.Document.Snapshot().Data
	p.report = p.state.Session.Diagnose(data)
	p.scanned = true
	p.regroup()
	p.filter()
}

// Reload scans again once the session is available, so opening the window on an
// already open document shows the current answer.
func (p *Page) Reload() {
	p.scanned = false
	p.Scan()
}

// regroup counts the report per resource, busiest first, respecting the active
// severity filter so sidebar counts match the table shown beside them.
func (p *Page) regroup() {
	severity := diagnostic.Note
	if p.onlyErr {
		severity = diagnostic.Error
	}
	counts := make(map[string]int)
	for _, finding := range p.report.Severe(severity) {
		counts[finding.Owner.Resource]++
	}
	p.groups = p.groups[:0]
	for resource, count := range counts {
		p.groups = append(p.groups, group{
			resource: resource,
			count:    count,
		})
	}
	slices.SortFunc(p.groups, func(a, b group) int {
		if a.count != b.count {
			return b.count - a.count
		}
		return strings.Compare(a.resource, b.resource)
	})
	if p.active < 0 || p.active > len(p.groups) {
		p.active = 0
	}
}

// filter rebuilds the visible rows from the severity and resource choices. The
// first list entry is every resource, so a scan can still be read as a whole.
func (p *Page) filter() {
	severity := diagnostic.Note
	if p.onlyErr {
		severity = diagnostic.Error
	}
	resource := ""
	if p.active > 0 && p.active <= len(p.groups) {
		resource = p.groups[p.active-1].resource
	}
	findings := p.report.Severe(severity)
	p.rows = p.rows[:0]
	for _, finding := range findings {
		if resource != "" && finding.Owner.Resource != resource {
			continue
		}
		p.rows = append(p.rows, findingRow{
			finding: finding,
		})
	}
	if p.selected < 0 || p.selected >= len(p.rows) {
		p.selected = 0
	}
}

// codeLabel names a finding's code. Every code the domain can produce has a
// label; an unknown one shows the code rather than an empty line.
func codeLabel(finding diagnostic.Finding) string {
	switch finding.Code {
	case diagnostic.UnreadableTable:
		return locales.DiagnosticUnreadableTable()
	case diagnostic.UnsetRoot:
		return locales.DiagnosticUnsetRoot()
	case diagnostic.NotAPointer:
		return locales.DiagnosticNotAPointer()
	case diagnostic.UnknownTarget:
		return locales.DiagnosticUnknownTarget()
	case diagnostic.SiteOutsideImage:
		return locales.DiagnosticSiteOutsideImage()
	case diagnostic.ImagePayload:
		return locales.DiagnosticImagePayload()
	case diagnostic.ScriptPointer:
		return locales.DiagnosticScriptPointer()
	case diagnostic.TextOutOfRange:
		return locales.DiagnosticTextOutOfRange(
			strconv.FormatInt(finding.Value, 10),
			strconv.FormatInt(finding.Limit, 10),
		)
	}
	return string(finding.Code)
}

// severityLabel spells the severity the list shows.
func severityLabel(finding diagnostic.Finding) string {
	switch finding.Severity {
	case diagnostic.Error:
		return locales.DiagnosticSeverityError()
	case diagnostic.Warning:
		return locales.DiagnosticSeverityWarning()
	}
	return locales.DiagnosticSeverityNote()
}

// View draws the scan result.
func (p *Page) View(c *ui.Context) {
	components.ApplyTheme(c)
	if !p.scanned {
		p.Scan()
	}
	t := c.Theme()
	ui.Column(c.Key("diagnostic")).Fill().Children(func() {
		ui.Row(c.Key("tools")).
			Wrap().
			Gap(10).
			Padding(8, 12).
			AlignItems(ui.Center).
			Background(components.ChromeSurface(t)).
			BorderWidth(0, 0, 1, 0).
			BorderColor(t.Border).
			Children(func() {
				ui.Button(c, locales.DiagnosticRescan()).
					Disabled(p.state.Busy).
					OnClick(p.Scan)
				ui.Checkbox(c.Key("only-errors"), &p.onlyErr, locales.DiagnosticOnlyErrors()).
					OnChange(func() {
						p.active = 0
						p.regroup()
						p.filter()
					})
				ui.Text(c, p.summary()).
					FontSize(components.FontCaption).
					FontFeatures("tnum").
					TextColor(t.TextMuted)
			})
		if p.err != nil {
			ui.Text(c, components.ErrorText(p.err)).
				Padding(10, 12).
				TextColor(t.Danger)
			return
		}
		p.sidebar.Render(
			c,
			p.state,
			components.SidebarCompact,
			func() {
				p.resourceList(c)
			},
			func() {
				p.findings(c)
			},
		)
	})
}

// resourceList shows what the scan found, per resource, so a few hundred notes
// can be read one resource at a time.
func (p *Page) resourceList(c *ui.Context) {
	ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
		severity := diagnostic.Note
		if p.onlyErr {
			severity = diagnostic.Error
		}
		totalVisible := len(p.report.Severe(severity))
		labels := make([]string, 1, len(p.groups)+1)
		labels[0] = fmt.Sprintf(
			"%s (%d)",
			locales.DiagnosticAllResources(),
			totalVisible,
		)
		for _, entry := range p.groups {
			labels = append(labels, fmt.Sprintf(
				"%s (%d)",
				components.OwnerLabel(
					romwrite.Owner{
						Resource: entry.resource,
						ID:       -1,
					},
				),
				entry.count,
			))
		}
		p.navPicked = p.active
		if p.navPicked >= len(labels) {
			p.navPicked = 0
		}
		p.navList.Selected = &p.navPicked
		p.navList.Key = func(index int) any {
			return index
		}
		ui.Table(c, &p.navList, []ui.TableColumn{
			{
				ID:    "resource",
				Title: locales.DiagnosticResources(),
			},
		}, len(labels), func(row, _ int) {
			components.TableCell(c, labels[row])
		}).
			Grow(1).
			MinHeight(0).
			OnChange(func() {
				p.active = p.navPicked
				p.selected = 0
				p.list = ui.ListState{}
				p.filter()
			})
	})
}

// findings draws the filtered rows of the scan.
func (p *Page) findings(c *ui.Context) {
	if len(p.rows) == 0 {
		components.EmptyPane(c, locales.DiagnosticNone())
		return
	}
	if p.split <= 0 {
		p.split = 66
	}
	ui.SplitVerticalPercent(c.Key("diagnostic-panes"), &p.split, func() {
		ui.Column(c).Fill().MinHeight(0).Padding(12, 12, 6, 12).Children(func() {
			p.list.Selected = &p.selected
			p.list.Key = func(index int) any {
				return index
			}
			ui.Table(c, &p.list, []ui.TableColumn{
				{
					ID:    "severity",
					Title: locales.DiagnosticSeverity(),
					Width: 84,
					Fixed: true,
				},
				{
					ID:       "finding",
					Title:    locales.DiagnosticFinding(),
					MinWidth: 200,
				},
				{
					ID:    "resource",
					Title: locales.DiagnosticResource(),
					Width: 160,
				},
				{
					ID:    "address",
					Title: locales.DiagnosticAddress(),
					Width: 184,
					Fixed: true,
				},
			}, len(p.rows), func(row, column int) {
				// The callback builds one cell per call: the table places each
				// element in the column it asks about.
				finding := p.rows[row].finding
				// Every cell stays on one line: a row is laid out at the table's row
				// height, so a wrapped cell is clipped rather than shown. The full
				// value stays reachable through the tooltip.
				switch column {
				case 0:
					cell := components.TableCell(c, severityLabel(finding))
					if row != p.selected {
						switch finding.Severity {
						case diagnostic.Error:
							cell.TextColor(c.Theme().Danger)
						case diagnostic.Warning:
							cell.TextColor(c.Theme().Warning)
						}
					}
				case 1:
					components.TableCell(c, codeLabel(finding))
				case 2:
					components.TableCell(c, components.OwnerLabel(finding.Owner))
				case 3:
					components.TableCell(c, addressLabel(finding)).
						Font("monospace").
						Selectable()
				}
			}).Grow(1).MinHeight(0)
		})
	}, func() {
		p.detailPane(c)
	}).Fill()
}

// detailPane expands the selected finding. A table cell keeps one line, so the
// sentence it was cut from is only readable here; these lines wrap and can be
// selected, and the numbers a finding carries appear as their own rows.
func (p *Page) detailPane(c *ui.Context) {
	t := c.Theme()
	muted := t.TextMuted
	ui.Column(c.Key("detail")).
		Fill().
		MinHeight(0).
		Gap(8).
		Padding(10, 12, 12, 12).
		Background(components.StageSurface(t)).
		Children(func() {
			ui.Text(c, locales.DiagnosticDetail()).
				FontSize(components.FontCaption).
				FontWeight(600).
				TextColor(muted)
			if !p.current() {
				ui.Text(c, locales.DiagnosticDetailNone()).TextColor(muted)
				return
			}
			finding := p.rows[p.selected].finding
			ui.Scroll(c).Grow(1).MinHeight(0).Gap(4).Children(func() {
				ui.Text(c, codeLabel(finding)).Selectable()
				ui.Textf(c, "%s · %s", components.OwnerLabel(finding.Owner), finding.Code).
					Font("monospace").
					FontSize(components.FontCaption).
					TextColor(muted)
				ui.Text(c, addressLabel(finding)).Font("monospace").Selectable()
				if finding.Field != "" {
					ui.Text(c, locales.DiagnosticField(finding.Field)).Selectable()
				}
				if finding.Value >= 0 {
					ui.Text(c, locales.DiagnosticValueLimit(
						strconv.FormatInt(finding.Value, 10),
						strconv.FormatInt(finding.Limit, 10),
					)).Selectable()
				}
			})
			ui.Row(c).Wrap().Gap(8).Shrink(0).Children(func() {
				ui.Button(c, locales.DiagnosticOpenOwner()).
					Disabled(p.state.Busy || p.OpenOwner == nil).
					OnClick(func() {
						if p.OpenOwner != nil {
							p.OpenOwner(finding.Owner)
						}
					})
				ui.Button(c, locales.DiagnosticOpenBytes()).
					Disabled(p.state.Busy || p.OpenHex == nil).
					OnClick(func() {
						if p.OpenHex == nil || !p.current() {
							return
						}
						p.OpenHex(p.rows[p.selected].finding.Where, 16)
					})
			})
		})
}

// addressLabel places a finding: where to look, and where a pointer leads when
// the finding is about a reference.
func addressLabel(finding diagnostic.Finding) string {
	if finding.Target > 0 {
		return fmt.Sprintf("0x%08X → 0x%08X", finding.Where, finding.Target)
	}
	return fmt.Sprintf("0x%08X", finding.Where)
}

// current reports whether a row is selected.
func (p *Page) current() bool {
	return p.selected >= 0 && p.selected < len(p.rows)
}

// summary counts what the current filter hides, so a reader knows the scan ran
// over the whole image.
func (p *Page) summary() string {
	errors := p.report.Count(diagnostic.UnreadableTable) +
		p.report.Count(diagnostic.UnsetRoot) +
		p.report.Count(diagnostic.TextOutOfRange) +
		p.report.Count(diagnostic.SiteOutsideImage) +
		p.report.Count(diagnostic.ScriptPointer) +
		p.report.Count(diagnostic.ImagePayload)
	notes := p.report.Count(diagnostic.UnknownTarget) +
		p.report.Count(diagnostic.NotAPointer)
	return locales.DiagnosticSummary(
		strconv.Itoa(len(p.rows)),
		strconv.Itoa(len(p.report.Findings)),
		strconv.Itoa(errors),
		strconv.Itoa(notes),
	)
}
