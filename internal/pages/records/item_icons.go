package records

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/graphics"
	"github.com/woxQAQ/febuildergba-mygo/game/itemicon"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

const (
	itemRecords = iota
	itemIconTable
)

type itemIconState struct {
	query       string
	viewMode    int
	selected    int
	list        binding.Cursor
	visible     []int
	search      ui.Element
	source      itemicon.Table
	previews    map[int]*itemIconPreview
	uses        map[int][]records.Row
	usesErr     error
	target      *itemIconTarget
	imageEditor components.AssetEditor
	assetBound  bool
	assetIcon   int
	generation  uint64
	usesList    binding.Cursor
	useSelected int
}

type itemIconPreview struct {
	bitmap *ui.Bitmap
	err    error
}

type itemIconTarget struct {
	session  *game.Session
	revision uint64
	layout   records.Layout
	item     int
	original int64
	name     string
}

func (target *itemIconTarget) current(state *editor.State) bool {
	if state.Session != target.session ||
		state.Session.Document.State().Revision != target.revision {
		return false
	}
	table := state.Session.Records.Table(records.Items)
	if table == nil || table.Err != nil || table.Layout != target.layout {
		return false
	}
	value, err := state.Session.Records.Value(
		records.Items,
		target.item,
		"icon_id",
	)
	return err == nil && value == target.original
}

func (a *Page) itemNavigation() {
	ui.Column().
		Key("item-navigation").
		Style(style.Width(style.Fill), style.Height(style.Fill)).
		Children(func() {
			ui.Row().Style(style.Padding(12, 12, 0, 12)).Children(func() {
				binding.Tabs(&a.itemMode, locales.Label(string(records.Items)), locales.ItemIconTable()).
					Label(locales.ItemNavigation()).
					OnChange(func() {
						a.form.textChoice = nil
						a.panes[a.tab].layout.move = nil
						if a.itemMode == itemRecords {
							a.icons.target = nil
							a.icons.imageEditor.Deactivate()
						}
					})
			})
			if a.itemMode == itemIconTable {
				a.iconRecords()
			} else {
				a.records()
			}
		})
}

func (a *Page) iconSource() *itemIconState {
	state := &a.icons
	if !state.source.Current(a.state.Session.ItemIcons) {
		state.source = a.state.Session.ItemIcons.Table()
		state.previews = make(map[int]*itemIconPreview)
		state.uses, state.usesErr = a.state.Session.Records.ItemIconUses()
	}
	return state
}

func (state *itemIconState) rows() []int {
	query := strings.ToLower(strings.TrimSpace(state.query))
	parsed, parseErr := strconv.ParseUint(
		strings.TrimPrefix(query, "0x"),
		16,
		8,
	)
	var rows []int
	for id := range state.source.Count {
		match := query == "" || parseErr == nil && id == int(parsed)
		for _, row := range state.uses[id] {
			match = match || strings.Contains(strings.ToLower(row.Name), query)
		}
		if match {
			rows = append(rows, id)
		}
	}
	return rows
}

func (state *itemIconState) refresh() {
	selected := -1
	if state.selected >= 0 && state.selected < len(state.visible) {
		selected = state.visible[state.selected]
	}
	state.visible = state.rows()
	state.selected = -1
	for index, id := range state.visible {
		if id == selected {
			state.selected = index
			break
		}
	}
	if state.selected < 0 && len(state.visible) > 0 {
		state.selected = 0
	}
}

func (state *itemIconState) preview(a *Page, id int) *itemIconPreview {
	if preview := state.previews[id]; preview != nil {
		return preview
	}
	resource, err := a.state.Session.ItemIcons.Preview(id)
	preview := &itemIconPreview{
		err: err,
	}
	if resource.Image != nil {
		preview.bitmap = ui.NewBitmap(resource.Image)
		preview.bitmap.Pixelated()
	}
	state.previews[id] = preview
	return preview
}

