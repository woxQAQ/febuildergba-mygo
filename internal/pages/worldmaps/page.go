// Package worldmaps owns drafts and navigation for native world-map nodes and routes.
package worldmaps

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/shop"
	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type valueInput struct {
	text    string
	invalid bool
}

type nodeState struct {
	draft      *worldmap.Draft
	plan       *worldmap.Plan
	err        error
	inputs     map[worldmap.Field]*valueInput
	name       components.TextReferenceState
	eventsOpen bool
	review     components.DraftReview
	focus      ui.Handle
}

func (s *nodeState) invalid() bool {
	for _, field := range s.inputs {
		if field.invalid {
			return true
		}
	}
	return false
}

type Page struct {
	state             *editor.State
	openRecord        func(records.Kind, int)
	openText          func(uint16)
	openShop          func(shop.Key)
	openScript        func(int, int)
	sidebar           components.Sidebar
	query             string
	selected          int
	list              ui.ListState
	rows              []worldmap.Node
	drafts            map[int]*nodeState
	tab               int
	nodeCanvas        nodeCanvas
	routes            routePage
	imagesOpen        bool
	imageFiles        ui.Handle
	backgroundTone    int
	backgrounds       [2]*backgroundState
	importBackground  func(*worldmap.Background, func(*worldmap.BackgroundDraft, error))
	exportBackground  func(*worldmap.Background)
	roadTileset       *roadTilesetState
	importRoadTileset func(*worldmap.RoadTileset, func(*worldmap.RoadTilesetDraft, error))
	exportRoadTileset func(*worldmap.RoadTileset)
}

func New(
	state *editor.State,
	record func(records.Kind, int),
	text func(uint16),
	stock func(shop.Key),
) *Page {
	return &Page{
		state: state,
		backgrounds: [2]*backgroundState{
			{},
			{},
		},
		roadTileset: &roadTilesetState{},
		openRecord:  record,
		openText:    text,
		openShop:    stock,
		selected:    -1,
		drafts:      make(map[int]*nodeState),
		nodeCanvas: nodeCanvas{
			zoom: 1,
		},
		routes: routePage{
			selected:   -1,
			nodeFilter: -1,
			drafts:     make(map[int]*routeState),
			canvas: routeCanvas{
				zoom: 1,
			},
		},
	}
}

func (p *Page) Reset() {
	sidebar, openScript := p.sidebar, p.openScript
	importBackground, exportBackground := p.importBackground, p.exportBackground
	importRoadTileset, exportRoadTileset := p.importRoadTileset, p.exportRoadTileset
	*p = *New(p.state, p.openRecord, p.openText, p.openShop)
	p.sidebar, p.openScript = sidebar, openScript
	p.importBackground, p.exportBackground = importBackground, exportBackground
	p.importRoadTileset, p.exportRoadTileset = importRoadTileset, exportRoadTileset
}

// Deactivate ends placement and pending file requests while retaining reviews.
func (p *Page) Deactivate() {
	p.nodeCanvas.placing = false
	p.cancelImageImports()
}

func (p *Page) cancelBackgroundImports() {
	for _, background := range p.backgrounds {
		background.request = nil
	}
}

func (p *Page) cancelImageImports() {
	p.cancelBackgroundImports()
	p.roadTileset.request = nil
}

func (p *Page) Open(id int) {
	if p.tab != 0 {
		p.cancelImageImports()
	}
	p.tab = 0
	p.query = ""
	if p.refresh() != nil {
		return
	}
	for index, node := range p.rows {
		if node.ID == id {
			p.selected = index
			p.list.ScrollTo(index, ui.Center)
			return
		}
	}
}

