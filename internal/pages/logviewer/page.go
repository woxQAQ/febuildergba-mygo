// Package logviewer renders the application log tool window's page.
package logviewer

import (
	"bytes"
	"encoding/json"
	"log/slog"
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
	level            string
	allLabel         string
	filteredQuery    string
	filteredLevel    string
	filteredSequence uint64
	filteredCutoff   uint64
	paused           bool
	selection        int
	selected         *logRow
	list             binding.Cursor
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
		viewer.filteredLevel == viewer.level &&
		viewer.filteredSequence == viewer.sequence &&
		viewer.filteredCutoff == viewer.cutoff {
		return
	}
	viewer.filteredQuery, viewer.filteredLevel = viewer.query, viewer.level
	viewer.filteredSequence, viewer.filteredCutoff = viewer.sequence, viewer.cutoff
	query := strings.ToLower(strings.TrimSpace(viewer.query))
	minimum, restricted := map[string]slog.Level{
		"DEBUG": slog.LevelDebug,
		"INFO":  slog.LevelInfo,
		"WARN":  slog.LevelWarn,
		"ERROR": slog.LevelError,
	}[viewer.level]
	viewer.rows = viewer.rows[:0]
	viewer.selection = -1
	for index, row := range viewer.entries {
		if row.entry.Sequence <= viewer.cutoff ||
			restricted && row.entry.Level < minimum ||
			!strings.Contains(row.search, query) {
			continue
		}
		if viewer.selected != nil &&
			viewer.selected.entry.Sequence == row.entry.Sequence {
			viewer.selection = len(viewer.rows)
		}
		viewer.rows = append(viewer.rows, index)
	}
}

func (viewer *Page) copyFiltered() {
	c := ui.Current()
	var content strings.Builder
	for _, index := range viewer.rows {
		content.WriteString(viewer.entries[index].json)
	}
	c.WriteClipboard(content.String())
}

func (viewer *Page) View() {
	c := ui.Current()

	all := locales.LogAllLevels()
	if viewer.level == "" || viewer.level == viewer.allLabel {
		viewer.level = all
	}
	viewer.allLabel = all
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

					binding.Choice(&viewer.level, []string{all, "DEBUG", "INFO", "WARN", "ERROR"}).
						Key("level").
						Style(style.Width(128)).
						Label(locales.LogMinimumLevel())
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
	viewer.list.Key = func(row int) any {
		return viewer.entries[viewer.rows[row]].entry.Sequence
	}
	viewer.list.Label = func(row int) string {
		return viewer.entries[viewer.rows[row]].entry.Message
	}
	columns := []ui.TableColumn{
		{
			ID:    "time",
			Title: locales.LogTime(),
			Width: 112,
			Fixed: true,
		},
		{
			ID:    "level",
			Title: locales.LogLevel(),
			Width: 72,
			Fixed: true,
		},
		{
			ID:    "operation",
			Title: locales.LogOperation(),
			Width: 180,
		},
		{
			ID:    "message",
			Title: locales.LogMessage(),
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
	c := ui.Current()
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
								c.WriteClipboard(viewer.selected.json)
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
