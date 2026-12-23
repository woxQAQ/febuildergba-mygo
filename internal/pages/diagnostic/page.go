// Package diagnostic owns the scan window: it asks the session for a report and
// shows the findings, without interpreting them itself.
package diagnostic

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/diagnostic"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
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
	groups      []group
	active      int
	sidebar     components.Sidebar
	rows        []findingRow
	list        binding.Cursor
	sort        ui.SortOrder
	tableLayout ui.TableLayout
	selected    int
	split       float32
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
	if p.sort.Column != "" {
		slices.SortStableFunc(p.rows, func(a, b findingRow) int {
			var d int
			switch p.sort.Column {
			case "severity":
				d = cmp.Compare(a.finding.Severity, b.finding.Severity)
			case "finding":
				d = strings.Compare(codeLabel(a.finding), codeLabel(b.finding))
			case "resource":
				d = strings.Compare(
					components.OwnerLabel(a.finding.Owner),
					components.OwnerLabel(b.finding.Owner),
				)
			case "address":
				d = cmp.Compare(a.finding.Where, b.finding.Where)
			}
			if p.sort.Descending {
				return -d
			}
			return d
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
func (p *Page) View() {
	c := ui.Current()

	if !p.scanned {
		p.Scan()
	} else {
		p.filter()
	}
	t := ui.Untrack(c.Theme)
	ui.Column().
		Key("diagnostic").
		Style(style.Width(style.Fill), style.Height(style.Fill)).
		Children(func() {
			ui.Row().Key("tools").
				Style(style.Wrap(true), style.Gap(10), style.Padding(8, 12), style.Align(style.Center), style.Background(components.ChromeSurface(t)), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).
				Children(func() {
					ui.Button(locales.DiagnosticRescan()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(p.Scan))
					binding.Checkbox(&p.onlyErr, locales.DiagnosticOnlyErrors()).
						Key("only-errors").
						OnChange(func() {
							p.active = 0
							p.regroup()
							p.filter()
						})
					ui.Text(p.summary()).
						Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
				})
			if p.err != nil {
				ui.Text(components.ErrorText(p.err)).
					Style(style.Padding(10, 12), style.TextColor(style.Palette.Danger))
				return
			}
			p.sidebar.Render(
				p.state,
				components.SidebarCompact,
				func() {
					p.resourceList()
				},
				func() {
					p.findings()
				},
			)
		})
}

// resourceList shows what the scan found, per resource, using a native
// Sidebar with count Badges so a few hundred notes can be navigated cleanly.
func (p *Page) resourceList() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	severity := diagnostic.Note
	if p.onlyErr {
		severity = diagnostic.Error
	}
	totalVisible := len(p.report.Severe(severity))
	currentID := "all"
	if p.active > 0 && p.active <= len(p.groups) {
		currentID = p.groups[p.active-1].resource
	}
	selected := ui.NewSignal(currentID)
	ui.Sidebar(selected, func() {
		ui.SidebarSection(locales.DiagnosticResources(), nil, func() {
			ui.SidebarItem("all", nil, locales.DiagnosticAllResources()).
				Children(func() {
					ui.Badge(strconv.Itoa(totalVisible))
				})
			for _, entry := range p.groups {
				label := components.OwnerLabel(romwrite.Owner{
					Resource: entry.resource,
					ID:       -1,
				})
				ui.SidebarItem(entry.resource, nil, label).
					Children(func() {
						ui.Badge(strconv.Itoa(entry.count))
					})
			}
		})
	}).
		Key("diagnostic-resources").
		Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Background(components.BrowserSurface(t)),
			style.Padding(8),
		).
		Label(locales.DiagnosticResources()).
		OnChange(func() {
			chosen := selected.Peek()
			p.active = 0
			for index, entry := range p.groups {
				if entry.resource == chosen {
					p.active = index + 1
					break
				}
			}
			p.selected = 0
			p.list = binding.Cursor{}
			p.filter()
			binding.Changed()
		})
}

// findings draws the filtered rows of the scan.
func (p *Page) findings() {
	if len(p.rows) == 0 {
		components.EmptyPane(locales.DiagnosticNone())
		return
	}
	if p.split <= 0 {
		p.split = 66
	}
	ui.SplitVerticalPercent(binding.Position(&p.split), func() {
		ui.Column().
			Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Padding(12, 12, 6, 12)).
			Children(func() {
				p.list.Selected = &p.selected
				p.list.Sort = &p.sort
				p.list.Layout = &p.tableLayout
				p.list.Key = func(index int) any {
					return index
				}
				p.list.OnActivate = func(row int) {
					if p.state.Busy || row < 0 || row >= len(p.rows) {
						return
					}
					finding := p.rows[row].finding
					if p.OpenOwner != nil && p.OpenOwner(finding.Owner) {
						return
					}
					if p.OpenHex != nil {
						p.OpenHex(finding.Where, 16)
					}
				}
				p.list.CellMenu = func(menu *ui.Menu, row, _ int) {
					if row < 0 || row >= len(p.rows) {
						return
					}
					finding := p.rows[row].finding
					menu.Item(locales.DiagnosticOpenOwner()).
						Disabled(p.state.Busy || p.OpenOwner == nil).
						OnClick(binding.Action(func() {
							if p.OpenOwner != nil {
								p.OpenOwner(finding.Owner)
							}
						}))
					menu.Item(locales.DiagnosticOpenBytes()).
						Disabled(p.state.Busy || p.OpenHex == nil).
						OnClick(binding.Action(func() {
							if p.OpenHex != nil {
								p.OpenHex(finding.Where, 16)
							}
						}))
					menu.Separator()
					menu.Item(locales.CopyAddress()).OnClick(func() {
						binding.Copy(addressLabel(finding), locales.ToastCopied())
					})
				}
				binding.Table(&p.list, []ui.TableColumn{
					{
						ID:       "severity",
						Title:    locales.DiagnosticSeverity(),
						Width:    84,
						Fixed:    true,
						Sortable: true,
					},
					{
						ID:       "finding",
						Title:    locales.DiagnosticFinding(),
						MinWidth: 200,
						Sortable: true,
					},
					{
						ID:       "resource",
						Title:    locales.DiagnosticResource(),
						Width:    160,
						Sortable: true,
					},
					{
						ID:       "address",
						Title:    locales.DiagnosticAddress(),
						Width:    184,
						Fixed:    true,
						Sortable: true,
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
						cell := components.TableCell(severityLabel(finding))
						if row != p.selected {
							switch finding.Severity {
							case diagnostic.Error:
								cell.Style(
									style.TextColor(style.Palette.Danger),
								)
							case diagnostic.Warning:
								cell.Style(
									style.TextColor(style.Palette.Warning),
								)
							}
						}
					case 1:
						components.TableCell(codeLabel(finding))
					case 2:
						components.TableCell(
							components.OwnerLabel(finding.Owner),
						)
					case 3:
						components.TableCell(addressLabel(finding)).
							Style(style.Font("monospace")).
							Selectable()
					}
				}).Style(style.Grow(1), style.MinHeight(0))
			})
	}, func() {
		p.detailPane()
	}).Key("diagnostic-panes").
		Style(style.Width(style.Fill), style.Height(style.Fill))
}

