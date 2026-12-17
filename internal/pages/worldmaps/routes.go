package worldmaps

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type (
	pointInput struct {
		values [3]valueInput
	}
	routeState struct {
		draft      *worldmap.RouteDraft
		plan       *worldmap.RoutePlan
		err        error
		nodes      [2]valueInput
		points     []*pointInput
		selected   int
		placing    bool
		road       roadPainter
		eventsOpen bool
		review     components.DraftReview
		focus      ui.Element
	}
)

func (s *routeState) invalid() bool {
	for _, v := range s.nodes {
		if v.invalid {
			return true
		}
	}
	for _, p := range s.points {
		for _, v := range p.values {
			if v.invalid {
				return true
			}
		}
	}
	return false
}

func newPointInput(point worldmap.MovementPoint) *pointInput {
	return &pointInput{
		values: [3]valueInput{
			{
				text: strconv.Itoa(point.Progress),
			},
			{
				text: strconv.Itoa(point.X),
			},
			{
				text: strconv.Itoa(point.Y),
			},
		},
	}
}

func (s *routeState) syncPoints() {
	s.plan, s.err = nil, nil
	points := make([]worldmap.MovementPoint, len(s.points))
	valid := true
	for i, p := range s.points {
		var values [3]int
		for j := range p.values {
			value, err := input.ParseInteger(p.values[j].text)
			low, high := int64(-32768), int64(32767)
			if j == 0 {
				low, high = 1, worldmap.MovementEnd-1
			}
			p.values[j].invalid = err != nil || value < low || value > high
			valid = valid && !p.values[j].invalid
			values[j] = int(value)
		}
		points[i] = worldmap.MovementPoint{
			Progress: values[0],
			X:        values[1],
			Y:        values[2],
		}
	}
	if valid {
		s.err = s.draft.SetPoints(points)
	}
}

type routePage struct {
	query      string
	selected   int
	nodeFilter int
	rows       []worldmap.Route
	list       binding.Cursor
	drafts     map[int]*routeState
	canvas     routeCanvas
	active     *routeState
}

func (p *Page) OpenRoute(id int) {
	p.tab = 1
	routes, err := p.state.Session.WorldMap.Routes()
	if err != nil || id < 0 || id >= len(routes) {
		return
	}
	p.routes.query = ""
	p.routes.nodeFilter = -1
	p.routes.rows = routes
	p.routes.selected = id
	p.routes.list.ScrollTo(id, style.Center)
}

func (p *Page) routeCaption(route worldmap.Route) string {
	return fmt.Sprintf(
		"%02X · %s ↔ %s",
		route.ID,
		p.nodeCaption(route.Nodes[0]),
		p.nodeCaption(route.Nodes[1]),
	)
}

func (p *Page) nodeCaption(id int) string {
	nodes, _ := p.state.Session.WorldMap.Nodes()
	if id >= 0 && id < len(nodes) {
		return p.caption(nodes[id])
	}
	return fmt.Sprintf("%02X", id)
}

func (p *Page) connectedRoutes(id int) {
	ui.Button(locales.WorldmapConnectedRoutes()).Key("connected-routes").
		Style(style.AlignSelf(style.Start)).
		Disabled(p.state.Busy || !p.state.Session.WorldMap.RoutesAvailable()).
		OnClick(binding.Action(func() {
			p.tab = 1
			p.routes.nodeFilter = id
			p.routes.query = ""
			p.routes.selected = -1
			p.routes.list = binding.Cursor{}
		}))
}

func (p *Page) routeDraft(id int) *routeState {
	s := p.routes.drafts[id]
	if s != nil && s.draft != nil &&
		!s.draft.Current(p.state.Session.WorldMap) &&
		!s.draft.Modified() &&
		!s.invalid() {
		s = nil
	}
	if s == nil {
		s = &routeState{
			selected: -1,
		}
		s.draft, s.err = p.state.Session.WorldMap.NewRouteDraft(id)
		if s.draft != nil {
			r := s.draft.Route()
			for i, n := range r.Nodes {
				s.nodes[i].text = p.optionFor(worldmap.EirikaNext, n)
			}
			for _, point := range r.Points() {
				s.points = append(s.points, newPointInput(point))
			}
		}
		p.routes.drafts[id] = s
	}
	return s
}

