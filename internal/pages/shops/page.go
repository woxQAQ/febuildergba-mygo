// Package shops provides one inventory workflow for chapter and native shop entries.
package shops

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/shop"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/shopview"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type entryState struct {
	entry          shop.Entry
	native         *shop.EntryDraft
	chapter        *event.ConditionDraft
	inventory      *shop.Draft
	originalItems  []shop.Item
	view           shopview.View
	preview        *shop.EntryPlan
	chapterPreview *event.ConditionPlan
	uses           []shop.Reference
	affected       []shop.Reference
	err            error
}

func (entry *entryState) current(s *game.Session) bool {
	if entry.chapter != nil {
		return entry.chapter.Current(s.Events)
	}
	return entry.native != nil && entry.native.Current(s.Shops)
}

func (entry *entryState) modified() bool {
	if entry.chapter != nil {
		return entry.chapter.Modified()
	}
	return entry.native != nil && entry.native.Modified()
}

func (entry *entryState) changed() {
	entry.preview, entry.chapterPreview, entry.uses, entry.affected = nil, nil, nil, nil
}

type Page struct {
	state        *editor.State
	openChapter  func(int, int)
	openNode     func(int)
	sidebar      components.Sidebar
	query        string
	category     int
	selected     int
	sourceChoice string
	showInactive bool
	list         ui.ListState
	rows         []shop.Entry
	all          []shop.Entry
	warnings     []error
	drafts       map[shop.Key]*entryState
}

func New(state *editor.State, openChapter func(int, int)) *Page {
	return &Page{
		state:       state,
		openChapter: openChapter,
		selected:    -1,
		drafts:      make(map[shop.Key]*entryState),
	}
}

func (page *Page) Reset() {
	state, chapter, sidebar, node := page.state, page.openChapter, page.sidebar, page.openNode
	*page = *New(state, chapter)
	page.sidebar, page.openNode = sidebar, node
}

func (page *Page) SetNodeOpener(open func(int)) {
	page.openNode = open
}

// Open reveals even an inactive entry without discarding pending inventory drafts.
func (page *Page) Open(key shop.Key) {
	page.query, page.sourceChoice = "", ""
	page.category, page.selected = int(key.Origin)+1, -1
	page.showInactive = true
	page.list = ui.ListState{}
	page.refresh()
	for index, entry := range page.rows {
		if entry.Key == key {
			page.selected = index
			page.list.ScrollTo(index, ui.Center)
			break
		}
	}
}

// NavState reports the selected shop entry for workspace breadcrumbs and
// Back/Forward history.
func (page *Page) NavState() components.NavState {
	if page.selected < 0 || page.selected >= len(page.rows) {
		return components.NavState{}
	}
	entry := page.rows[page.selected]
	key := entry.Key
	return components.NavState{
		Key: fmt.Sprintf("shop/%d/%d/%d", key.Origin, key.ID, key.Slot),
		Crumbs: []components.NavCrumb{
			{
				Label: shopview.Caption(entry.Reference),
			},
		},
		Restore: func() {
			page.Open(key)
		},
	}
}

func (page *Page) refresh() {
	var selected *shop.Key
	if page.selected >= 0 && page.selected < len(page.rows) {
		key := page.rows[page.selected].Key
		selected = &key
	}
	page.all, page.warnings = page.state.Session.Shops.Entries()
	page.rows = nil
	query := strings.ToLower(strings.TrimSpace(page.query))
	id, idErr := strconv.ParseUint(strings.TrimPrefix(query, "0x"), 16, 16)
	for _, entry := range page.all {
		if page.category > 0 && int(entry.Key.Origin) != page.category-1 {
			continue
		}
		if inactiveWorldMap(entry) && !page.showInactive &&
			!page.pending(entry.Key) {
			continue
		}
		if query == "" ||
			strings.Contains(
				strings.ToLower(shopview.Caption(entry.Reference)),
				query,
			) ||
			idErr == nil && int(id) == entry.Key.ID {
			page.rows = append(page.rows, entry)
		}
	}
	page.selected = -1
	for i, entry := range page.rows {
		if selected != nil && entry.Key == *selected {
			page.selected = i
			break
		}
	}
	if page.selected < 0 && len(page.rows) > 0 {
		page.selected = 0
	}
}

func inactiveWorldMap(entry shop.Entry) bool {
	return entry.Key.Origin == shop.WorldMap && (entry.Null || entry.Empty)
}