// detailPane expands the selected finding. A table cell keeps one line, so the
// sentence it was cut from is only readable here; these lines wrap and can be
// selected, and the numbers a finding carries appear as their own rows.
func (p *Page) detailPane() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	muted := style.Palette.TextMuted
	ui.Column().Key("detail").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Gap(8), style.Padding(10, 12, 12, 12), style.Background(components.StageSurface(t))).
		Children(func() {
			ui.Text(locales.DiagnosticDetail()).
				Style(style.FontSize(components.FontCaption), style.FontWeight(600), style.TextColor(muted))
			if !p.current() {
				ui.Text(locales.DiagnosticDetailNone()).
					Style(style.TextColor(muted))
				return
			}
			finding := p.rows[p.selected].finding
			ui.ScrollView().
				Style(style.Grow(1), style.MinHeight(0), style.Gap(4)).
				Children(func() {
					ui.Text(codeLabel(finding)).Selectable()
					ui.Textf("%s · %s", components.OwnerLabel(finding.Owner), finding.Code).
						Style(style.Font("monospace"), style.FontSize(components.FontCaption), style.TextColor(muted))
					ui.Text(addressLabel(finding)).
						Style(style.Font("monospace")).
						Selectable()
					if finding.Field != "" {
						ui.Text(locales.DiagnosticField(finding.Field)).
							Selectable()
					}
					if finding.Value >= 0 {
						ui.Text(locales.DiagnosticValueLimit(
							strconv.FormatInt(finding.Value, 10),
							strconv.FormatInt(finding.Limit, 10),
						)).Selectable()
					}
				})
			ui.Row().
				Style(style.Wrap(true), style.Gap(8), style.NoShrink(true)).
				Children(func() {
					ui.Button(locales.DiagnosticOpenOwner()).
						Disabled(p.state.Busy || p.OpenOwner == nil).
						OnClick(binding.Action(func() {
							if p.OpenOwner != nil {
								p.OpenOwner(finding.Owner)
							}
						}))
					ui.Button(locales.DiagnosticOpenBytes()).
						Disabled(p.state.Busy || p.OpenHex == nil).
						OnClick(binding.Action(func() {
							if p.OpenHex == nil || !p.current() {
								return
							}
							p.OpenHex(p.rows[p.selected].finding.Where, 16)
						}))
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