func (state *itemIconState) caption(id int) string {
	if state.usesErr != nil {
		return locales.ItemIconUnknownUses()
	}
	if len(state.uses[id]) == 0 {
		return locales.ItemIconUnused()
	}
	var names []string
	for _, row := range state.uses[id] {
		name := row.Name
		if strings.TrimSpace(name) == "" {
			name = fmt.Sprintf("%02X", row.ID)
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

func (a *Page) iconRecords() {
	state := a.iconSource()
	ui.Column().
		Key("icon-records").
		Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Gap(8), style.Padding(12)).
		Children(func() {
			ui.Row().
				Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).
				Children(func() {
					components.TextDraft(
						a.state,
						binding.Text(&state.query, ui.SearchField).
							Placeholder(locales.ItemIconSearch()).Key("search").
							Ref(&state.search).
							Style(style.Grow(1), style.MinWidth(0)).
							Label(locales.ItemIconSearch()).
							Disabled(a.state.Busy).
							OnChange(func() {
								state.list = binding.Cursor{}
							}),
					)
					components.IconSegments(
						&state.viewMode,
						components.IconOption{
							Icon:  icons.Lucide.LayoutGrid(),
							Label: locales.ViewGrid(),
						},
						components.IconOption{
							Icon:  icons.Lucide.List(),
							Label: locales.ViewList(),
						},
					).Key("icon-view-mode")
				})
			if state.source.Err != nil {
				ui.Text(components.ErrorText(state.source.Err)).
					Style(style.TextColor(style.Palette.Danger))
				return
			}
			state.refresh()
			rows := state.visible
			state.list.Selected = &state.selected
			state.list.Key = func(index int) any {
				return rows[index]
			}
			state.list.Label = func(index int) string {
				return fmt.Sprintf("%02X · %s", rows[index], state.caption(rows[index]))
			}
			state.list.CellMenu = func(menu *ui.Menu, row, _ int) {
				if row < 0 || row >= len(rows) {
					return
				}
				id := rows[row]
				menu.Item(locales.CopyId()).OnClick(func() {
					binding.Copy(fmt.Sprintf("0x%02X", id), locales.ToastCopied())
				})
			}
			if state.viewMode == 0 {
				binding.Grid(&state.list, len(rows), 54, 54, func(row int, _ ui.ListRow) {
					id := rows[row]
					ui.Column().
						Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(2), style.Padding(4)).
						Tooltip(fmt.Sprintf("%02X · %s", id, state.caption(id))).
						Children(func() {
							if preview := state.preview(a, id); preview.bitmap != nil {
								ui.Image(preview.bitmap).
									Style(style.Width(24), style.Height(24)).
									Label(fmt.Sprintf("%s %02X", locales.ItemIconTable(), id))
							} else {
								ui.Box().Style(style.Width(24), style.Height(24))
							}
							ui.Textf("%02X", id).
								Style(style.FontSize(components.FontAnnotation), style.FontFeatures("tnum"))
						})
				}).Key("icons-grid").
					Style(style.Grow(1), style.MinHeight(0)).
					Label(locales.ItemIconTable())
			} else {
				columns := []ui.TableColumn{
					{
						ID:    "id",
						Title: "ID",
						Width: 44,
						Fixed: true,
					},
					{
						ID:    "image",
						Title: "",
						Width: 28,
						Fixed: true,
					},
					{
						ID:    "uses",
						Title: locales.ItemIconUses(),
					},
				}
				binding.Table(&state.list, columns, len(rows), func(row, col int) {
					id := rows[row]
					switch col {
					case 0:
						ui.Textf("%02X", id).Style(style.FontFeatures("tnum"))
					case 1:
						if preview := state.preview(a, id); preview.bitmap != nil {
							ui.Image(preview.bitmap).
								Style(style.Width(24), style.Height(24)).
								Label(fmt.Sprintf("%s %02X", locales.ItemIconTable(), id))
						}
					case 2:
						ui.Text(state.caption(id)).Style(style.SingleLine(true))
					}
				}).Key("icons").
					Style(style.Grow(1), style.MinHeight(0)).
					Label(locales.ItemIconTable())
			}
			components.RecordCount(len(rows))
		})
}