func (p *Page) refreshRoutes() error {
	r := &p.routes
	selected := -1
	if r.selected >= 0 && r.selected < len(r.rows) {
		selected = r.rows[r.selected].ID
	}
	routes, err := p.state.Session.WorldMap.Routes()
	r.rows = nil
	query := strings.ToLower(strings.TrimSpace(r.query))
	id, idErr := strconv.ParseUint(strings.TrimPrefix(query, "0x"), 16, 8)
	for _, route := range routes {
		if r.nodeFilter >= 0 && !slices.Contains(route.Nodes[:], r.nodeFilter) {
			continue
		}
		if query == "" ||
			strings.Contains(strings.ToLower(p.routeCaption(route)), query) ||
			idErr == nil && int(id) == route.ID {
			r.rows = append(r.rows, route)
		}
	}
	r.selected = -1
	for i, route := range r.rows {
		if route.ID == selected {
			r.selected = i
		}
	}
	if r.selected < 0 && len(r.rows) > 0 {
		r.selected = 0
	}
	return err
}

func (p *Page) viewRoutes() {
	err := p.refreshRoutes()
	r := &p.routes
	p.sidebar.Render(p.state, components.SidebarCompact, func() {
		ui.Column().
			Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Gap(8)).
			Children(func() {
				components.TextDraft(
					p.state,
					binding.Text(&r.query, ui.SearchField).
						Placeholder(locales.WorldmapRouteSearch()).
						Key("search-routes").
						Label(locales.WorldmapRouteSearch()).
						Disabled(p.state.Busy).
						OnChange(func() {
							r.list = binding.Cursor{}
						}),
				)
				if r.nodeFilter >= 0 {
					ui.Text(p.nodeCaption(r.nodeFilter))
					ui.Button(locales.WorldmapAllRoutes()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							r.nodeFilter = -1
							r.list = binding.Cursor{}
						}))
				}
				r.list.Selected = &r.selected
				r.list.Key = func(index int) any {
					return r.rows[index].ID
				}
				binding.Table(&r.list, []ui.TableColumn{
					{
						ID:    "route",
						Title: locales.WorldmapRoutes(),
					},
				}, len(r.rows), func(row, _ int) {
					route := r.rows[row]
					caption := p.routeCaption(route)
					if entry := r.drafts[route.ID]; entry != nil &&
						entry.draft != nil &&
						(entry.draft.Modified() || entry.invalid()) {
						caption += " *"
					}
					ui.Text(caption).
						Style(style.SingleLine(true)).
						Tooltip(caption)
				}).Key("routes").
					Style(style.Grow(1)).
					Label(locales.WorldmapRoutes()).
					Disabled(p.state.Busy)
				components.RecordCount(len(r.rows))
				if err != nil {
					ui.Text(components.ErrorText(err)).
						Style(style.TextColor(style.Palette.Danger))
				}
			})
	}, func() {
		p.routeDetail()
	})
}