// NavState reports the active world-map tab and selected node or route for
// workspace breadcrumbs and Back/Forward history.
func (p *Page) NavState() components.NavState {
	switch p.tab {
	case 1:
		crumbs := []components.NavCrumb{
			{
				Label: locales.WorldmapRoutes(),
			},
		}
		if p.routes.selected >= 0 && p.routes.selected < len(p.routes.rows) {
			route := p.routes.rows[p.routes.selected]
			routeID := route.ID
			crumbs = append(crumbs, components.NavCrumb{
				Label: p.routeCaption(route),
			})
			return components.NavState{
				Key:    fmt.Sprintf("route/%d", routeID),
				Crumbs: crumbs,
				Restore: func() {
					p.OpenRoute(routeID)
				},
			}
		}
		return components.NavState{
			Key:    "routes",
			Crumbs: crumbs,
			Restore: func() {
				p.tab = 1
			},
		}
	case 2:
		return components.NavState{
			Key: "images",
			Crumbs: []components.NavCrumb{
				{
					Label: locales.WorldmapImagesTab(),
				},
			},
			Restore: func() {
				p.tab = 2
			},
		}
	default:
		crumbs := []components.NavCrumb{
			{
				Label: locales.WorldmapNodes(),
			},
		}
		if p.selected >= 0 && p.selected < len(p.rows) {
			node := p.rows[p.selected]
			nodeID := node.ID
			crumbs = append(crumbs, components.NavCrumb{
				Label: p.caption(node),
			})
			return components.NavState{
				Key:    fmt.Sprintf("node/%d", nodeID),
				Crumbs: crumbs,
				Restore: func() {
					p.Open(nodeID)
				},
			}
		}
		return components.NavState{
			Key:    "nodes",
			Crumbs: crumbs,
			Restore: func() {
				p.tab = 0
			},
		}
	}
}

func (p *Page) caption(node worldmap.Node) string {
	name, _ := p.state.Session.Texts.Value(node.Name)
	return fmt.Sprintf(
		"%02X · %s",
		node.ID,
		strings.Join(strings.Fields(name.Plain), " "),
	)
}

func (p *Page) refresh() error {
	selected := -1
	if p.selected >= 0 && p.selected < len(p.rows) {
		selected = p.rows[p.selected].ID
	}
	nodes, err := p.state.Session.WorldMap.Nodes()
	p.rows = nil
	query := strings.ToLower(strings.TrimSpace(p.query))
	id, idErr := strconv.ParseUint(strings.TrimPrefix(query, "0x"), 16, 8)
	for _, node := range nodes {
		if query == "" ||
			strings.Contains(strings.ToLower(p.caption(node)), query) ||
			idErr == nil && int(id) == node.ID {
			p.rows = append(p.rows, node)
		}
	}
	p.selected = -1
	for index, node := range p.rows {
		if node.ID == selected {
			p.selected = index
			break
		}
	}
	if p.selected < 0 && len(p.rows) > 0 {
		p.selected = 0
	}
	return err
}

func (p *Page) View(c *ui.Context) {
	ui.Column(c.Key("worldmap")).Grow(1).MinHeight(0).Children(func() {
		ui.Tabs(
			c.Key("mode"),
			&p.tab,
			locales.WorldmapNodes(),
			locales.WorldmapRoutes(),
			locales.WorldmapImagesTab(),
		).
			Shrink(0).
			Disabled(p.state.Busy).
			OnChange(p.cancelImageImports)
		switch p.tab {
		case 1:
			p.nodeCanvas.placing = false
			p.viewRoutes(c)
		case 2:
			p.nodeCanvas.placing = false
			p.activateRoute(nil)
			p.viewImages(c)
		default:
			p.activateRoute(nil)
			p.viewNodes(c)
		}
	})
}

func (p *Page) viewNodes(c *ui.Context) {
	if !p.state.Session.WorldMap.Available() {
		ui.Text(c, locales.WorldmapUnavailable()).Padding(16)
		return
	}
	err := p.refresh()
	p.sidebar.Render(c, p.state, components.SidebarCompact, func() {
		ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
			components.TextDraft(
				p.state,
				ui.SearchField(c.Key("search"), &p.query).
					Label(locales.WorldmapSearch()).
					Placeholder(locales.WorldmapSearch()).
					Disabled(p.state.Busy).
					OnChange(func() {
						p.list = ui.ListState{}
					}),
			)
			p.list.Selected = &p.selected
			p.list.Key = func(index int) any {
				return p.rows[index].ID
			}
			ui.Table(c.Key("nodes"), &p.list, []ui.TableColumn{
				{
					ID:    "node",
					Title: locales.WorldmapNodes(),
				},
			}, len(p.rows), func(row, _ int) {
				node := p.rows[row]
				caption := p.caption(node)
				if draft := p.drafts[node.ID]; draft != nil &&
					draft.draft != nil &&
					(draft.draft.Modified() || draft.invalid()) {
					caption += " *"
				}
				ui.Text(c, caption).SingleLine().Tooltip(caption)
			}).
				Grow(1).
				Label(locales.WorldmapNodes()).
				Disabled(p.state.Busy)
			components.RecordCount(c, len(p.rows))
			if err != nil {
				ui.Text(c, components.ErrorText(err)).
					TextColor(c.Theme().Danger)
			}
		})
	}, func() {
		p.detail(c)
	})
}