func (page *Page) pending(key shop.Key) bool {
	entry := page.drafts[key]
	return entry != nil && (entry.modified() || entry.view.Invalid())
}

func (page *Page) caption(entry shop.Entry) string {
	caption := shopview.Caption(entry.Reference)
	status := ""
	if inactiveWorldMap(entry) {
		status = locales.ShopInactive()
		if entry.Null {
			status = locales.ShopUninitialized()
		}
	}
	if page.pending(entry.Key) {
		status = locales.ShopUnapplied()
	}
	if status != "" {
		return status + " · " + caption
	}
	return caption
}

func (page *Page) View(c *ui.Context) {
	page.refresh()
	page.sidebar.Render(
		c,
		page.state,
		components.SidebarWide,
		func() {
			page.navigation(c)
		},
		func() {
			page.detail(c)
		},
	)
}

func (page *Page) navigation(c *ui.Context) {
	ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
		allCategories := []struct {
			index int
			label string
		}{
			{0, locales.ShopAll()},
			{int(shop.Chapter) + 1, locales.ShopChapter()},
			{int(shop.Preparation) + 1, locales.ShopPreparation()},
			{int(shop.Default) + 1, locales.ShopDefault()},
			{int(shop.WorldMap) + 1, locales.ShopWorldmap()},
		}
		var categories []string
		var categoryIDs []int
		for _, item := range allCategories {
			if item.index != 0 && item.index != page.category &&
				!slices.ContainsFunc(page.all, func(entry shop.Entry) bool {
					return int(entry.Key.Origin)+1 == item.index
				}) {
				continue
			}
			categories = append(categories, item.label)
			categoryIDs = append(categoryIDs, item.index)
		}
		if pos := slices.Index(categoryIDs, page.category); pos >= 0 {
			page.sourceChoice = categories[pos]
		} else if len(categories) > 0 {
			page.category = categoryIDs[0]
			page.sourceChoice = categories[0]
		}
		ui.Select(c.Key("source"), &page.sourceChoice, categories).
			Label(locales.ShopSource()).
			Tooltip(locales.ShopVersionHelp()).
			Disabled(page.state.Busy).
			OnChange(func() {
				if pos := slices.Index(categories, page.sourceChoice); pos >= 0 {
					page.category = categoryIDs[pos]
				}
				page.selected = -1
				page.list = ui.ListState{}
			})
		components.TextDraft(
			page.state,
			ui.SearchField(c.Key("search"), &page.query).
				Label(locales.ShopSearch()).
				Placeholder(locales.ShopSearch()).Disabled(page.state.Busy).
				OnChange(func() {
					page.list = ui.ListState{}
				}),
		)
		if (page.category == 0 || page.category == int(shop.WorldMap)+1) &&
			slices.ContainsFunc(
				page.all,
				func(entry shop.Entry) bool {
					return entry.Key.Origin == shop.WorldMap
				},
			) {
			ui.Checkbox(c.Key("show-inactive"), &page.showInactive, locales.ShopShowInactive()).
				Disabled(page.state.Busy).
				OnChange(func() {
					page.list = ui.ListState{}
				})
		}
		page.list.Selected = &page.selected
		page.list.Key = func(index int) any {
			return page.rows[index].Key
		}
		ui.Table(c, &page.list, []ui.TableColumn{
			{
				ID:    "shop",
				Title: locales.ShopEntries(),
			},
		}, len(page.rows), func(row, _ int) {
			entry := page.rows[row]
			caption := page.caption(entry)
			ui.Text(c, caption).SingleLine().Tooltip(caption)
		}).
			Grow(1).
			Label(locales.ShopEntries()).
			Disabled(page.state.Busy)
		if len(page.rows) == 0 {
			ui.Text(c, locales.ShopNoEntries()).TextColor(c.Theme().TextMuted)
		}
		components.RecordCount(c, len(page.rows))
		if len(page.warnings) > 0 {
			ui.Textf(c, "%s: %d", locales.ShopIncomplete(), len(page.warnings)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted).
				Tooltip(page.warnings[0].Error())
		}
	})
}

