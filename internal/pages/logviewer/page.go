// Package logviewer renders the application log tool window's page.
package logviewer

import (
	"bytes"
	"cmp"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/applog"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type logRow struct {
	entry   applog.Entry
	json    string
	details string
	search  string
}

// Page owns one window's filters, selection and detached log snapshots. Logging
// workers only touch the shared buffer; widget state stays on the UI thread.
type Page struct {
	source           *applog.RingBuffer
	sequence         uint64
	cutoff           uint64
	entries          []logRow
	rows             []int
	query            string
	levels           []string
	filteredQuery    string
	filteredLevels   []string
	filteredSort     ui.SortOrder
	filteredSequence uint64
	filteredCutoff   uint64
	paused           bool
	selection        int
	selected         *logRow
	list             binding.Cursor
	sort             ui.SortOrder
	tableLayout      ui.TableLayout
	split            float32
	search           ui.Element
}

func New(source *applog.RingBuffer) *Page {
	return &Page{
		source:    source,
		selection: -1,
		split:     62,
		list: binding.Cursor{
			FollowEnd: true,
		},
	}
}

func (viewer *Page) refresh() {
	if viewer.paused || viewer.source == nil ||
		viewer.source.Sequence() == viewer.sequence {
		return
	}
	entries := viewer.source.Snapshot()
	viewer.entries = make([]logRow, 0, len(entries))
	for _, entry := range entries {
		encoded := entry.JSON()
		var formatted bytes.Buffer
		if err := json.Indent(&formatted, encoded, "", "  "); err != nil {
			formatted.Write(encoded)
		}
		row := logRow{
			entry:   entry,
			json:    string(encoded),
			details: strings.TrimSpace(formatted.String()),
			search:  strings.ToLower(string(encoded)),
		}
		viewer.entries = append(viewer.entries, row)
		viewer.sequence = entry.Sequence
	}
}

func (viewer *Page) filter() {
	if viewer.filteredQuery == viewer.query &&
		slices.Equal(viewer.filteredLevels, viewer.levels) &&
		viewer.filteredSort == viewer.sort &&
		viewer.filteredSequence == viewer.sequence &&
		viewer.filteredCutoff == viewer.cutoff {
		return
	}
	viewer.filteredQuery = viewer.query
	viewer.filteredLevels = slices.Clone(viewer.levels)
	viewer.filteredSort = viewer.sort
	viewer.filteredSequence, viewer.filteredCutoff = viewer.sequence, viewer.cutoff
	query := strings.ToLower(strings.TrimSpace(viewer.query))
	allowed := make(map[slog.Level]bool, len(viewer.levels))
	levelMap := map[string]slog.Level{
		"DEBUG": slog.LevelDebug,
		"INFO":  slog.LevelInfo,
		"WARN":  slog.LevelWarn,
		"ERROR": slog.LevelError,
	}
	for _, name := range viewer.levels {
		if lv, ok := levelMap[name]; ok {
			allowed[lv] = true
		}
	}
	viewer.rows = viewer.rows[:0]
	for index, row := range viewer.entries {
		if row.entry.Sequence <= viewer.cutoff ||
			(len(allowed) > 0 && !allowed[row.entry.Level]) ||
			!strings.Contains(row.search, query) {
			continue
		}
		viewer.rows = append(viewer.rows, index)
	}
	if viewer.sort.Column != "" {
		slices.SortStableFunc(viewer.rows, func(a, b int) int {
			ea, eb := viewer.entries[a].entry, viewer.entries[b].entry
			var d int
			switch viewer.sort.Column {
			case "time":
				d = ea.Time.Compare(eb.Time)
			case "level":
				d = cmp.Compare(ea.Level, eb.Level)
			case "operation":
				d = strings.Compare(ea.Operation, eb.Operation)
			case "message":
				d = strings.Compare(ea.Message, eb.Message)
			}
			if viewer.sort.Descending {
				return -d
			}
			return d
		})
	}
	viewer.selection = -1
	if viewer.selected != nil {
		for rowIdx, entryIdx := range viewer.rows {
			if viewer.entries[entryIdx].entry.Sequence == viewer.selected.entry.Sequence {
				viewer.selection = rowIdx
				break
			}
		}
	}
}

func (viewer *Page) copyFiltered() {
	var content strings.Builder
	for _, index := range viewer.rows {
		content.WriteString(viewer.entries[index].json)
	}
	binding.Copy(content.String(), locales.ToastCopied())
}

func (viewer *Page) View() {
	c := ui.Current()

	viewer.refresh()
	viewer.filter()
	if !viewer.paused {
		ui.OnCleanup(c.After(250*time.Millisecond, binding.Changed))
	}
	t := ui.Untrack(c.Theme)
	ui.Column().
		Key("application-logs").
		Style(style.Width(style.Fill), style.Height(style.Fill)).
		Children(func() {
			ui.Row().Key("tools").
				Style(style.Wrap(true), style.Gap(8), style.Padding(8, 12), style.Align(style.Center), style.Background(components.ChromeSurface(t)), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).
				Children(func() {
					binding.Text(&viewer.query, ui.SearchField).
						Placeholder(locales.LogSearch()).Key("search").
						Ref(&viewer.search).
						Style(style.Basis(260), style.Grow(1), style.MinWidth(200), style.MaxWidth(380)).
						Label(locales.LogSearch())

					binding.MultiSelect(&viewer.levels, []string{"DEBUG", "INFO", "WARN", "ERROR"}).
						Placeholder(locales.LogLevelsAny()).
						Label(locales.LogMinimumLevel()).
						Key("level").
						Style(style.Width(168))
					ui.Box().Style(style.Grow(1))
					viewer.actions()
				})
			ui.SplitVerticalPercent(binding.Position(&viewer.split), func() {
				viewer.table()
			}, func() {
				viewer.details()
			}).Key("log-panes").
				Style(style.Grow(1))
			ui.Row().Key("status").
				Style(style.Wrap(true), style.Gap(10), style.Padding(6, 12), style.Background(components.ChromeSurface(t)), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0)).
				Children(func() {
					capacity := 0
					if viewer.source != nil {
						capacity = viewer.source.Capacity()
					}
					ui.Text(locales.LogVisibleCount(len(viewer.rows), capacity)).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
					if viewer.paused {
						ui.Text(locales.LogPaused()).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
					}
					if viewer.selected != nil && viewer.selection < 0 {
						ui.Text(locales.LogSelectionOutside()).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
					}
				})
		})
	ui.Shortcut(ui.Cmd, ui.KeyF, binding.Action(func() {
		viewer.search.Focus()
	}))
}

