package records

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/graphics"
	"github.com/woxQAQ/febuildergba-mygo/game/portrait"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

type portraitChoice struct {
	open     bool
	kind     records.Kind
	record   int
	source   records.PortraitSelection
	entries  []portrait.Entry
	rows     []portrait.Entry
	query    string
	selected int
	list     binding.Cursor
	search   ui.Element
	returnTo *ui.Element
	previews map[int]*portraitChoicePreview
	err      error
}

type portraitChoicePreview struct {
	main   *ui.Bitmap
	mini   *ui.Bitmap
	width  float32
	height float32
	err    error
}

func (a *form) profilePortrait(
	kind records.Kind,
	row records.Row,
	entry *profileState,
	preview *assetPreview,
) {
	c := ui.Current()
	source, err := a.state.Session.Records.Portrait(kind, row.ID)
	zero := source.Inherited || source.Ref.ID == 0
	help := locales.PortraitInteractionHelp()
	placeholder := locales.OpenReference(locales.PortraitTable())
	if source.Ref.ID == 0 {
		help = locales.PortraitEmptyInteractionHelp()
		placeholder = locales.PortraitSelect()
	}
	width, height := float32(96), float32(80)
	if preview != nil && preview.bitmap != nil {
		bounds := preview.resource.Image.Bounds()
		scale := min(float32(1), 96/float32(bounds.Dx()))
		width, height = float32(bounds.Dx())*scale, float32(bounds.Dy())*scale
	}
	portraitWidth := width + 8
	ui.Column().Key("portrait").
		Style(style.Width(portraitWidth), style.NoShrink(true), style.Gap(6)).
		Children(func() {
			t := ui.Untrack(c.Theme)
			control := ui.ButtonBase().Key("portrait-link").
				Style(style.Width(width+8), style.Height(height+8), style.Padding(3), style.Radius(t.Radius), style.Background(components.StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
				Ref(&entry.portrait).
				FocusRing(true).
				Label(locales.Label("portrait_id")).
				Tooltip(help).
				Disabled(a.state.Busy || err != nil).
				OnClick(binding.Action(func() {
					if source.Ref.ID != 0 && a.openPortrait != nil {
						a.openPortrait(source.Ref.ID)
					} else {
						a.beginPortraitChoice(kind, row.ID, &entry.portrait)
					}
				})).
				ContextMenu(func(menu *ui.Menu) {
					menu.Item(locales.PortraitChoose()).
						Disabled(a.state.Busy || err != nil).
						OnClick(binding.Action(func() {
							a.beginPortraitChoice(kind, row.ID, &entry.portrait)
						}))
					label := locales.PortraitInheritClass()
					if kind == records.Classes {
						label = locales.PortraitClear()
					}
					menu.Item(label).Checked(zero).
						Disabled(a.state.Busy || err != nil || zero).
						OnClick(binding.Action(func() {
							a.state.SetErr(
								a.setProfilePortrait(kind, row.ID, source, 0),
							)
						}))
				})
			control.Style(
				style.Cursor(style.CursorPointer),
				style.Hover(
					style.Background(style.Palette.SurfaceHover),
					style.BorderColor(style.Palette.Accent),
				),
			)
			control.Style(
				style.Pressed(
					style.Background(style.Palette.SurfacePressed),
					style.BorderColor(style.Palette.AccentPressed),
				),
			)
			control.Children(func() {
				if preview != nil && preview.bitmap != nil {
					ui.Image(preview.bitmap).
						Style(style.Width(width), style.Height(height))
				} else {
					ui.Box().
						Style(style.Width(width), style.Height(height), style.Background(style.Palette.Surface), style.Align(style.Center), style.Justify(style.Center)).
						Children(func() {
							ui.Text(placeholder).
								Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
						})
				}
			})
			if source.Inherited {
				ui.Textf("%s %04X", locales.Label("portrait_inherit"), source.Ref.ID).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			}
			if source.Ref.ID != 0 {
				ui.Button(locales.PortraitChangeShort()).Key("portrait-change").
					Style(style.Height(24), style.Width(style.Percent(
						100)), style.FontSize(components.FontCaption)).
					Tooltip(locales.PortraitChoose()).
					Disabled(a.state.Busy || err != nil).
					OnClick(binding.Action(func() {
						a.beginPortraitChoice(kind, row.ID, &entry.portrait)
					}))
			}
		})
}

func (a *form) setProfilePortrait(
	kind records.Kind,
	id int,
	source records.PortraitSelection,
	value int,
) error {
	if a.state.Busy || !source.Current(a.state.Session.Records) {
		return rom.ErrStale
	}
	return a.state.Edit(func() error {
		return a.state.Session.Records.Set(
			kind,
			[]int{id},
			"portrait_id",
			int64(value),
		)
	})
}

func (a *form) beginPortraitChoice(
	kind records.Kind,
	id int,
	returnTo *ui.Element,
) {
	if a.state.Busy {
		return
	}
	source, err := a.state.Session.Records.Portrait(kind, id)
	if err != nil {
		a.state.SetErr(err)
		return
	}
	entries, err := a.state.Session.Portraits.Entries()
	choice := &portraitChoice{
		open:     true,
		kind:     kind,
		record:   id,
		source:   source,
		selected: -1,
		returnTo: returnTo,
		previews: make(map[int]*portraitChoicePreview),
		err:      err,
	}
	for _, entry := range entries {
		if entry.ID == 0 || entry.Empty {
			continue
		}
		if entry.ID == source.Ref.ID {
			choice.selected = len(choice.entries)
		}
		choice.entries = append(choice.entries, entry)
	}
	choice.rows = choice.entries
	if choice.selected >= 0 {
		choice.list.ScrollTo(choice.selected, style.Center)
	}
	a.portraitChoice = choice
	choice.search.Focus()
}

func (a *form) closePortraitChoice() {
	if choice := a.portraitChoice; choice != nil {
		choice.open = false
		choice.returnTo.Focus()
		a.portraitChoice = nil
	}
}

func (a *form) choosePortrait() {
	c := ui.Current()
	choice := a.portraitChoice
	if choice == nil {
		return
	}
	width, height := c.Size().Peek().Width, c.Size().Peek().Height
	open := ui.NewSignal(choice.open)
	ui.Dialog(open, func(panel ui.Element) {
		panel.Key(choice)
		ui.Column().
			Style(style.Width(min(float32(520), max(float32(0), width-120))), style.Gap(12)).
			Children(func() {
				ui.ScrollView().
					Style(style.MaxHeight(max(float32(80), height-200)), style.Gap(10)).
					Children(func() {
						ui.Text(locales.PortraitChoose()).
							Style(style.FontSize(components.FontPanelTitle), style.FontWeight(style.Bold))
						if !choice.source.Current(a.state.Session.Records) {
							ui.Text(components.ErrorText(rom.ErrStale)).
								Style(style.TextColor(style.Palette.Danger))
							return
						}
						components.TextDraft(
							a.state,
							binding.Text(&choice.query, ui.SearchField).
								Placeholder(locales.PortraitSearch()).
								OnShortcut(0, ui.KeyEnter, binding.Action(func() {
									a.commitPortraitChoice(choice)
								})).
								Key("portrait-search").
								Ref(&choice.search).
								Label(locales.PortraitSearch()).
								Disabled(a.state.Busy).
								OnChange(func() {
									choice.list = binding.Cursor{}
								}),
						)
						choice.refresh()
						rows := choice.rows
						choice.list.Selected = &choice.selected
						choice.list.Key = func(index int) any {
							return rows[index].ID
						}
						choice.list.Label = func(index int) string {
							return fmt.Sprintf(
								"%04X · %s",
								rows[index].ID,
								portraitChoiceName(rows[index]),
							)
						}
						choice.list.OnActivate = func(row int) {
							if row >= 0 && row < len(rows) {
								choice.selected = row
								a.commitPortraitChoice(choice)
							}
						}
						binding.Grid(&choice.list, len(rows), 88, 86, func(row int, _ ui.ListRow) {
							candidate := rows[row]
							preview := choice.preview(a, candidate.ID)
							bitmap := preview.mini
							if bitmap == nil {
								bitmap = preview.main
							}
							name := portraitChoiceName(candidate)
							ui.Column().
								Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(3), style.Padding(4)).
								Tooltip(fmt.Sprintf("%04X · %s", candidate.ID, name)).
								Children(func() {
									if bitmap != nil {
										ui.Image(bitmap).
											Style(style.Width(40), style.Height(40))
									} else {
										ui.Box().Style(style.Width(40), style.Height(40))
									}
									ui.Textf("%04X", candidate.ID).
										Style(style.FontSize(components.FontAnnotation), style.FontFeatures("tnum"))
									ui.Text(name).
										Style(style.FontSize(components.FontAnnotation), style.SingleLine(true), style.MaxWidth(style.Percent(100)))
								})
						}).
							Key("portrait-choices").
							Style(style.Height(min(float32(280), max(float32(120), height/2.5)))).
							Label(locales.PortraitTable()).
							Disabled(a.state.Busy)
						if len(rows) == 0 {
							ui.Text(locales.NoResults()).
								Style(style.TextColor(style.Palette.TextMuted))
						}
						if choice.selected >= 0 && choice.selected < len(rows) {
							candidate := rows[choice.selected]
							preview := choice.preview(a, candidate.ID)
							ui.Row().
								Style(style.Wrap(true), style.Gap(10), style.Align(style.Start)).
								Children(func() {
									if preview.main != nil {
										ui.Image(preview.main).
											Style(style.Width(preview.width), style.Height(preview.height)).
											Label(locales.ImagePreview())
									}
									ui.Textf("%04X · %s", candidate.ID, portraitChoiceName(candidate)).
										Style(style.MinWidth(0), style.MaxWidth(style.Percent(
											100)))
								})
							if preview.err != nil {
								ui.Text(components.ErrorText(preview.err)).
									Style(style.TextColor(style.Palette.Danger))
							}
						}
						if choice.err != nil {
							ui.Text(components.ErrorText(choice.err)).
								Style(style.TextColor(style.Palette.Danger))
						}
					})
				ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
					ui.PrimaryButton(locales.PortraitChooseApply()).
						Disabled(a.state.Busy || !choice.canApply(a)).
						OnClick(binding.Action(func() {
							a.commitPortraitChoice(choice)
						}))
					ui.Button(locales.Cancel()).
						OnClick(binding.Action(a.closePortraitChoice))
				})
			})
	})
	ui.Watch(open.Get, func(shown, was bool) {
		if !shown && was {
			a.closePortraitChoice()
			binding.Changed()
		}
	})
}