func (page *Page) draft(source shop.Entry) *entryState {
	s := page.state.Session
	entry := page.drafts[source.Key]
	if entry != nil && !entry.current(s) && !entry.modified() &&
		!entry.view.Invalid() {
		entry = nil
	}
	if entry == nil {
		entry = &entryState{
			entry: source,
		}
		if source.Key.Origin == shop.Chapter {
			entry.chapter, entry.err = s.Events.NewConditions(
				source.Key.ID,
				event.LocationEvents,
			)
			if entry.err == nil {
				entry.inventory, entry.err = entry.chapter.Shop(source.Key.Slot)
			}
		} else {
			entry.native, entry.err = s.Shops.NewDraft(source.Key)
			if entry.err == nil {
				entry.inventory = entry.native.Inventory()
			}
		}
		if entry.inventory != nil {
			entry.originalItems = slices.Clone(entry.inventory.Items())
		}
		page.drafts[source.Key] = entry
	}
	return entry
}

func (page *Page) detail(c *ui.Context) {
	if page.selected < 0 || page.selected >= len(page.rows) {
		components.EmptyPane(c, locales.ShopNoEntries())
		return
	}
	entry := page.draft(page.rows[page.selected])
	help := ""
	switch entry.entry.Key.Origin {
	case shop.Default:
		help = locales.ShopDefaultHelp()
	case shop.WorldMap:
		help = locales.ShopWorldmapHelp()
	}
	stale := !entry.current(page.state.Session)
	available := components.ContentWidth(c, page.state, page.sidebar.Width(), 32)
	ui.Scroll(c.Key(entry)).Fill().Padding(16).Children(func() {
		components.FormMeasure(c, available, 740).Gap(12).Children(func() {
			components.PageHeader(c.Key("shop-header"), components.PageHeaderOptions{
				Title: shopview.Caption(entry.entry.Reference),
				Help:  help,
				Actions: func() {
					if entry.entry.Key.Origin == shop.WorldMap &&
						page.openNode != nil {
						ui.Button(c, locales.WorldmapOpenNode()).
							Disabled(page.state.Busy).
							OnClick(func() {
								page.openNode(entry.entry.Key.ID)
							})
					}
					if entry.entry.Key.Origin == shop.Chapter {
						ui.Button(c, locales.ShopOpenChapter()).
							Disabled(page.state.Busy).
							OnClick(func() {
								page.openChapter(
									entry.entry.Key.ID,
									entry.entry.Key.Slot,
								)
							})
					} else if entry.native != nil {
						label := locales.ShopClear()
						if entry.inventory == nil {
							label = locales.ShopInitialize()
						} else if entry.entry.Key.Origin == shop.WorldMap {
							label = locales.ShopClose()
						}
						closed := entry.entry.Key.Origin == shop.WorldMap &&
							entry.inventory != nil && entry.inventory.WorldMapHidden()
						ui.Button(c, label).
							Disabled(page.state.Busy || stale || closed).
							OnClick(func() {
								entry.native.Clear()
								entry.inventory = entry.native.Inventory()
								entry.changed()
							})
					}
				},
			})
			if entry.entry.UsesDefault {
				components.NoticeBanner(
					c.Key("uses-default"),
					c.Theme().Accent,
					locales.ShopUsesDefault(),
				)
			}
			if entry.entry.Key.Origin == shop.WorldMap {
				if entry.entry.Null && entry.inventory == nil {
					components.NoticeBanner(
						c.Key("null-shop"),
						c.Theme().Warning,
						locales.ShopNullHelp(),
					)
				}
				if entry.inventory != nil && entry.inventory.WorldMapHidden() {
					message := locales.ShopHidden()
					if entry.modified() {
						message = locales.ShopClosePending()
					}
					ui.Text(c, message).
						FontSize(components.FontCaption).
						TextColor(c.Theme().TextMuted)
				} else if entry.inventory != nil && entry.inventory.Count() == 0 {
					ui.Text(c, locales.ShopEmptyVisible()).
						FontSize(components.FontCaption).
						TextColor(c.Theme().TextMuted)
				}
			}
			components.InlineError(c, entry.err)
			if stale && entry.modified() {
				components.StaleBanner(c.Key("stale"), locales.DeployStale())
			}
			if entry.inventory != nil {
				entry.view.Render(
					c,
					page.state,
					entry.inventory,
					page.state.Busy || stale,
					entry.changed,
				)
			}
			page.actions(c, entry)
		})
	})
}

func (page *Page) itemCaption(id uint8) string {
	if table := page.state.Session.Records.Table(records.Items); table != nil &&
		table.Err == nil {
		for _, row := range table.Rows {
			if row.ID == int(id) && row.Name != "" {
				return fmt.Sprintf("%02X %s", id, row.Name)
			}
		}
	}
	return fmt.Sprintf("%02X", id)
}