func (p *Page) draft(id int) *nodeState {
	entry := p.drafts[id]
	if entry != nil && entry.draft != nil &&
		!entry.draft.Current(p.state.Session.WorldMap) &&
		!entry.draft.Modified() &&
		!entry.invalid() {
		entry = nil
	}
	if entry == nil {
		entry = &nodeState{
			inputs: make(map[worldmap.Field]*valueInput),
		}
		entry.draft, entry.err = p.state.Session.WorldMap.NewDraft(id)
		p.drafts[id] = entry
	}
	return entry
}

func (p *Page) detail(c *ui.Context) {
	if p.selected < 0 || p.selected >= len(p.rows) {
		p.nodeCanvas.placing = false
		components.EmptyPane(c, locales.NoResults())
		return
	}
	node := p.rows[p.selected]
	entry := p.draft(node.ID)
	reload := func() {
		if p.state.Busy || p.drafts[node.ID] != entry {
			return
		}
		delete(p.drafts, node.ID)
		p.draft(node.ID).focus.Focus()
	}
	available := components.ContentWidth(c, p.state, p.sidebar.Width(), 32)
	ui.Scroll(c.Key("node-detail")).
		Fill().
		MinWidth(0).
		Padding(16).
		Gap(14).
		Children(func() {
			components.PageHeader(c.Key("node-header"), components.PageHeaderOptions{
				Title: p.caption(node),
				Help: strings.Join([]string{
					locales.WorldmapScope(),
					locales.WorldmapNodeMapHelp(),
					locales.WorldmapChapterHelp(),
					locales.WorldmapNextHelp(),
				}, "\n\n"),
				Actions: func() {
					p.connectedRoutes(c, node.ID)
				},
			})
			if entry.draft == nil {
				components.InlineError(c, entry.err)
				ui.Button(c, locales.QuoteReload()).
					Bind(&entry.focus).
					Disabled(p.state.Busy).
					OnClick(reload)
				return
			}
			e := p.state.Session.WorldMap
			stale := !entry.draft.Current(e)
			disabled := p.state.Busy || stale
			if stale && entry.plan == nil {
				components.StaleBanner(
					c.Key("stale"),
					locales.WorldmapStale(),
				)
			}
			if entry.draft.Modified() || entry.invalid() || stale {
				entry.review.Render(
					c,
					p.state,
					components.DraftReviewActions{
						PreviewLabel: locales.WorldmapPreview(),
						Reviewed:     entry.plan != nil,
						Stale:        stale,
						CanPreview: !entry.invalid() &&
							entry.draft.Modified(),
						Preview: func() bool {
							if p.drafts[node.ID] != entry ||
								!entry.draft.Current(
									p.state.Session.WorldMap,
								) {
								return false
							}
							entry.plan, entry.err = p.state.Session.WorldMap.Plan(
								entry.draft,
							)
							p.state.Report("editor.operation", entry.err)
							return entry.plan != nil
						},
						Edit: func() {
							if p.drafts[node.ID] == entry &&
								entry.draft.Current(
									p.state.Session.WorldMap,
								) {
								entry.plan = nil
								entry.focus.Focus()
							}
						},
						Reload: reload,
					},
				)
			}
			if entry.invalid() {
				ui.Text(c, locales.SupportInvalidInput()).
					FontSize(components.FontCaption).
					TextColor(c.Theme().Danger)
			}
			components.InlineError(c, entry.err)
			if entry.plan != nil {
				p.preview(c, entry, reload)
			}
			components.SplitPane(
				c.Key("node-workspace"),
				available,
				components.SplitPaneOptions{
					Breakpoint:        840,
					PrimaryRatio:      0.48,
					PrimaryMinWidth:   360,
					PrimaryMaxWidth:   560,
					SecondaryMinWidth: 380,
					Gap:               20,
				},
				func(mapWidth float32) {
					p.nodeMap(c, entry, mapWidth)
				},
				func(_ float32) {
					ui.Column(c.Key(entry)).WidthPercent(100).MinWidth(0).Gap(14).Children(func() {
						value := entry.draft.Node()
						ui.Column(c.Key("identity-pos")).Gap(10).Children(func() {
							components.FieldCell(c.Key("name"), locales.WorldmapName(), "", func() {
								components.TextReference(
									c,
									p.state,
									&entry.name,
									uint32(value.Name),
									locales.WorldmapName(),
									disabled,
									components.TextReferenceActions{
										Choose: func(id uint16) {
											entry.plan = nil
											entry.err = entry.draft.Set(
												worldmap.Name,
												int(id),
											)
										},
										Open: p.openText,
									},
								)
							})
							p.fields(c, entry, disabled, worldmap.X, worldmap.Y)
						})
						ui.Column(c.Key("chapters-section")).Gap(8).Children(func() {
							components.SectionHeader(
								c,
								locales.WorldmapChapters(),
								"",
								nil,
							)
							p.fields(
								c,
								entry,
								disabled,
								worldmap.EirikaChapter,
								worldmap.EphraimChapter,
							)
						})
						ui.Column(c.Key("destinations-section")).Gap(8).Children(func() {
							components.SectionHeader(
								c,
								locales.WorldmapDestinations(),
								"",
								nil,
							)
							p.fields(
								c,
								entry,
								disabled,
								worldmap.EirikaNext,
								worldmap.EphraimNext,
								worldmap.BranchFlag,
							)
							p.fields(
								c,
								entry,
								disabled,
								worldmap.EirikaAlternate,
								worldmap.EphraimAlternate,
							)
						})
						ui.Column(c.Key("rules")).Gap(8).Children(func() {
							components.SectionHeader(
								c,
								locales.WorldmapOtherRules(),
								"",
								nil,
							)
							p.fields(
								c,
								entry,
								disabled,
								worldmap.UnclearedIcon,
								worldmap.ClearedIcon,
								worldmap.Placement,
								worldmap.Encounters,
								worldmap.ShipTravel,
							)
						})
						ui.Column(c.Key("shops-section")).Gap(6).Children(func() {
							components.SectionHeader(
								c,
								locales.WorldmapShopsSection(),
								"",
								nil,
							)
							ui.Row(c.Key("shops")).Wrap().Gap(8).Children(func() {
								for slot, label := range []string{
									locales.ShopArmory(),
									locales.ShopVendor(),
									locales.ShopSecret(),
								} {
									ui.Button(c.Key(slot), label).
										Disabled(p.state.Busy || p.openShop == nil).
										OnClick(func() {
											p.openShop(shop.Key{
												Origin: shop.WorldMap,
												ID:     node.ID,
												Slot:   slot,
											})
										})
								}
							})
						})
						p.relatedEvents(
							c,
							event.ScriptWorldMapNodeTarget,
							node.ID,
							&entry.eventsOpen,
						)
					})
				},
			)
		})
}