func (a *Page) iconDetails() {
	state := a.iconSource()
	rows := state.visible
	available := components.ContentWidth(
		a.state,
		a.panes[a.tab].sidebar.Width(),
		32,
	)
	ui.Column().Key("icon-details").
		Style(style.Grow(1), style.MinHeight(0), style.Padding(16), style.Gap(16)).
		Children(func() {
			if state.source.Err != nil {
				state.imageEditor.Deactivate()
				components.InlineError(state.source.Err)
				return
			}
			if len(rows) == 0 || state.selected < 0 ||
				state.selected >= len(rows) {
				state.imageEditor.Deactivate()
				components.EmptyPane(locales.NoResults())
				return
			}
			id := rows[state.selected]
			preview := state.preview(a, id)
			if !state.assetBound || state.assetIcon != id {
				a.cancelIconEdit()
				state.assetBound, state.assetIcon = true, id
				state.usesList, state.useSelected = binding.Cursor{}, -1
			}
			state.imageEditor.SetTarget(
				a.state,
				graphics.Ref{
					Kind: graphics.ItemIcon,
					ID:   id,
				},
			)
			components.PageHeader(components.PageHeaderOptions{
				ID:    fmt.Sprintf("%02X", id),
				Title: locales.ItemIconSingle(),
			})
			components.SplitPane(
				available,
				components.SplitPaneOptions{
					Breakpoint:      680,
					PrimaryMinWidth: 340,
					SecondaryWidth:  280,
					Gap:             18,
					FillHeight:      true,
				},
				func(_ float32) {
					binding.ScrollView("icon-artwork").
						Style(style.Grow(1), style.Gap(16), style.MinHeight(0), style.MinWidth(0)).
						Children(func() {
							a.iconArtwork(id, preview)
						})
				},
				func(_ float32) {
					ui.Column().Key("icon-users").
						Style(style.Gap(8), style.MinWidth(0), style.MinHeight(0), style.Grow(1)).
						Children(func() {
							a.iconUses(id)
						})
				},
			)
		})
}

func (a *Page) iconArtwork(id int, preview *itemIconPreview) {
	c := ui.Current()
	state := &a.icons
	if preview.err != nil {
		ui.Text(components.ErrorText(preview.err)).
			Style(style.TextColor(style.Palette.Danger))
	}
	ui.Row().
		Style(style.Wrap(true), style.Gap(16), style.Align(style.Start)).
		Children(func() {
			if preview.bitmap != nil {
				t := ui.Untrack(c.Theme)
				ui.Box().
					Style(style.Padding(10), style.Background(components.StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius), style.NoShrink(true)).
					Children(func() {
						ui.Image(preview.bitmap).
							Style(style.Width(128), style.Height(128)).
							Label(locales.ImagePreview())
					})
			}
			ui.Column().
				Style(style.Gap(12), style.Grow(1), style.MinWidth(176)).
				Children(func() {
					if preview.bitmap != nil {
						state.imageEditor.RenderButtons(
							a.state,
							graphics.Ref{
								Kind: graphics.ItemIcon,
								ID:   id,
							},
							a.iconAssetActions(),
						)
					}
					a.iconTargetActions(id, preview)
				})
		})
	state.imageEditor.RenderPreview(a.state)
}

func (a *Page) iconTargetActions(
	id int,
	preview *itemIconPreview,
) {
	target := a.icons.target
	if target == nil {
		return
	}
	ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		ui.PrimaryButton(locales.ItemIconUseFor(target.name)).
			Disabled(a.state.Busy || preview.err != nil || !target.current(a.state)).
			OnClick(binding.Action(func() {
				if a.state.Busy {
					return
				}
				if !target.current(a.state) {
					a.state.SetErr(rom.ErrStale)
					return
				}
				if err := a.state.Edit(func() error {
					return a.state.Session.Records.Set(
						records.Items,
						[]int{target.item},
						"icon_id",
						int64(id),
					)
				}); err != nil {
					a.state.SetErr(err)
					return
				}
				a.Open(records.Items, target.item)
				a.form.itemIcon.Focus()
			}))
		ui.Button(locales.ItemIconReturn()).
			OnClick(binding.Action(func() {
				a.Open(records.Items, target.item)
				a.form.itemIcon.Focus()
			}))
	})
	if !target.current(a.state) {
		ui.Text(components.ErrorText(rom.ErrStale)).
			Style(style.TextColor(style.Palette.TextMuted))
	}
}