func (page *Page) itemListSummary(items []shop.Item) string {
	if len(items) == 0 {
		return locales.ShopEmpty()
	}
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = page.itemCaption(item.ID)
	}
	return strings.Join(names, ", ")
}

func (page *Page) actions(c *ui.Context, entry *entryState) {
	state, s := page.state, page.state.Session
	stale := !entry.current(s)
	if !entry.modified() && !stale && !entry.view.Invalid() &&
		entry.preview == nil && entry.chapterPreview == nil {
		return
	}
	ui.Row(c).Wrap().Gap(8).Children(func() {
		ui.Button(c, locales.ShopPreview()).
			Disabled(state.Busy || stale || !entry.modified() || entry.view.Invalid()).
			OnClick(func() {
				entry.changed()
				if entry.chapter != nil {
					chapterPreview, err := s.Events.PlanConditions(
						entry.chapter,
					)
					entry.chapterPreview = chapterPreview
					state.SetErr(err)
					if state.Err == nil {
						for _, known := range page.all {
							if entry.entry.Address != 0 &&
								known.Address == entry.entry.Address {
								entry.uses = append(entry.uses, known.Reference)
							}
							if known.Key.Origin == shop.Chapter &&
								known.Key.Slot == entry.entry.Key.Slot &&
								slices.Contains(
									entry.chapterPreview.Uses(),
									known.Key.ID,
								) {
								entry.affected = append(
									entry.affected,
									known.Reference,
								)
							}
						}
					}
				} else {
					preview, err := s.Shops.Plan(entry.native)
					entry.preview = preview
					state.SetErr(err)
				}
			})
		ui.Button(c, locales.DeployReload()).
			Disabled(state.Busy).
			OnClick(func() {
				delete(page.drafts, entry.entry.Key)
			})
	})
	if entry.preview == nil && entry.chapterPreview == nil {
		return
	}
	components.ReviewSurface(c.Key("preview")).Children(func() {
		var before, after, count int
		uses := entry.uses
		var affected []shop.Reference
		if plan := entry.preview; plan != nil {
			before, after, count = plan.Before(), plan.After(), plan.Count()
			uses, affected = plan.Uses(), plan.Affected()
			ui.Text(c, locales.ShopEntryScope()).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
		} else {
			for _, change := range entry.chapterPreview.Inventories() {
				before, after, count = change.Before, change.After, change.Count
			}
			ui.Text(c, locales.ShopPreviewScope()).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
			affected = entry.affected
		}
		ui.Textf(c, "%s: %s", locales.Before(), page.itemListSummary(entry.originalItems)).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		var currentItems []shop.Item
		if entry.inventory != nil {
			currentItems = entry.inventory.Items()
		}
		afterText := page.itemListSummary(currentItems)
		if len(currentItems) == 0 && len(entry.originalItems) > 0 {
			afterText = locales.ShopDiffEmpty()
		}
		ui.Textf(c, "%s: %s", locales.After(), afterText).
			FontSize(components.FontCaption)
		ui.Textf(c, "%s · %d/%d · 0x%08X → 0x%08X", locales.ShopInventory(), count, shop.MaxItems, before, after).
			Font("monospace").
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted).
			Selectable()
		if len(affected) > 0 {
			ui.Text(c, locales.ShopAffected()).
				FontSize(components.FontCaption).
				Bold()
			for _, ref := range affected {
				ui.Text(c, shopview.Caption(ref)).FontSize(components.FontCaption)
			}
		}
		if len(uses) > 0 {
			ui.Text(c, locales.ShopKnownEntries()).
				FontSize(components.FontCaption).
				Bold()
			for _, ref := range uses {
				ui.Text(c, shopview.Caption(ref)).
					FontSize(components.FontCaption)
			}
		}
		ui.Text(c, locales.ShopReferenceLimit()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.PrimaryButton(c, locales.ShopApply()).
				Disabled(state.Busy || stale || entry.view.Invalid()).
				OnClick(func() {
					if entry.chapterPreview != nil {
						state.SetErr(
							state.Edit(
								func() error {
									return s.Events.ApplyConditions(
										entry.chapterPreview,
									)
								},
							),
						)
					} else {
						state.SetErr(
							state.Edit(
								func() error {
									return s.Shops.Apply(entry.preview)
								},
							),
						)
					}
					if state.Err == nil {
						delete(page.drafts, entry.entry.Key)
						state.HistoryEpoch++
					}
				})
			ui.Button(c, locales.Cancel()).
				Disabled(state.Busy).
				OnClick(func() {
					entry.changed()
				})
		})
	})
}