func (viewer *Page) actions() {
	ui.Toolbar(func() {
		pause, pauseIcon := locales.LogPause(), icons.Lucide.Pause()
		if viewer.paused {
			pause, pauseIcon = locales.LogResume(), icons.Lucide.Play()
		}
		components.ActionButton(pauseIcon, pause).
			OnClick(binding.Action(func() {
				viewer.paused = !viewer.paused
			}))
		components.ActionButton(icons.Lucide.ChevronsDown(), locales.LogLatest()).
			Disabled(len(viewer.rows) == 0).
			OnClick(binding.Action(func() {
				viewer.list.ScrollToEnd()
			}))
		components.ActionButton(icons.Lucide.Copy(), locales.LogCopyFiltered()).
			Disabled(len(viewer.rows) == 0).
			OnClick(binding.Action(func() {
				viewer.copyFiltered()
			}))
		components.ActionButton(icons.Lucide.Trash(), locales.LogClearView()).
			Tooltip(locales.LogClearHelp()).
			OnClick(binding.Action(func() {
				if viewer.source != nil {
					viewer.cutoff = viewer.source.Sequence()
				}
				viewer.selected = nil
				viewer.selection = -1
				viewer.list = binding.Cursor{
					FollowEnd: true,
				}
			}))
	}).Key("actions").
		Label(locales.LogViewer())
}

func (viewer *Page) table() {
	if len(viewer.rows) == 0 {
		components.EmptyPane(locales.LogNoEntries())
		return
	}
	viewer.list.Selected = &viewer.selection
	viewer.list.Sort = &viewer.sort
	viewer.list.Layout = &viewer.tableLayout
	viewer.list.Key = func(row int) any {
		return viewer.entries[viewer.rows[row]].entry.Sequence
	}
	viewer.list.Label = func(row int) string {
		return viewer.entries[viewer.rows[row]].entry.Message
	}
	viewer.list.CellMenu = func(menu *ui.Menu, row, _ int) {
		if row < 0 || row >= len(viewer.rows) {
			return
		}
		entry := viewer.entries[viewer.rows[row]]
		menu.Item(locales.LogCopySelected()).OnClick(func() {
			binding.Copy(entry.json, locales.ToastCopied())
		})
	}
	columns := []ui.TableColumn{
		{
			ID:       "time",
			Title:    locales.LogTime(),
			Width:    112,
			Fixed:    true,
			Sortable: true,
		},
		{
			ID:       "level",
			Title:    locales.LogLevel(),
			Width:    72,
			Fixed:    true,
			Sortable: true,
		},
		{
			ID:       "operation",
			Title:    locales.LogOperation(),
			Width:    180,
			Sortable: true,
		},
		{
			ID:       "message",
			Title:    locales.LogMessage(),
			Sortable: true,
		},
	}
	binding.Table(&viewer.list, columns, len(viewer.rows), func(row, column int) {
		entry := viewer.entries[viewer.rows[row]].entry
		switch column {
		case 0:
			ui.Text(entry.Time.Format("15:04:05.000")).
				Style(style.FontFeatures("tnum"), style.SingleLine(true))
		case 1:
			text := ui.Text(entry.Level.String()).Style(style.SingleLine(true))
			if row != viewer.selection {
				if entry.Level >= slog.LevelError {
					text.Style(style.TextColor(style.Palette.Danger))
				} else if entry.Level >= slog.LevelWarn {
					text.Style(style.TextColor(style.Palette.Warning))
				}
			}
		case 2:
			components.TableCell(entry.Operation)
		case 3:
			components.TableCell(entry.Message)
		}
	}).
		Key("entries").
		Style(style.Grow(1)).
		Label(locales.LogEntries()).
		OnChange(func() {
			if viewer.selection >= 0 && viewer.selection < len(viewer.rows) {
				selected := viewer.entries[viewer.rows[viewer.selection]]
				viewer.selected = &selected
			}
		})
}

func (viewer *Page) details() {
	ui.Column().
		Key("details").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Gap(8)).
		Children(func() {
			ui.Row().
				Style(style.Gap(8), style.Align(style.Center)).
				Children(func() {
					ui.Text(locales.LogDetails()).
						Style(style.FontWeight(style.Bold), style.Grow(1))
					components.ActionButton(icons.Lucide.Copy(), locales.LogCopySelected()).
						Disabled(viewer.selected == nil).
						OnClick(binding.Action(func() {
							if viewer.selected != nil {
								binding.Copy(viewer.selected.json, locales.ToastCopied())
							}
						}))
				})
			ui.ScrollView().Style(style.Grow(1)).Children(func() {
				if viewer.selected == nil {
					ui.Text(locales.LogSelectEntry()).
						Style(style.TextColor(style.Palette.TextMuted))
					return
				}
				ui.Text(viewer.selected.details).
					Style(style.Font("monospace")).
					Selectable().
					Label(locales.LogDetailsBody())
			})
		})
}