func (a *Page) iconUses(id int) {
	state := &a.icons
	components.SectionHeader(locales.ItemIconUses(), "", nil)
	if state.usesErr != nil {
		ui.Text(components.ErrorText(state.usesErr)).
			Style(style.TextColor(style.Palette.Danger))
		return
	}
	uses := state.uses[id]
	if len(uses) == 0 {
		ui.Text(locales.ItemIconUnused()).
			Style(style.TextColor(style.Palette.TextMuted))
		return
	}
	state.usesList.Selected = &state.useSelected
	state.usesList.Key = func(index int) any {
		return uses[index].ID
	}
	state.usesList.Label = func(index int) string {
		return fmt.Sprintf("%02X · %s", uses[index].ID, uses[index].Name)
	}
	binding.List(&state.usesList, len(uses), func(index int) {
		row := uses[index]
		ui.Row().
			Style(style.Width(style.Percent(100)), style.Gap(10), style.Padding(4, 6), style.Cursor(style.CursorPointer)).
			OnClick(binding.Action(func() {
				a.Open(records.Items, row.ID)
			})).
			Children(func() {
				ui.Textf("%02X", row.ID).
					Style(style.Width(36), style.FontFeatures("tnum"))
				ui.Text(row.Name).
					Style(style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			})
	}).Key("uses").
		Style(style.Grow(1), style.MinHeight(0)).
		Label(fmt.Sprintf("%s %02X", locales.ItemIconUses(), id)).
		OnShortcut(0, ui.KeyEnter, binding.Action(func() {
			if state.useSelected >= 0 && state.useSelected < len(uses) {
				a.Open(records.Items, uses[state.useSelected].ID)
			}
		}))
}

func (a *Page) cancelIconEdit() {
	state := &a.icons
	if !state.assetBound {
		return
	}
	state.generation++
	state.assetBound = false
	state.imageEditor = components.AssetEditor{}
}

func (a *Page) iconAssetActions() components.AssetActions {
	state := &a.icons
	session, icon, source := a.state.Session, state.assetIcon, state.source
	actions := components.AssetActions{
		Export: a.assets.Export,
	}
	if a.assets.Import != nil {
		actions.Import = func(done func([]byte, error)) {
			state.generation++
			generation := state.generation
			a.assets.Import(func(content []byte, err error) {
				rows := state.visible
				if a.state.Session != session || a.itemMode != itemIconTable ||
					!state.assetBound ||
					state.generation != generation ||
					state.assetIcon != icon ||
					!source.Current(a.state.Session.ItemIcons) ||
					state.selected < 0 ||
					state.selected >= len(rows) ||
					rows[state.selected] != icon {
					return
				}
				done(content, err)
			})
		}
	}
	return actions
}

func (a *Page) openItemIcon(icon, item int) {
	if a.state.Busy {
		return
	}
	table, row, _, err := a.state.Session.Records.Resolve(
		records.Items,
		item,
		"icon_id",
	)
	if err != nil {
		a.state.SetErr(err)
		return
	}
	value, err := a.state.Session.Records.Value(records.Items, item, "icon_id")
	if err != nil {
		a.state.SetErr(err)
		return
	}
	a.icons.imageEditor.Deactivate()
	a.panes[a.tab].layout.move = nil
	a.itemMode = itemIconTable
	a.form.textChoice = nil
	a.icons.query = ""
	a.iconSource()
	a.icons.visible = a.icons.rows()
	a.icons.selected = icon
	a.icons.list.ScrollTo(icon, style.Center)
	a.icons.search.Focus()
	a.icons.target = &itemIconTarget{
		session:  a.state.Session,
		revision: a.state.Session.Document.State().Revision,
		layout:   table.Layout,
		item:     item,
		original: value,
		name:     row.Name,
	}
}
