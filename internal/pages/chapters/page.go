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
	openScript             func(int, int)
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

func (v *Page) Render(
	c *ui.Context,
	state *editor.State,
	row records.Row,
	width float32,
	jump func(records.Kind, int),
	openHex func(int, int),
	openText func(uint16),
	openScript func(int, int),
	configuration func(*ui.Context),
) {
	v.load(state, row)
	v.flushPathCells(c)
	v.openScript = openScript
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
		v.mapEditor(c, state, row, width, jump, openHex)
		return
	case mapChangesMode:
		v.mapChangesEditor(c, state, row, width, jump)
		return
	case graphicsMode:
		v.graphicsEditor(c, state, row, width, jump)
		return
	case paletteMode:
		v.paletteEditor(c, state, row, width, jump)
		return
	case locationMode:
		v.locationEditor(c, state, row, width, openHex, openText)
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
		v.triggerEditor(c, state, row, width, jump, openText)
		return
	case talkMode:
		v.talkEditor(c, state, row, jump, openText)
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
		v.preview(c, state, group, entry, jump)
		v.unitScene(c, state, row, entry, nil, width, jump)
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