func fieldLabel(field worldmap.Field) string {
	labels := [...]string{
		locales.WorldmapName(),
		locales.WorldmapX(),
		locales.WorldmapY(),
		locales.WorldmapEirikaChapter(),
		locales.WorldmapEphraimChapter(),
		locales.WorldmapBranchFlag(),
		locales.WorldmapEirikaNext(),
		locales.WorldmapEphraimNext(),
		locales.WorldmapEirikaAlternate(),
		locales.WorldmapEphraimAlternate(),
		locales.WorldmapClearedIcon(),
		locales.WorldmapUnclearedIcon(),
		locales.WorldmapPlacement(),
		locales.WorldmapEncounters(),
		locales.WorldmapShipTravel(),
	}
	return labels[field]
}

func fieldHelp(field worldmap.Field) string {
	switch field {
	case worldmap.EirikaNext,
		worldmap.EphraimNext,
		worldmap.EirikaAlternate,
		worldmap.EphraimAlternate:
		return locales.WorldmapNextHelp()
	case worldmap.BranchFlag:
		return locales.WorldmapFlagHelp()
	case worldmap.ClearedIcon, worldmap.UnclearedIcon:
		return locales.WorldmapIconHelp()
	case worldmap.Placement:
		return locales.WorldmapPlacementHelp()
	case worldmap.Encounters:
		return locales.WorldmapEncountersHelp()
	case worldmap.ShipTravel:
		return locales.WorldmapShipHelp()
	case worldmap.X, worldmap.Y:
		return locales.WorldmapPositionHelp()
	default:
		return locales.WorldmapChapterHelp()
	}
}