func (p *Page) routeDetail() {
	r := &p.routes
	if r.selected < 0 || r.selected >= len(r.rows) {
		p.activateRoute(nil)
		components.EmptyPane(locales.NoResults())
		return
	}
	current := r.rows[r.selected]
	entry := p.routeDraft(current.ID)
	p.activateRoute(entry)
	reload := func() {
		if p.state.Busy || r.drafts[current.ID] != entry {
			return
		}
		delete(r.drafts, current.ID)
		p.routeDraft(current.ID).focus.Focus()
	}
	available := components.ContentWidth(p.state, p.sidebar.Width(), 32)
	binding.ScrollView(entry).
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.Padding(16), style.Gap(14)).
		Children(func() {
			components.PageHeader(components.PageHeaderOptions{
				Title: p.routeCaption(current),
				Help: strings.Join([]string{
					locales.WorldmapRouteScope(),
					locales.WorldmapControlLines(),
					locales.WorldmapProgressHelp(),
					locales.WorldmapRoadHelp(),
				}, "\n\n"),
			})
			if entry.draft == nil {
				components.InlineError(entry.err)
				ui.Button(locales.DeployReload()).
					Ref(&entry.focus).
					Disabled(p.state.Busy).
					OnClick(binding.Action(reload))
				return
			}
			e := p.state.Session.WorldMap
			stale := !entry.draft.Current(e)
			disabled := p.state.Busy || stale
			if stale && entry.plan == nil {
				components.StaleBanner(
					locales.WorldmapStale(),
				)
			}
			if entry.draft.Modified() || entry.invalid() || stale ||
				entry.plan != nil {
				entry.review.Render(p.state, components.DraftReviewActions{
					PreviewLabel: locales.WorldmapPreviewRoute(),
					Reviewed:     entry.plan != nil,
					Stale:        stale,
					CanPreview:   !entry.invalid() && entry.draft.Modified(),
					Preview: func() bool {
						if r.drafts[current.ID] != entry ||
							!entry.draft.Current(p.state.Session.WorldMap) {
							return false
						}
						entry.plan, entry.err = p.state.Session.WorldMap.PlanRoute(
							entry.draft,
						)
						p.state.Report("editor.operation", entry.err)
						return entry.plan != nil
					},
					Edit: func() {
						if r.drafts[current.ID] == entry &&
							entry.draft.Current(p.state.Session.WorldMap) {
							entry.plan = nil
							entry.focus.Focus()
						}
					},
					Reload: reload,
				})
			}
			components.InlineError(entry.err)
			if entry.invalid() {
				ui.Text(locales.SupportInvalidInput()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
			}
			if entry.plan != nil {
				p.routePreview(entry, reload)
			}
			components.SplitPane(
				available,
				components.SplitPaneOptions{
					Breakpoint:        860,
					PrimaryRatio:      0.52,
					PrimaryMinWidth:   380,
					PrimaryMaxWidth:   580,
					SecondaryMinWidth: 380,
					Gap:               20,
				},
				func(mapWidth float32) {
					ui.Column().Key("road-workspace").
						Ref(&entry.road.history).
						Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(8)).
						Children(func() {
							components.CanvasToolbar(
								func() {
									binding.Segmented(&p.backgroundTone, locales.WorldmapDaytime(), locales.WorldmapDarkened()).
										Key("background-tone").
										Label(locales.WorldmapBackgroundTone()).
										Disabled(p.state.Busy).
										OnChange(p.cancelBackgroundImports)
								},
								func() {
									p.roadToolButtons(entry, disabled)
								},
								func() {
									p.roadHistory(entry, disabled)
								},
								func() {
									binding.Segmented(&p.routes.canvas.zoom, "50%", "100%", "200%").
										Key("zoom").
										Label(locales.MapZoom())
								},
							)
							if !stale {
								p.routeMap(entry, mapWidth, disabled)
							}
							p.roadBrushPanel(entry, disabled)
						})
				},
				func(inspectorWidth float32) {
					ui.Column().Key("route-inspector").
						Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(16)).
						Children(func() {
							p.routeEndpoints(entry, disabled)
							p.movementPoints(entry, inspectorWidth, disabled)
							p.relatedEvents(
								event.ScriptWorldMapRouteTarget,
								current.ID,
								&entry.eventsOpen,
							)
						})
				},
			)
		})
}

func (p *Page) routeEndpoints(
	s *routeState,
	disabled bool,
) {
	components.FieldFlow().Children(func() {
		for i, label := range []string{locales.WorldmapRouteStart(), locales.WorldmapRouteEnd()} {
			components.FieldCell(label, "", func() {
				options := p.options(worldmap.EirikaNext)[1:]
				ui.Row().Key("reference").
					Style(style.Gap(4), style.Align(style.Center)).
					Children(func() {
						control := binding.Autocomplete(&s.nodes[i].text, options).
							Key("node").
							Style(style.Grow(1), style.MinWidth(0)).
							Label(label).
							Disabled(disabled).
							OnChange(func() {
								s.plan, s.err = nil, nil
								text, _, _ := strings.Cut(
									s.nodes[i].text,
									" · ",
								)
								id, err := input.ParseInteger(text)
								s.nodes[i].invalid = err != nil || id < 0 ||
									id >= worldmap.NodeCount
								if !s.nodes[i].invalid {
									s.err = s.draft.SetNode(i, int(id))
								}
							})
						if i == 0 {
							control.Ref(&s.focus)
						}
						components.TextDraft(p.state, control)
						if s.nodes[i].invalid {
							control.Error(
								fmt.Sprintf("0…%d", worldmap.NodeCount-1),
							)
						}
						id := s.draft.Route().Nodes[i]
						components.ReferenceLink(
							locales.OpenReference(
								fmt.Sprintf("%s %02X", label, id),
							),
							p.state.Busy || s.nodes[i].invalid || id < 0 ||
								id >= worldmap.NodeCount,
							func() {
								p.Open(id)
							},
						)
					})
			}).Style(style.Basis(220)).Style(style.Grow(1)).Style(style.MaxWidth(components.EntityFieldMaxWidth)).Style(style.MaxWidth(style.Percent(100)))
		}
	})
}

