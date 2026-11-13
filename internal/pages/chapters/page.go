// Package chapters shares a chapter's map, deployment selection and drafts.
package chapters

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/mapview"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type Page struct {
	baseMap                maps.Preview
	mapErr                 error
	mapChapter, mapAddress int
	session                *game.Session
	loaded                 bool
	revision               uint64
	chapter, address       int
	resource               event.Deployments
	err                    error
	positionMode           int
	navigation             chapterNavigation
	mapView                mapview.View
	entries                map[int]*entryDraft
	selections             map[int]*chapterSelection
	events                 map[eventKey]*eventState
	triggers               map[int]*triggerState
	textChoice             *dialogueTextChoice
	nav                    Navigation
	mapDrafts              map[int]*mapState
	changeDrafts           map[int]*mapChangesState
	tilesetDrafts          map[int]*tilesetState
	importTileset          func(*maps.TilesetConfig, func(*maps.TilesetDraft, error))
	exportTileset          func(*maps.TilesetConfig)
	resourceEpoch          uint64
	paletteDrafts          map[int]*paletteState
	importPalette          func(*maps.Palette, maps.PaletteSection, func(*maps.PaletteDraft, error))
	exportPalette          func(*maps.Palette, maps.PaletteSection)
	graphicsDrafts         map[int]*graphicsState
	importGraphics         func(*maps.Graphics, maps.GraphicsImport, func(*maps.GraphicsDraft, error))
	exportGraphics         func(*maps.Graphics, int)
}

// Deactivate cancels pending placement while keeping the chapter drafts.
func (v *Page) Deactivate() {
	v.resourceEpoch++
	v.textChoice = nil
	for _, entry := range v.events {
		entry.editText = nil
		entry.location = locationInteraction{}
	}
}

func (v *Page) Reset() {
	*v = Page{
		importTileset:  v.importTileset,
		exportTileset:  v.exportTileset,
		importPalette:  v.importPalette,
		exportPalette:  v.exportPalette,
		importGraphics: v.importGraphics,
		exportGraphics: v.exportGraphics,
		nav:            v.nav,
	}
}

func (v *Page) load(state *editor.State, row records.Row) {
	s := state.Session
	if v.session != s {
		*v = Page{
			session:        s,
			entries:        make(map[int]*entryDraft),
			selections:     make(map[int]*chapterSelection),
			events:         make(map[eventKey]*eventState),
			triggers:       make(map[int]*triggerState),
			mapDrafts:      make(map[int]*mapState),
			changeDrafts:   make(map[int]*mapChangesState),
			tilesetDrafts:  make(map[int]*tilesetState),
			paletteDrafts:  make(map[int]*paletteState),
			graphicsDrafts: make(map[int]*graphicsState),
			importTileset:  v.importTileset,
			exportTileset:  v.exportTileset,
			importGraphics: v.importGraphics,
			exportGraphics: v.exportGraphics,
			importPalette:  v.importPalette,
			exportPalette:  v.exportPalette,
			nav:            v.nav,
		}
	}
	if v.loaded && row.ID != v.chapter {
		v.resourceEpoch++
		v.textChoice = nil
	}
	s.Refresh()
	revision := s.Document.State().Revision
	if !v.loaded || !v.resource.Current(s.Events) || row.ID != v.chapter ||
		row.Address != v.address {
		v.resource, v.err = s.Events.Deployments(row.ID)
		v.loaded, v.revision, v.chapter, v.address = true, revision, row.ID, row.Address
	}
}

// Navigation names the cross-page openers a chapter page may invoke. The
// workspace owns them; the page receives them once and keeps them across
// session reloads.
type Navigation struct {
	Jump       func(records.Kind, int)
	OpenHex    func(int, int)
	OpenText   func(uint16)
	OpenScript func(int, int)
}

func (v *Page) SetNavigation(nav Navigation) { v.nav = nav }

// Render renders the chapter page. The embedded records page supplies only its
// own configuration panel; navigation openers arrive through SetNavigation.
func (v *Page) Render(
	c *ui.Context,
	state *editor.State,
	row records.Row,
	width float32,
	configuration func(*ui.Context),
) {
	v.load(state, row)
	v.flushPathCells(c)
	v.tabs(c, width)
	mode := v.mode()
	dialogueMode := mode == talkMode || mode == locationMode
	dialogueTable := event.TalkEvents
	if mode == locationMode {
		dialogueTable = event.LocationEvents
	}
	if !dialogueMode ||
		v.textChoice != nil && v.textChoice.target.key.table != dialogueTable {
		v.textChoice = nil
	}
	for key, entry := range v.events {
		if !dialogueMode || key.chapter != row.ID ||
			key.table != dialogueTable {
			entry.editText = nil
		}
		if mode != locationMode || key.chapter != row.ID {
			entry.location = locationInteraction{}
		}
	}
	switch mode {
	case mapMode:
		v.mapEditor(c, state, row, width)
		return
	case mapChangesMode:
		v.mapChangesEditor(c, state, row, width)
		return
	case graphicsMode:
		v.graphicsEditor(c, state, row, width)
		return
	case paletteMode:
		v.paletteEditor(c, state, row, width)
		return
	case locationMode:
		v.locationEditor(c, state, row, width)
		return
	case configurationMode:
		mapWorkspace(c, width, func(c *ui.Context) {
			v.renderMap(c, state, row, mapview.Overlay{})
		}, func(c *ui.Context) {
			if configuration != nil {
				configuration(c)
			}
		})
		return
	case triggerMode:
		v.triggerEditor(c, state, row, width)
		return
	case talkMode:
		v.talkEditor(c, state, row)
		return
	}
	ui.Column(c.Key("deployments")).Gap(12).Children(func() {
		group, exists := v.group(c, state)
		if !exists {
			v.renderMap(c, state, row, mapview.Overlay{})
			return
		}
		if group.Err != nil {
			v.renderMap(c, state, row, mapview.Overlay{})
			ui.Text(c, components.ErrorText(group.Err)).
				Tooltip(group.Err.Error()).
				TextColor(c.Theme().Danger)
			return
		}
		entry := v.draft(state, group)
		if entry == nil {
			return
		}
		if len(v.resource.Warnings) > 0 {
			ui.Text(c, locales.GameIncompleteDeploymentScript()).
				FontSize(components.FontCaption).
				Tooltip(v.resource.Warnings[0].Error())
		}
		v.actions(c, state, group, entry)
		v.preview(c, state, group, entry)
		v.unitScene(c, state, row, entry, width)
	})
}

func nameOf(session *game.Session, kind records.Kind, id int) string {
	if table := session.Records.Table(kind); table != nil && table.Err == nil {
		for _, row := range table.Rows {
			if row.ID == id {
				return row.Name
			}
		}
	}
	return fmt.Sprintf("0x%02X", id)
}

func (v *Page) renderMap(
	c *ui.Context,
	state *editor.State,
	row records.Row,
	overlay mapview.Overlay,
) {
	if !v.baseMap.Current(state.Session.Maps) || v.mapChapter != row.ID ||
		v.mapAddress != row.Address {
		if v.mapChapter != row.ID || v.mapAddress != row.Address {
			v.mapView.ResetInteraction()
		}
		v.baseMap, v.mapErr = state.Session.Maps.Read(row.ID)
		v.mapChapter, v.mapAddress = row.ID, row.Address
	}
	v.mapView.Render(c, v.baseMap, v.mapErr, overlay)
}
