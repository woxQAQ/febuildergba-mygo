package pages

import (
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/graphics"
	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/game/quote"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/shop"
	gamesound "github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/game/support"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/animations"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/arenas"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/eventeditor"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/patches"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/portraits"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/quotes"
	recordspage "github.com/woxQAQ/febuildergba-mygo/internal/pages/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/shops"
	sound "github.com/woxQAQ/febuildergba-mygo/internal/pages/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/supports"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/texteditor"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/worldmaps"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// HeaderHeight is the desktop title-bar height exposed by the page composition.
const HeaderHeight = components.HeaderHeight

// Actions connects page intent to the owning desktop window.
// animationFileRenderer turns the files an animation export wrote into the shape the window writes,
// so the page's own type stays out of the window's interface.
func animationFileRenderer(
	render func(string) ([]byte, []animations.NamedFile, error),
) func(string) ([]byte, []NamedFile, error) {
	return func(base string) ([]byte, []NamedFile, error) {
		main, files, err := render(base)
		if err != nil {
			return nil, nil, err
		}
		named := make([]NamedFile, 0, len(files))
		for _, file := range files {
			named = append(named, NamedFile{
				Name:    file.Name,
				Content: file.Content,
			})
		}
		return main, named, nil
	}
}

// NamedFile is one file a page hands the window to write beside the file the operator named.
type NamedFile struct {
	Name    string
	Content []byte
}

type Actions struct {
	Open                      func()
	Save                      func(bool)
	Reload                    func()
	Run                       func()
	OpenHex                   func(int, int)
	OpenHexEditor             func()
	OpenDiagnostics           func()
	OpenLog                   func()
	ImportPNG                 func(func([]byte, error))
	ExportPNG                 func(graphics.Ref)
	ImportWorldMapBackground  func(*worldmap.Background, func(*worldmap.BackgroundDraft, error))
	ExportWorldMapBackground  func(*worldmap.Background)
	ImportWorldMapRoadTileset func(*worldmap.RoadTileset, func(*worldmap.RoadTilesetDraft, error))
	ExportWorldMapRoadTileset func(*worldmap.RoadTileset)
	ImportMapTileset          func(*maps.TilesetConfig, func(*maps.TilesetDraft, error))
	ExportMapTileset          func(*maps.TilesetConfig)
	ImportMapPalette          func(*maps.Palette, maps.PaletteSection, func(*maps.PaletteDraft, error))
	ExportMapPalette          func(*maps.Palette, maps.PaletteSection)
	ImportMapGraphics         func(*maps.Graphics, maps.GraphicsImport, func(*maps.GraphicsDraft, error))
	ExportMapGraphics         func(*maps.Graphics, int)
	ImportTextFile            func(*text.File, func(*text.Import, string, error))
	ExportTextFile            func(*text.File, []uint16)
	LoadPatches               func(func(patch.Catalog, []patch.Evaluation, map[patch.DetectionKey][]int, error))
	ChooseReference           func(func(error))
	ExportPatchData           func(string, []byte)
	ExportMIDI                func(string, []byte)
	AuditionSong              func(string, []byte)
	Audio                     AudioActions
	ExportSample              func(string, []byte)
	ExportAnimationFiles      func(string, func(string) ([]byte, []NamedFile, error))
	ChooseAnimationStream     func(func(animation.SerializedFile, string, error))
	ChooseAnimationText       func(func([]byte, map[string][]byte, string, error))
	ChooseSongSource          func(func([]byte, string, error))
	ChooseMIDI                func(func([]byte, string, error))
	ChooseSample              func(func([]byte, string, error))
	ImportPatchData           func(func([]byte, error))
	MenuStateChanged          func()
	SetAppearance             func(mygo.ThemeSource)
}

type Workspace struct {
	Editor        *editor.State
	Actions       Actions
	page          workspacePage
	railCollapsed bool
	railOverride  bool
	railPreferred float32
	railSize      float32
	railAvailable float32
	records       *recordspage.Page
	texts         *texteditor.Page
	scripts       *eventeditor.Page
	portraits     *portraits.Page
	shops         *shops.Page
	quotes        *quotes.Page
	defeats       map[int]*quotes.Page
	supports      *supports.Page
	arenas        *arenas.Page
	songs         *sound.Page
	animations    *animations.Page
	worldmap      *worldmaps.Page
	patches       *patches.Page
	zoomLevel     int
	navHistory    navHistory
	lastNavKey    string
	menuState     struct {
		text    bool
		draft   bool
		undo    bool
		redo    bool
		busy    bool
		session bool
		zoom    int
		back    bool
		forward bool
	}
}

func New() *Workspace {
	w := &Workspace{
		Editor:        editor.New(),
		page:          charactersPage,
		railPreferred: railExpandedWidth,
		railSize:      railExpandedWidth,
		zoomLevel:     1,
		navHistory: navHistory{
			cursor: -1,
		},
	}
	w.texts = texteditor.New(
		w.Editor,
		func(use text.Use) {
			kind, id := records.Kind(use.Kind), use.ID
			if use.Kind == event.TextUse {
				w.page = scriptsPage
				w.scripts.OpenInstruction(
					id,
					use.Pointer,
					use.Address,
					use.Source,
				)
				return
			}
			if string(kind) == worldmap.Resource {
				w.openWorldMap(id)
				return
			}
			if string(kind) == support.TalkUse {
				w.page = supportsPage
				w.supports.OpenTalk(id, use.Field)
				return
			}
			for _, table := range w.Editor.Session.Quotes.Tables() {
				if string(table.Kind) == string(kind) {
					w.OpenQuote(table.Kind, id)
					return
				}
			}
			w.records.Open(kind, id)
		},
	)
	w.texts.SetFileActions(
		func(source *text.File, done func(*text.Import, string, error)) {
			if w.Actions.ImportTextFile != nil {
				w.Actions.ImportTextFile(source, done)
			}
		},
		func(source *text.File, ids []uint16) {
			if w.Actions.ExportTextFile != nil {
				w.Actions.ExportTextFile(source, ids)
			}
		},
	)
	assets := components.AssetActions{
		Import: func(done func([]byte, error)) {
			if w.Actions.ImportPNG != nil {
				w.Actions.ImportPNG(done)
			}
		},
		Export: func(ref graphics.Ref) {
			if w.Actions.ExportPNG != nil {
				w.Actions.ExportPNG(ref)
			}
		},
	}
	w.records = recordspage.New(
		w.Editor,
		w.openHex,
		w.openText,
		func(kind records.Kind) {
			w.page = workspacePage(kind)
		},
		assets,
	)
	w.records.SetMapTilesetActions(
		func(source *maps.TilesetConfig, done func(*maps.TilesetDraft, error)) {
			if w.Actions.ImportMapTileset != nil {
				w.Actions.ImportMapTileset(source, done)
			}
		},
		func(source *maps.TilesetConfig) {
			if w.Actions.ExportMapTileset != nil {
				w.Actions.ExportMapTileset(source)
			}
		},
	)
	w.records.SetMapPaletteActions(
		func(source *maps.Palette, section maps.PaletteSection, done func(*maps.PaletteDraft, error)) {
			if w.Actions.ImportMapPalette != nil {
				w.Actions.ImportMapPalette(source, section, done)
			}
		},
		func(source *maps.Palette, section maps.PaletteSection) {
			if w.Actions.ExportMapPalette != nil {
				w.Actions.ExportMapPalette(source, section)
			}
		},
	)
	w.records.SetMapGraphicsActions(
		func(source *maps.Graphics, options maps.GraphicsImport, done func(*maps.GraphicsDraft, error)) {
			if w.Actions.ImportMapGraphics != nil {
				w.Actions.ImportMapGraphics(source, options, done)
			}
		},
		func(source *maps.Graphics, bank int) {
			if w.Actions.ExportMapGraphics != nil {
				w.Actions.ExportMapGraphics(source, bank)
			}
		},
	)
	w.portraits = portraits.New(w.Editor, assets, w.records.Open)
	w.records.SetPortraitOpener(w.OpenPortrait)
	w.shops = shops.New(w.Editor, w.records.OpenShop)
	w.shops.SetNodeOpener(w.openWorldMap)
	w.worldmap = worldmaps.New(
		w.Editor,
		w.records.Open,
		w.openText,
		func(key shop.Key) {
			w.page = shopsPage
			w.shops.Open(key)
		},
	)
	w.arenas = arenas.New(w.Editor, w.records.Open)
	w.animations = animations.New(w.Editor)
	w.animations.ExportScript = func(
		name string,
		render func(string) ([]byte, []animations.NamedFile, error),
	) {
		if w.Actions.ExportAnimationFiles != nil {
			w.Actions.ExportAnimationFiles(name, animationFileRenderer(render))
		}
	}
	w.animations.ExportGIF = func(
		name string,
		render func(string) ([]byte, []animations.NamedFile, error),
	) {
		if w.Actions.ExportAnimationFiles != nil {
			w.Actions.ExportAnimationFiles(name, animationFileRenderer(render))
		}
	}
	w.animations.ExportDump = func(
		name string,
		render func(string) ([]byte, []animations.NamedFile, error),
	) {
		if w.Actions.ExportAnimationFiles != nil {
			w.Actions.ExportAnimationFiles(name, animationFileRenderer(render))
		}
	}
	w.animations.ExportSerialize = func(
		name string,
		render func(string) ([]byte, []animations.NamedFile, error),
	) {
		if w.Actions.ExportAnimationFiles != nil {
			w.Actions.ExportAnimationFiles(name, animationFileRenderer(render))
		}
	}
	w.animations.ChooseStream = func(
		done func(animation.SerializedFile, string, error),
	) {
		if w.Actions.ChooseAnimationStream != nil {
			w.Actions.ChooseAnimationStream(done)
		}
	}
	w.animations.ChooseText = func(
		done func([]byte, map[string][]byte, string, error),
	) {
		if w.Actions.ChooseAnimationText != nil {
			w.Actions.ChooseAnimationText(done)
		}
	}
	w.songs = sound.New(w.Editor)
	w.songs.Export = func(name string, content []byte) {
		if w.Actions.ExportMIDI != nil {
			w.Actions.ExportMIDI(name, content)
		}
	}
	w.songs.Audition = func(name string, content []byte) {
		if w.Actions.AuditionSong != nil {
			w.Actions.AuditionSong(name, content)
		}
	}
	w.songs.ExportWave = func(name string, content []byte) {
		if w.Actions.ExportSample != nil {
			w.Actions.ExportSample(name, content)
		}
	}
	w.songs.ChooseSource = func(done func([]byte, string, error)) {
		if w.Actions.ChooseSongSource != nil {
			w.Actions.ChooseSongSource(done)
		}
	}
	w.songs.ChooseMIDI = func(done func([]byte, string, error)) {
		if w.Actions.ChooseMIDI != nil {
			w.Actions.ChooseMIDI(done)
		}
	}
	w.songs.ChooseSample = func(done func([]byte, string, error)) {
		if w.Actions.ChooseSample != nil {
			w.Actions.ChooseSample(done)
		}
	}
	w.songs.Playback = sound.Playback{
		PlaySong: func(data []byte, song gamesound.Song) error {
			if w.Actions.Audio.PlaySong == nil {
				return nil
			}
			return w.Actions.Audio.PlaySong(data, song)
		},
		PlayTone: func(data []byte, tone gamesound.Tone, key int) error {
			if w.Actions.Audio.PlayTone == nil {
				return nil
			}
			return w.Actions.Audio.PlayTone(data, tone, key)
		},
		TogglePause: func() error {
			if w.Actions.Audio.TogglePause == nil {
				return nil
			}
			return w.Actions.Audio.TogglePause()
		},
		Stop: func() {
			if w.Actions.Audio.Stop != nil {
				w.Actions.Audio.Stop()
			}
		},
		Seek: func(position time.Duration) {
			if w.Actions.Audio.Seek != nil {
				w.Actions.Audio.Seek(position)
			}
		},
		SetLoop: func(enabled bool) {
			if w.Actions.Audio.SetLoop != nil {
				w.Actions.Audio.SetLoop(enabled)
			}
		},
		SetVolume: func(volume float64) {
			if w.Actions.Audio.SetVolume != nil {
				w.Actions.Audio.SetVolume(volume)
			}
		},
		SetTrackMuted: func(track int, muted bool) {
			if w.Actions.Audio.SetTrackMuted != nil {
				w.Actions.Audio.SetTrackMuted(track, muted)
			}
		},
		Status: func() sound.PlaybackStatus {
			if w.Actions.Audio.Status == nil {
				return sound.PlaybackStatus{
					SongID: -1,
					Loop:   true,
					Volume: 0.85,
				}
			}
			st := w.Actions.Audio.Status()
			return sound.PlaybackStatus{
				Active:    st.Active,
				Playing:   st.Playing,
				IsTone:    st.IsTone,
				SongID:    st.SongID,
				Position:  st.Position,
				Duration:  st.Duration,
				HasLoop:   st.HasLoop,
				LoopStart: st.LoopStart,
				Loop:      st.Loop,
				Volume:    st.Volume,
				TrackMask: st.TrackMask,
			}
		},
	}
	w.patches = patches.New(w.Editor, patches.Actions{
		Load: func(done func(patch.Catalog, []patch.Evaluation, map[patch.DetectionKey][]int, error)) {
			if w.Actions.LoadPatches != nil {
				w.Actions.LoadPatches(done)
			}
		},
		ImportPNG: func(done func([]byte, error)) {
			if w.Actions.ImportPNG != nil {
				w.Actions.ImportPNG(done)
			}
		},
		ChooseReference: func(done func(error)) {
			if w.Actions.ChooseReference != nil {
				w.Actions.ChooseReference(done)
			}
		},
		ExportPatchData: func(name string, content []byte) {
			if w.Actions.ExportPatchData != nil {
				w.Actions.ExportPatchData(name, content)
			}
		},
		ImportPatchData: func(done func([]byte, error)) {
			if w.Actions.ImportPatchData != nil {
				w.Actions.ImportPatchData(done)
			}
		},
	})
	w.quotes = quotes.New(
		w.Editor,
		w.records.Open,
		w.openText,
		w.openQuoteScript,
	)
	w.defeats = make(map[int]*quotes.Page)
	w.records.SetDefeatView(
		func(c *ui.Context, id int, available float32) {
			w.defeat(id).ViewDefeat(c, available)
		},
	)
	w.supports = supports.New(
		w.Editor,
		w.records.OpenSupport,
		w.openText,
	)
	w.records.SetSupportTalkOpener(
		func(unit, partner int) {
			w.page = supportsPage
			w.supports.OpenPair(unit, partner)
		},
	)
	w.scripts = eventeditor.New(
		w.Editor,
		w.openHex,
		w.openText,
		w.openDeployment,
	)
	w.worldmap.SetScriptOpener(w.OpenScript)
	w.worldmap.SetBackgroundActions(
		func(source *worldmap.Background, done func(*worldmap.BackgroundDraft, error)) {
			if w.Actions.ImportWorldMapBackground != nil {
				w.Actions.ImportWorldMapBackground(source, done)
			}
		},
		func(source *worldmap.Background) {
			if w.Actions.ExportWorldMapBackground != nil {
				w.Actions.ExportWorldMapBackground(source)
			}
		},
	)
	w.worldmap.SetRoadTilesetActions(
		func(source *worldmap.RoadTileset, done func(*worldmap.RoadTilesetDraft, error)) {
			if w.Actions.ImportWorldMapRoadTileset != nil {
				w.Actions.ImportWorldMapRoadTileset(source, done)
			}
		},
		func(source *worldmap.RoadTileset) {
			if w.Actions.ExportWorldMapRoadTileset != nil {
				w.Actions.ExportWorldMapRoadTileset(source)
			}
		},
	)
	w.scripts.SetWorldMapOpener(func(target event.ScriptTarget, id int) {
		w.page = worldMapPage
		if target == event.ScriptWorldMapRouteTarget {
			w.worldmap.OpenRoute(id)
		} else {
			w.worldmap.Open(id)
		}
	})
	w.scripts.SetMapChangeOpener(w.openMapChange)
	w.scripts.SetPortraitOpener(w.OpenPortrait)
	w.scripts.SetQuoteOpener(w.openScriptQuote)
	w.scripts.SetChapterOpener(func(chapter int) {
		w.records.Open(records.Chapters, chapter)
	})
	w.records.SetScriptOpener(w.OpenScript)
	return w
}

func (w *Workspace) SetSession(session *game.Session) {
	w.Editor.SetSession(session)
	w.records.Reset()
	w.texts.Reset()
	w.scripts.Reset()
	w.portraits.Reset()
	w.shops.Reset()
	w.quotes.Reset()
	w.defeats = make(map[int]*quotes.Page)
	w.supports.Reset()
	w.arenas.Reset()
	w.songs.Reset()
	w.animations.Reset()
	w.worldmap.Reset()
	w.patches.Reset()
	w.page = charactersPage
	w.navHistory.reset()
	w.lastNavKey = ""
}

func (w *Workspace) defeat(id int) *quotes.Page {
	page := w.defeats[id]
	if page == nil {
		page = quotes.New(
			w.Editor,
			w.records.Open,
			w.openText,
			w.openQuoteScript,
		)
		page.ForUnit(id)
		w.defeats[id] = page
	}
	return page
}

// OpenQuote navigates from a text use to its owning native table row.
func (w *Workspace) OpenQuote(kind quote.Kind, index int) {
	if kind == quote.Death || kind == quote.DeathLyn ||
		kind == quote.DeathOther {
		draft, err := w.Editor.Session.Quotes.NewDraft(kind)
		if err == nil {
			value, readErr := draft.Value(index, quote.Unit)
			id := int(value)
			units := w.Editor.Session.Records.Table(records.Units)
			if readErr == nil && units != nil && units.Err == nil &&
				slices.ContainsFunc(
					units.Rows,
					func(row records.Row) bool {
						return row.ID == id
					},
				) {
				w.records.OpenDefeat(id)
				w.defeat(id).Open(kind, index)
				return
			}
		}
	}
	w.page = quotesPage
	w.quotes.Open(kind, index)
}

func (w *Workspace) openWorldMap(id int) {
	w.page = worldMapPage
	w.worldmap.Open(id)
}

// OpenOwner switches to the page that edits a claimed resource, so a scan finding lands
// where the resource is edited instead of only where its bytes are. It reports false for
// a resource this build has no page for; the caller then falls back to the byte window.
func (w *Workspace) OpenOwner(owner romwrite.Owner) bool {
	if w.Editor.Session == nil || owner.Resource == "" {
		return false
	}
	if kind := records.Kind(
		owner.Resource,
	); slices.Contains(
		records.Kinds,
		kind,
	) {
		w.records.Open(kind, owner.ID)
		return true
	}
	switch owner.Resource {
	case "text":
		if owner.ID >= 0 && owner.ID <= 0xFFFF {
			w.openText(uint16(owner.ID))
			return true
		}
	case "song":
		w.page = songsPage
		w.songs.Open(owner.ID)
		return true
	case "voicegroup":
		address, ok := w.Editor.Session.VoiceGroupAt(
			w.Editor.Session.Document.Snapshot().Data,
			owner.ID,
		)
		if !ok {
			return false
		}
		w.page = songsPage
		w.songs.OpenVoiceGroup(address)
		return true
	case "portrait":
		if owner.ID >= 0 {
			w.page = portraitsPage
			w.portraits.Open(owner.ID)
			return true
		}
	case "itemicon":
		// The icon table lives in the item tab's icon editor, so a root claim on it lands
		// on the tab that shows it.
		w.page = itemsPage
		if owner.ID >= 0 {
			w.records.Open(records.Items, owner.ID)
		}
		return true
	}
	return false
}

func (w *Workspace) openHex(address, length int) {
	if w.Actions.OpenHex != nil {
		w.Actions.OpenHex(address, length)
	}
}

func (w *Workspace) openText(id uint16) {
	w.page = textsPage
	w.texts.Open(id)
}

// OpenScript navigates to a physical entry in a chapter or independent directory.
func (w *Workspace) OpenScript(chapter, site int) {
	w.page = scriptsPage
	w.scripts.Open(chapter, site)
}

func (w *Workspace) openQuoteScript(kind quote.Kind, index, site int) {
	w.page = scriptsPage
	w.scripts.OpenQuote(string(kind), index, site)
}

// Return navigation verifies the native record identity again. Split consumers
// may be browsed independently but cannot select a different canonical table.
func (w *Workspace) openScriptQuote(source string, index, site int) {
	kind := quote.Kind(source)
	for _, table := range w.Editor.Session.Quotes.Tables() {
		if table.Kind != kind || table.Err != nil || index < 0 ||
			index >= len(table.Entries) {
			continue
		}
		draft, err := w.Editor.Session.Quotes.NewDraft(kind)
		if err != nil {
			w.Editor.SetErr(err)
			return
		}
		for _, field := range draft.Fields() {
			if field.ID == quote.Script &&
				table.Entries[index].Address+field.Offset == site {
				w.OpenQuote(kind, index)
				return
			}
		}
	}
	w.Editor.SetErr(quote.ErrReferences)
}

// OpenPortrait navigates to the resource table referenced by a record.
func (w *Workspace) OpenPortrait(
	id int,
) {
	w.page = portraitsPage
	w.portraits.Open(id)
}

func (w *Workspace) openMapChange(chapter, id int) {
	w.records.OpenMapChange(chapter, id)
}

func (w *Workspace) openDeployment(chapter, site int) {
	w.records.OpenDeployment(chapter, site)
}

// UsesTextHistory includes native dialogs, whose fields own their text history.
func (w *Workspace) UsesTextHistory() bool {
	return w.Editor.TextFocused || w.Editor.Busy
}

func (w *Workspace) View(c *ui.Context) {
	c.SetZoom(float32(w.ZoomPercent()) / 100)
	w.zoomShortcuts(c)
	state := w.Editor
	state.HistoryClaim = editor.HistoryClaimNone
	state.DraftHistory = nil
	state.RailWidth = w.railWidth(c)
	components.ApplyTheme(c)
	recordTab := -1
	if state.Session != nil {
		recordTab = slices.Index(records.Kinds, records.Kind(w.page))
	}
	fullHeight := w.sidebarFullHeight(c)
	header := func(embedded bool) {
		components.Header(c, state, components.HeaderActions{
			Embedded: embedded,
			Leading: func() {
				if !embedded {
					w.railToggleButton(c)
				}
				w.historyButtons(c)
			},
			Breadcrumbs: func() {
				w.headerBreadcrumbs(c, recordTab)
			},
			Save: w.Actions.Save,
			Run:  w.Actions.Run,
			Controls: func() {
				w.settingsControl(c)
			},
		})
	}
	stage := func(embedded bool) {
		ui.Column(c.Key("workspace-stage")).
			Fill().
			MinWidth(0).
			MinHeight(0).
			Children(func() {
				header(embedded)
				components.ErrorBanner(c, state)
				components.ExternalChangeBanner(
					c,
					state,
					w.Actions.Reload,
				)
				ui.Column(c.Key(w.page)).
					Grow(1).
					MinHeight(0).
					Role(ui.RoleRegion).
					Label(locales.Label(string(w.page))).
					Children(func() {
						w.editorPage(c, recordTab)
					})
				w.syncNavigation(c, recordTab)
				if recordTab >= 0 {
					w.records.Footer(c)
				}
			})
	}
	if fullHeight && !w.railIsCompact(c) {
		ui.Split(
			c.Key("workspace-split"),
			&w.railSize,
			func() {
				w.navigation(c, true, true)
			},
			func() {
				stage(true)
			},
		).
			Fill().
			SplitReset(railExpandedWidth).
			OnChange(func() {
				w.railSize = w.clampRailSize(c, w.railSize)
				w.railPreferred = w.railSize
			})
	} else if fullHeight {
		ui.Row(c.Key("workspace-shell")).
			Fill().
			AlignItems(ui.Stretch).
			Children(func() {
				w.navigation(c, true, false)
				ui.Column(c.Key("workspace-main")).
					Grow(1).
					MinWidth(0).
					MinHeight(0).
					Children(func() {
						stage(true)
					})
			})
	} else {
		ui.Column(c).Fill().Children(func() {
			header(false)
			components.ErrorBanner(c, state)
			if state.Session == nil {
				w.empty(c)
				return
			}
			components.ExternalChangeBanner(c, state, w.Actions.Reload)
			ui.Row(c.Key("workspace-body")).
				Grow(1).
				MinHeight(0).
				AlignItems(ui.Stretch).
				Children(func() {
					w.navigation(c, false, false)
					ui.Column(c.Key("workspace-stage")).
						Grow(1).
						MinWidth(0).
						MinHeight(0).
						Children(func() {
							ui.Column(c.Key(w.page)).
								Grow(1).
								MinHeight(0).
								Role(ui.RoleRegion).
								Label(locales.Label(string(w.page))).
								Children(func() {
									w.editorPage(c, recordTab)
								})
							w.syncNavigation(c, recordTab)
							if recordTab >= 0 {
								w.records.Footer(c)
							}
						})
				})
		})
	}
	// Pages and popovers are built; settle history routing once so the menu
	// snapshot and the shortcuts below consume the same result.
	state.ResolveHistoryFocus(c.FocusTakesText())
	history := state.History()
	context := struct {
		text    bool
		draft   bool
		undo    bool
		redo    bool
		busy    bool
		session bool
		zoom    int
		back    bool
		forward bool
	}{
		text:    w.UsesTextHistory(),
		draft:   state.DraftHistory != nil,
		undo:    history.Undo != nil,
		redo:    history.Redo != nil,
		busy:    state.Busy,
		session: state.Session != nil,
		zoom:    w.ZoomPercent(),
		back:    w.CanGoBack(),
		forward: w.CanGoForward(),
	}
	if context != w.menuState {
		w.menuState = context
		if w.Actions.MenuStateChanged != nil {
			w.Actions.MenuStateChanged()
		}
	}
	if state.Busy {
		return
	}
	if !state.TextFocused {
		c.OnShortcut(ui.Cmd, ui.KeyZ, state.Undo)
		c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyZ, state.Redo)
	}
	if c.Shortcut(ui.Cmd, ui.KeyO) && w.Actions.Open != nil {
		w.Actions.Open()
	}
	if state.Session != nil {
		c.OnShortcut(ui.Cmd, ui.KeyBackslash, func() {
			w.toggleRail(c)
		})
		c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, w.GoBack)
		c.OnShortcut(ui.Cmd, ui.KeyBracketRight, w.GoForward)
		if !state.TextFocused {
			c.OnShortcut(ui.Alt, ui.KeyLeft, w.GoBack)
			c.OnShortcut(ui.Alt, ui.KeyRight, w.GoForward)
		}
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) && state.Session != nil &&
		w.Actions.Save != nil {
		w.Actions.Save(false)
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyS) && state.Session != nil &&
		w.Actions.Save != nil {
		w.Actions.Save(true)
	}
}