func (p *Page) movementPoints(
	s *routeState,
	available float32,
	disabled bool,
) {
	ui.Column().Key("movement").Style(style.Gap(8)).Children(func() {
		components.SectionHeader(
			locales.WorldmapMovement(),
			"",
			func() {
				components.ActionButton(icons.Lucide.Plus(), locales.WorldmapAddPoint()).
					Disabled(disabled || s.invalid() || len(s.points) >= worldmap.MaxMovementPoints).
					OnClick(binding.Action(func() {
						points := s.draft.Route().Points()
						index := len(points)
						if s.selected >= 0 && s.selected < len(points) {
							index = s.selected + 1
						}
						before, after := worldmap.MovementPoint{}, worldmap.MovementPoint{
							Progress: worldmap.MovementEnd,
						}
						nodes, _ := p.state.Session.WorldMap.Nodes()
						route := s.draft.Route()
						if id := route.Nodes[0]; id >= 0 && id < len(nodes) {
							before.X, before.Y = nodes[id].Value(
								worldmap.X,
							), nodes[id].Value(
								worldmap.Y,
							)
						}
						if id := route.Nodes[1]; id >= 0 && id < len(nodes) {
							after.X, after.Y = nodes[id].Value(
								worldmap.X,
							), nodes[id].Value(
								worldmap.Y,
							)
						}
						if index > 0 {
							before = points[index-1]
						}
						if index < len(points) {
							after = points[index]
						}
						if after.Progress-before.Progress < 2 {
							s.err = worldmap.ErrMovement
							return
						}
						point := worldmap.MovementPoint{
							Progress: (before.Progress + after.Progress) / 2,
							X:        (before.X + after.X) / 2,
							Y:        (before.Y + after.Y) / 2,
						}
						s.points = slices.Insert(
							s.points,
							index,
							newPointInput(point),
						)
						s.selected = index
						s.syncPoints()
					}))
				binding.Checkbox(&s.placing, locales.WorldmapPlacePoint()).
					Disabled(disabled || s.selected < 0 || s.invalid()).
					OnChange(func() {
						if s.placing {
							s.road.tool = int(roadInspect)
							s.clearRoadGesture()
						}
					})
			},
		)
		if err := s.draft.Route().MovementErr; err != nil {
			components.InlineError(err)
			return
		}
		if len(s.points) == 0 {
			ui.Text(locales.WorldmapNoPoints()).
				Style(style.TextColor(style.Palette.TextMuted))
		}
		if len(s.points) > 0 {
			columns := []style.Track{
				style.Fixed(32),
				style.Fixed(84),
				style.Fixed(72),
				style.Fixed(72),
				style.Fixed(28),
				style.Fixed(28),
				style.Fixed(28),
			}
			components.FluidMatrix(
				available,
				380,
				392,
				columns,
				func() {
					ui.Box()
					for _, label := range []string{
						locales.WorldmapProgress(),
						locales.WorldmapX(),
						locales.WorldmapY(),
					} {
						ui.Text(label).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.End), style.Padding(0, 6, 0, 6))
					}
					ui.Box()
					ui.Box()
					ui.Box()
					for index, point := range s.points {
						ui.Button(fmt.Sprintf("%d", index+1)).Key(point).
							Label(fmt.Sprintf("%s %d", locales.WorldmapPoint(), index+1)).
							Style(style.FontFeatures("tnum")).
							Selected(s.selected == index).
							Disabled(p.state.Busy).
							OnClick(binding.Action(func() {
								s.selected = index
							}))
						for field, label := range []string{
							locales.WorldmapProgress(),
							locales.WorldmapX(),
							locales.WorldmapY(),
						} {
							control := binding.Text(&point.values[field].text, ui.TextInput).
								Key(struct {
									p *pointInput
									f int
								}{point, field}).
								Label(fmt.Sprintf("%s %d", label, index+1)).
								Style(style.TextAlign(style.End), style.FontFeatures("tnum")).
								Disabled(disabled).
								OnChange(s.syncPoints)
							components.TextDraft(
								p.state,
								control,
							)
							if point.values[field].invalid {
								control.Error(
									locales.SupportInvalidInput(),
								)
							}
						}
						components.ActionButton(
							icons.Lucide.ArrowUp(),
							fmt.Sprintf(
								"%s %d",
								locales.WorldmapMoveUp(),
								index+1,
							),
						).
							Disabled(disabled || index == 0).
							OnClick(binding.Action(func() {
								s.points[index-1], s.points[index] = s.points[index], s.points[index-1]
								s.selected = index - 1
								s.syncPoints()
							}))
						components.ActionButton(
							icons.Lucide.ArrowDown(),
							fmt.Sprintf(
								"%s %d",
								locales.WorldmapMoveDown(),
								index+1,
							),
						).
							Disabled(disabled || index+1 == len(s.points)).
							OnClick(binding.Action(func() {
								s.points[index+1], s.points[index] = s.points[index], s.points[index+1]
								s.selected = index + 1
								s.syncPoints()
							}))
						components.ActionButton(
							icons.Lucide.Trash2(),
							fmt.Sprintf(
								"%s %d",
								locales.WorldmapRemovePoint(),
								index+1,
							),
						).
							Disabled(disabled).
							OnClick(binding.Action(func() {
								s.points = slices.Delete(
									s.points,
									index,
									index+1,
								)
								s.selected = min(
									index,
									len(s.points)-1,
								)
								s.syncPoints()
							}))
					}
				},
			)
		}
	})
}

