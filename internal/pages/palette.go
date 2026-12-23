package pages

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// OpenCommandPalette opens the searchable command palette.
func (w *Workspace) OpenCommandPalette() {
	if w.palette == nil || w.Editor.Busy {
		return
	}
	w.palette.Open.Set(true)
}

func (w *Workspace) commandPaletteButton() {
	shortcut := "Ctrl+K"
	if runtime.GOOS == "darwin" {
		shortcut = "⌘K"
	}
	label := locales.CommandPaletteTitle()
	components.GhostIconButton(
		icons.Lucide.Search(),
		label,
		w.Editor.Busy,
	).
		Key("command-palette-trigger").
		Tooltip(label + " (" + shortcut + ")").
		OnClick(w.OpenCommandPalette)
}

func (w *Workspace) mountCommandPalette() {
	if w.palette == nil {
		w.palette = command.NewState()
	}
	w.palette.Label = locales.CommandPaletteTitle()
	w.palette.Placeholder = locales.CommandPalettePlaceholder()
	w.palette.EmptyText = locales.NoResults()
	w.palette.Width = 560
	w.palette.Height = 360

	openPalette := func() {
		if !w.Editor.Busy {
			w.palette.Open.Set(true)
		}
	}
	ui.Shortcut(ui.Cmd, ui.KeyK, openPalette)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyP, openPalette)

	command.Palette(w.palette, w.paletteItems, w.runPaletteCommand)
}

func (w *Workspace) paletteItems() []command.Item {
	// Follow workspace mutations and locale switches while the palette is open.
	w.window.Version()
	if !w.palette.Open.Get() {
		return nil
	}
	w.palette.Label = locales.CommandPaletteTitle()
	w.palette.Placeholder = locales.CommandPalettePlaceholder()
	w.palette.EmptyText = locales.NoResults()

	items := make([]command.Item, 0, 128)
	hasSession := w.Editor.Session != nil
	busy := w.Editor.Busy

	if hasSession {
		worldMap := w.Editor.Session.WorldMap.Available()
		for groupIndex, groupPages := range workspaceGroups {
			groupTitle := workspaceGroupLabel(workspaceGroup(groupIndex))
			for _, destination := range groupPages {
				if destination == worldMapPage && !worldMap {
					continue
				}
				items = append(items, command.Item{
					ID:       "page:" + string(destination),
					Title:    locales.Label(string(destination)),
					Detail:   locales.CommandPaletteSectionPages() + " · " + groupTitle,
					Keywords: string(destination) + " " + groupTitle,
					Disabled: busy,
				})
			}
		}

		items = append(items,
			command.Item{
				ID:       "tool:diagnostic",
				Title:    locales.Diagnostic(),
				Detail:   locales.CommandPaletteSectionTools(),
				Keywords: "diagnostic scan health check",
				Disabled: busy || w.Actions.OpenDiagnostics == nil,
			},
			command.Item{
				ID:       "tool:hex",
				Title:    locales.HexEditor(),
				Detail:   locales.CommandPaletteSectionTools(),
				Keywords: "hex bytes raw memory editor",
				Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyH},
				Disabled: busy || w.Actions.OpenHexEditor == nil,
			},
			command.Item{
				ID:       "tool:log",
				Title:    locales.LogViewer(),
				Detail:   locales.CommandPaletteSectionTools(),
				Keywords: "log viewer console debug",
				Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyL},
				Disabled: busy || w.Actions.OpenLog == nil,
			},
		)
	}

	dirty := hasSession && w.Editor.Session.Document.State().Dirty
	items = append(items,
		command.Item{
			ID:       "action:open",
			Title:    locales.Open(),
			Detail:   locales.CommandPaletteSectionActions(),
			Keywords: "open rom file",
			Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyO},
			Disabled: busy || w.Actions.Open == nil,
		},
		command.Item{
			ID:       "action:save",
			Title:    locales.Save(),
			Detail:   locales.CommandPaletteSectionActions(),
			Keywords: "save rom write",
			Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyS},
			Disabled: busy || !dirty || w.Actions.Save == nil,
		},
		command.Item{
			ID:       "action:save-as",
			Title:    locales.SaveAs(),
			Detail:   locales.CommandPaletteSectionActions(),
			Keywords: "save as copy rom",
			Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyS},
			Disabled: busy || !hasSession || w.Actions.Save == nil,
		},
		command.Item{
			ID:       "action:run",
			Title:    locales.Run(),
			Detail:   locales.CommandPaletteSectionActions(),
			Keywords: "run emulator test play",
			Disabled: busy || !hasSession || w.Actions.Run == nil,
		},
		command.Item{
			ID:       "action:toggle-rail",
			Title:    locales.WorkspaceToggleRail(),
			Detail:   locales.CommandPaletteSectionActions(),
			Keywords: "sidebar navigation rail collapse expand",
			Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyBackslash},
			Disabled: !hasSession,
		},
		command.Item{
			ID:       "action:back",
			Title:    locales.WorkspaceBack(),
			Detail:   locales.CommandPaletteSectionActions(),
			Keywords: "navigate back history",
			Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyBracketLeft},
			Disabled: busy || !w.CanGoBack(),
		},
		command.Item{
			ID:       "action:forward",
			Title:    locales.WorkspaceForward(),
			Detail:   locales.CommandPaletteSectionActions(),
			Keywords: "navigate forward history",
			Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyBracketRight},
			Disabled: busy || !w.CanGoForward(),
		},
		command.Item{
			ID:       "action:zoom-in",
			Title:    locales.ZoomIn(),
			Detail:   locales.CommandPaletteSectionActions(),
			Keywords: "zoom in scale larger",
			Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyEqual},
			Disabled: !w.CanZoomIn(),
		},
		command.Item{
			ID:       "action:zoom-out",
			Title:    locales.ZoomOut(),
			Detail:   locales.CommandPaletteSectionActions(),
			Keywords: "zoom out scale smaller",
			Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyMinus},
			Disabled: !w.CanZoomOut(),
		},
		command.Item{
			ID:       "action:zoom-reset",
			Title:    locales.ResetZoom(),
			Detail:   locales.CommandPaletteSectionActions(),
			Keywords: "zoom reset 100%",
			Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.Key0},
			Disabled: w.ZoomPercent() == 100,
		},
	)

	if hasSession {
		for _, kind := range records.Kinds {
			table := w.Editor.Session.Records.Table(kind)
			if table == nil || table.Err != nil {
				continue
			}
			kindLabel := locales.Label(string(kind))
			for _, row := range table.Rows {
				name := strings.TrimSpace(row.Name)
				if name == "" {
					continue
				}
				hexID := fmt.Sprintf("%02X", row.ID)
				items = append(items, command.Item{
					ID:       fmt.Sprintf("record:%s:%d", kind, row.ID),
					Title:    fmt.Sprintf("%s · %s", hexID, name),
					Detail:   locales.CommandPaletteSectionRecords() + " · " + kindLabel,
					Keywords: fmt.Sprintf("%s 0x%s %s %d", kindLabel, hexID, string(kind), row.ID),
					Disabled: busy,
				})
			}
		}
	}

	return items
}