func fieldWidth(field worldmap.Field) float32 {
	switch field {
	case worldmap.X, worldmap.Y, worldmap.UnclearedIcon, worldmap.ClearedIcon:
		return components.CompactFieldWidth
	case worldmap.BranchFlag:
		return 116
	case worldmap.Placement, worldmap.Encounters:
		return 184
	default:
		return components.EntityFieldWidth
	}
}

func (p *Page) optionFor(field worldmap.Field, value int) string {
	prefix := fmt.Sprintf("0x%02X · ", value)
	if value < 0 {
		prefix = fmt.Sprintf("%d · ", value)
	}
	for _, option := range p.options(field) {
		if strings.HasPrefix(option, prefix) {
			return option
		}
	}
	return strconv.Itoa(value)
}

func (p *Page) fields(
	c *ui.Context,
	entry *nodeState,
	disabled bool,
	fields ...worldmap.Field,
) {
	components.FieldFlow(c.Key(fields[0])).Children(func() {
		for _, field := range fields {
			label := fieldLabel(field)
			value := entry.draft.Node().Value(field)
			if field == worldmap.ShipTravel {
				ui.Box(c.Key(field)).
					Padding(0, 0, 4, 0).
					Children(func() {
						checked := value != 0
						ui.Checkbox(c.Key("ship"), &checked, label).
							Tooltip(fieldHelp(field)).
							Disabled(disabled).
							OnClick(func() {
								entry.plan, entry.err = nil, nil
								next := 0
								if checked {
									next = 1
								}
								entry.err = entry.draft.Set(field, next)
							})
					})
				continue
			}
			cell := components.FieldCell(c.Key(field), label, fieldHelp(field), func() {
				inputState := entry.inputs[field]
				if inputState == nil {
					inputState = &valueInput{
						text: p.optionFor(field, value),
					}
					entry.inputs[field] = inputState
				}
				options := p.options(field)
				if field == worldmap.Placement || field == worldmap.Encounters {
					p.enumSelectField(c, entry, field, label, value, disabled)
					return
				}
				ui.Row(c.Key("reference")).
					Gap(4).
					AlignItems(ui.Center).
					Children(func() {
						var control ui.Element
						if len(options) > 0 {
							control = ui.Autocomplete(
								c.Key("value"),
								&inputState.text,
								options,
							)
						} else {
							control = ui.TextInput(c.Key("value"), &inputState.text).
								TextAlign(ui.End)
						}
						control.Grow(1).MinWidth(0)
						if field == worldmap.X {
							control.Bind(&entry.focus)
						}
						components.TextDraft(
							p.state,
							control.Label(label).Tooltip(fieldHelp(field)).
								FontFeatures("tnum").
								Disabled(disabled).OnChange(func() {
								entry.plan, entry.err = nil, nil
								text, _, _ := strings.Cut(
									inputState.text,
									" · ",
								)
								parsed, err := input.ParseInteger(text)
								minimum, maximum := field.Bounds()
								inputState.invalid = err != nil ||
									parsed < int64(minimum) ||
									parsed > int64(maximum)
								if !inputState.invalid {
									inputState.invalid = entry.draft.Set(
										field,
										int(parsed),
									) != nil
								}
							}),
						)
						if inputState.invalid {
							minimum, maximum := field.Bounds()
							control.Error(
								fmt.Sprintf("%d…%d", minimum, maximum),
							)
						}
						if field == worldmap.EirikaChapter ||
							field == worldmap.EphraimChapter {
							components.ReferenceLink(
								c,
								locales.OpenReference(
									fmt.Sprintf("%s %02X", label, value),
								),
								p.state.Busy || inputState.invalid || p.openRecord == nil ||
									!p.chapterExists(value),
								func() {
									p.openRecord(records.Chapters, value)
								},
							)
						} else if field >= worldmap.EirikaNext &&
							field <= worldmap.EphraimAlternate {
							components.ReferenceLink(
								c,
								locales.OpenReference(
									fmt.Sprintf("%s %02X", label, value),
								),
								p.state.Busy || inputState.invalid || value < 0 ||
									value >= worldmap.NodeCount,
								func() {
									p.Open(value)
								},
							)
						}
					})
			})
			w := fieldWidth(field)
			if w >= components.EntityFieldWidth {
				cell.Basis(w).Grow(1).MaxWidth(components.EntityFieldMaxWidth).MaxWidthPercent(100)
			} else {
				cell.Width(w).MaxWidthPercent(100)
			}
		}
	})
}