func formatHexIDs(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("%02X", id)
	}
	return strings.Join(parts, ", ")
}

func (p *Page) routePreview(s *routeState, reload func()) {
	plan := s.plan
	before, after := plan.Before(), plan.After()
	components.ReviewSurface().Children(func() {
		ui.Text(locales.WorldmapApplyRouteHelp()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		ui.Textf(
			"%s: %02X ↔ %02X → %02X ↔ %02X",
			locales.WorldmapRoutes(),
			before.Nodes[0],
			before.Nodes[1],
			after.Nodes[0],
			after.Nodes[1],
		)
		if !slices.Equal(before.Points(), after.Points()) {
			for i, point := range before.Points() {
				ui.Textf("− %d: %d · (%d, %d)", i+1, point.Progress, point.X, point.Y).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
			for i, point := range after.Points() {
				ui.Textf("+ %d: %d · (%d, %d)", i+1, point.Progress, point.X, point.Y).
					Style(style.FontSize(components.FontCaption))
			}
		}
		if appended := plan.Appended(); appended.End > appended.Start {
			ui.Textf("%s: 0x%08X · %d B", locales.WorldmapNewRouteData(), appended.Start, appended.End-appended.Start).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		}
		if shared := plan.Shared(); len(shared) > 0 {
			ui.Textf("%s: %s", locales.WorldmapSharedMovement(), formatHexIDs(shared)).
				Style(style.FontSize(components.FontCaption))
		}
		if changes := plan.RoadChanges(); len(changes) > 0 {
			ui.Textf(
				"%s: %d",
				locales.WorldmapRoadChangedCells(),
				len(changes),
			)
			if shared := plan.RoadShared(); len(shared) > 0 {
				ui.Textf("%s: %s", locales.WorldmapSharedRoad(), formatHexIDs(shared)).
					Style(style.FontSize(components.FontCaption))
			}
		}
		ui.PrimaryButton(locales.WorldmapApplyRoute()).Key("apply-route").
			Style(style.AlignSelf(style.Start)).
			Disabled(p.state.Busy || s.invalid() || !plan.Current(p.state.Session.WorldMap)).
			OnClick(binding.Action(func() {
				if p.state.Busy || s.plan != plan ||
					!plan.Current(p.state.Session.WorldMap) {
					return
				}
				s.err = p.state.ApplyDraft(
					func() error {
						return p.state.Session.WorldMap.ApplyRoute(plan)
					},
				)
				if s.err == nil {
					s.plan = nil

					reload()
				}
			}))
	})
}