func portraitChoiceName(entry portrait.Entry) string {
	if entry.Name != "" {
		return entry.Name
	}
	if entry.ClassCard {
		return locales.PortraitClassCard()
	}
	return locales.PortraitFace()
}

func (choice *portraitChoice) refresh() {
	selected := -1
	if choice.selected >= 0 && choice.selected < len(choice.rows) {
		selected = choice.rows[choice.selected].ID
	}
	query := strings.ToLower(strings.TrimSpace(choice.query))
	id, idErr := strconv.ParseUint(strings.TrimPrefix(query, "0x"), 16, 16)
	choice.rows = nil
	choice.selected = -1
	for _, entry := range choice.entries {
		if query == "" ||
			strings.Contains(strings.ToLower(entry.Name), query) ||
			idErr == nil && entry.ID == int(id) {
			if entry.ID == selected {
				choice.selected = len(choice.rows)
			}
			choice.rows = append(choice.rows, entry)
		}
	}
	if choice.selected < 0 && len(choice.rows) == 1 && query != "" {
		choice.selected = 0
	}
}

func (choice *portraitChoice) preview(a *form, id int) *portraitChoicePreview {
	if preview := choice.previews[id]; preview != nil {
		return preview
	}
	resource, err := a.state.Session.Images.Preview(
		graphics.Ref{
			Kind: graphics.Portrait,
			ID:   id,
		},
	)
	preview := &portraitChoicePreview{
		err: err,
	}
	if resource.Image != nil {
		bounds := resource.Image.Bounds()
		scale := min(float32(1), 96/float32(bounds.Dx()))
		preview.width, preview.height = float32(
			bounds.Dx(),
		)*scale, float32(
			bounds.Dy(),
		)*scale
		preview.main = ui.NewBitmap(resource.Image)
		preview.main.Pixelated()
	}
	mini, _ := a.state.Session.Portraits.Mini(id)
	if mini.Image != nil {
		preview.mini = ui.NewBitmap(mini.Image)
		preview.mini.Pixelated()
	}
	choice.previews[id] = preview
	return preview
}

func (choice *portraitChoice) canApply(a *form) bool {
	if !choice.open || !choice.source.Current(a.state.Session.Records) {
		return false
	}
	if choice.selected < 0 || choice.selected >= len(choice.rows) {
		return false
	}
	preview := choice.preview(a, choice.rows[choice.selected].ID)
	return preview.main != nil && preview.err == nil
}

func (a *form) commitPortraitChoice(choice *portraitChoice) {
	if a.portraitChoice != choice || a.state.Busy || !choice.canApply(a) {
		return
	}
	candidate := choice.rows[choice.selected]
	if err := a.setProfilePortrait(
		choice.kind,
		choice.record,
		choice.source,
		candidate.ID,
	); err != nil {
		choice.err = err
		return
	}
	a.closePortraitChoice()
}