func (p *Page) chapterExists(id int) bool {
	if table := p.state.Session.Records.Table(
		records.Chapters,
	); table != nil &&
		table.Err == nil {
		for _, row := range table.Rows {
			if row.ID == id {
				return true
			}
		}
	}
	return false
}

func (p *Page) options(field worldmap.Field) []string {
	var options []string
	if field == worldmap.EirikaChapter || field == worldmap.EphraimChapter {
		if table := p.state.Session.Records.Table(
			records.Chapters,
		); table != nil &&
			table.Err == nil {
			for _, row := range table.Rows {
				options = append(
					options,
					fmt.Sprintf("0x%02X · %s", row.ID, row.Name),
				)
			}
		}
	} else if field >= worldmap.EirikaNext && field <= worldmap.EphraimAlternate {
		options = append(options, "-1 · "+locales.WorldmapNoNext())
		nodes, _ := p.state.Session.WorldMap.Nodes()
		for _, node := range nodes {
			name, _ := p.state.Session.Texts.Value(node.Name)
			options = append(
				options,
				fmt.Sprintf(
					"0x%02X · %s",
					node.ID,
					strings.Join(strings.Fields(name.Plain), " "),
				),
			)
		}
	}
	return options
}

func (p *Page) enumSelectField(
	c *ui.Context,
	entry *nodeState,
	field worldmap.Field,
	label string,
	value int,
	disabled bool,
) {
	type enumOpt struct {
		val   int
		label string
	}
	var opts []enumOpt
	if field == worldmap.Placement {
		opts = []enumOpt{
			{0, "0 · " + locales.WorldmapPlacement0()},
			{1, "1 · " + locales.WorldmapPlacement1()},
			{2, "2 · " + locales.WorldmapPlacement2()},
			{3, "3 · " + locales.WorldmapPlacement3()},
		}
	} else {
		opts = []enumOpt{
			{1, "1 · " + locales.WorldmapEncounters1()},
			{2, "2 · " + locales.WorldmapEncounters2()},
			{3, "3 · " + locales.WorldmapEncounters3()},
		}
	}
	labels := make([]string, 0, len(opts)+1)
	selected := fmt.Sprintf("%d", value)
	found := false
	for _, opt := range opts {
		labels = append(labels, opt.label)
		if opt.val == value {
			selected = opt.label
			found = true
		}
	}
	if !found {
		labels = append(labels, selected)
	}
	inputState := entry.inputs[field]
	if inputState == nil {
		inputState = &valueInput{
			text: selected,
		}
		entry.inputs[field] = inputState
	}
	inputState.text = selected
	ui.Select(c.Key("enum"), &inputState.text, labels).
		Label(label).
		Tooltip(fieldHelp(field)).
		Disabled(disabled).
		OnChange(func() {
			entry.plan, entry.err = nil, nil
			text, _, _ := strings.Cut(inputState.text, " · ")
			parsed, err := input.ParseInteger(text)
			if err != nil {
				inputState.invalid = true
				return
			}
			inputState.invalid = entry.draft.Set(field, int(parsed)) != nil
		})
}

func (p *Page) preview(c *ui.Context, entry *nodeState, reload func()) {
	plan := entry.plan
	components.ReviewSurface(c.Key("preview")).Children(func() {
		ui.Text(c, locales.WorldmapApplyHelp()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		for _, change := range plan.Changes() {
			ui.Textf(
				c,
				"%s: %d → %d",
				fieldLabel(change.Field),
				change.Before,
				change.After,
			).FontSize(components.FontCaption)
		}
		ui.PrimaryButton(c, locales.WorldmapApply()).
			AlignSelf(ui.Start).
			Disabled(p.state.Busy || entry.invalid() || !plan.Current(p.state.Session.WorldMap)).
			OnClick(func() {
				if p.state.Busy || entry.plan != plan ||
					!plan.Current(p.state.Session.WorldMap) {
					return
				}
				entry.err = p.state.Edit(
					func() error {
						return p.state.Session.WorldMap.Apply(plan)
					},
				)
				if entry.err == nil {
					entry.plan = nil
					p.state.HistoryEpoch++
					reload()
				}
			})
	})
}