func (w *Workspace) runPaletteCommand(id string) {
	switch {
	case strings.HasPrefix(id, "page:"):
		destination := workspacePage(strings.TrimPrefix(id, "page:"))
		w.page = destination
		w.Refresh()
	case strings.HasPrefix(id, "record:"):
		rest := strings.TrimPrefix(id, "record:")
		kindText, idText, ok := strings.Cut(rest, ":")
		if !ok {
			return
		}
		recordID, err := strconv.Atoi(idText)
		if err != nil {
			return
		}
		w.records.Open(records.Kind(kindText), recordID)
		w.Refresh()
	case id == "tool:diagnostic":
		if w.Actions.OpenDiagnostics != nil {
			w.Actions.OpenDiagnostics()
		}
	case id == "tool:hex":
		if w.Actions.OpenHexEditor != nil {
			w.Actions.OpenHexEditor()
		}
	case id == "tool:log":
		if w.Actions.OpenLog != nil {
			w.Actions.OpenLog()
		}
	case id == "action:open":
		if w.Actions.Open != nil {
			w.Actions.Open()
		}
	case id == "action:save":
		if w.Actions.Save != nil {
			w.Actions.Save(false)
		}
	case id == "action:save-as":
		if w.Actions.Save != nil {
			w.Actions.Save(true)
		}
	case id == "action:run":
		if w.Actions.Run != nil {
			w.Actions.Run()
		}
	case id == "action:toggle-rail":
		w.toggleRail()
		w.Refresh()
	case id == "action:back":
		w.GoBack()
		w.Refresh()
	case id == "action:forward":
		w.GoForward()
		w.Refresh()
	case id == "action:zoom-in":
		w.ZoomIn()
		w.Refresh()
	case id == "action:zoom-out":
		w.ZoomOut()
		w.Refresh()
	case id == "action:zoom-reset":
		w.ResetZoom()
	}
	w.Refresh()
}
