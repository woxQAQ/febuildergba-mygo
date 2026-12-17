package components

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/graphics"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// AssetActions delegates file dialogs and I/O to the owning window. Results
// return on the UI thread, where the captured target is checked again.
type AssetActions struct {
	Import func(func([]byte, error))
	Export func(graphics.Ref)
}

// assetImport identifies one request by its original document and layout.
type assetImport struct {
	source graphics.Preview
}

// AssetEditor retains a completed review across revisions. Changing its target
// clears the old review; leaving the page only invalidates in-flight imports.
// The reviewed editor identifies the owning session, so the component needs no
// assembled session of its own.
type AssetEditor struct {
	images   *graphics.Editor
	ref      graphics.Ref
	edit     *graphics.Plan
	imported *ui.Bitmap
	request  *assetImport
	file     ui.Element
}

func (view *AssetEditor) SetTarget(state *editor.State, ref graphics.Ref) {
	if state.Session == nil {
		return
	}
	images := state.Session.Images
	if view.images != images || view.ref != ref {
		view.Deactivate()
		view.images, view.ref = images, ref
		view.edit, view.imported = nil, nil
	}
}

func (view *AssetEditor) Deactivate() {
	view.request = nil
}

func (view *AssetEditor) Render(
	state *editor.State,
	ref graphics.Ref,
	actions AssetActions,
) {
	view.RenderButtons(state, ref, actions)
	view.RenderPreview(state)
}

func (view *AssetEditor) RenderButtons(
	state *editor.State,
	ref graphics.Ref,
	actions AssetActions,
) {
	view.SetTarget(state, ref)
	ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		ui.Button(locales.ExportPng()).
			Disabled(state.Busy || actions.Export == nil).
			OnClick(binding.Action(func() {
				actions.Export(ref)
			}))
		ui.Button(locales.ReplacePng()).Ref(&view.file).
			Disabled(state.Busy || actions.Import == nil).
			OnClick(binding.Action(func() {
				view.importPNG(state, actions)
			}))
	})
}

func (view *AssetEditor) RenderPreview(state *editor.State) {
	c := ui.Current()
	plan := view.edit
	if plan == nil || state.Session == nil ||
		view.images != state.Session.Images {
		return
	}
	stale := !plan.Current(view.images)
	t := ui.Untrack(c.Theme)
	ReviewSurface().
		Style(style.Gap(10)).
		Children(func() {
			if stale {
				StaleBanner(locales.AssetImportStale())
			}
			ui.Row().
				Style(style.Wrap(true), style.Gap(12), style.Align(style.Start)).
				Children(func() {
					bounds := plan.Bounds()
					scale := float32(2)
					if view.ref.Kind == graphics.ItemIcon {
						scale = 4
					}
					ui.Box().
						Style(style.Padding(6), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(max(t.Radius-1, 2)), style.NoShrink(true)).
						Children(func() {
							ui.Image(view.imported).
								Style(style.Width(float32(bounds.Dx())*scale), style.Height(float32(bounds.Dy())*scale)).
								Label(locales.ImportedImage())
						})
					ui.Column().
						Style(style.Gap(6), style.Grow(1), style.MinWidth(0)).
						Children(func() {
							ui.Text(locales.ImportedImage()).
								Style(style.FontWeight(style.Bold))
							if view.ref.Kind == graphics.Portrait {
								ui.Text(locales.PortraitColors()).
									Style(style.FontSize(FontCaption), style.TextColor(style.Palette.TextMuted))
							}
							assetUses(state, plan)
							ui.Row().
								Style(style.Wrap(true), style.Gap(8)).
								Children(func() {
									ui.PrimaryButton(locales.ApplyImage()).
										Disabled(state.Busy || stale).
										OnClick(binding.Action(func() {
											if state.Busy ||
												view.edit != plan ||
												state.Session == nil ||
												view.images != state.Session.Images ||
												!plan.Current(view.images) {
												state.SetErr(rom.ErrStale)
												return
											}
											if err := state.Edit(
												func() error {
													return state.Session.Images.Apply(
														plan,
													)
												},
											); err != nil {
												state.SetErr(err)
												return
											}
											state.SetErr(nil)
											view.edit, view.imported, view.request = nil, nil, nil
											view.file.Focus()
										}))
									ui.Button(locales.Cancel()).
										Disabled(state.Busy).
										OnClick(binding.Action(func() {
											view.edit, view.imported, view.request = nil, nil, nil
											view.file.Focus()
										}))
								})
						})
				})
		})
}

func (view *AssetEditor) importPNG(state *editor.State, actions AssetActions) {
	if state.Busy || actions.Import == nil || state.Session == nil ||
		state.Session.Images != view.images {
		return
	}
	images, ref := view.images, view.ref
	source, err := images.Preview(ref)
	if err != nil {
		state.SetErr(err)
		return
	}
	request := &assetImport{
		source: source,
	}
	view.request = request
	actions.Import(func(content []byte, err error) {
		if view.request != request || state.Session == nil ||
			state.Session.Images != images ||
			view.images != images ||
			view.ref != ref {
			return
		}
		view.request = nil
		if !request.source.Current(images) {
			return
		}
		if err != nil {
			state.SetErr(err)
			return
		}
		if len(content) == 0 {
			return
		}
		plan, err := images.Plan(ref, content)
		if errors.Is(err, edit.ErrValue) {
			state.SetErr(nil)
			return
		}
		if err != nil {
			state.SetErr(err)
			return
		}
		state.SetErr(nil)
		view.edit = plan
		view.imported = ui.NewBitmap(plan.Image())
		view.imported.Pixelated()
		view.file.Focus()
	})
}

func assetUses(state *editor.State, plan *graphics.Plan) {
	uses := plan.Uses()
	ui.Text(locales.AssetEditSummary(len(uses))).
		Style(style.FontSize(FontCaption))
	for _, kind := range records.Kinds {
		var names map[int]string
		if state != nil && state.Session != nil {
			if table := state.Session.Records.Table(kind); table != nil {
				names = make(map[int]string, len(table.Rows))
				for _, row := range table.Rows {
					if row.Name != "" {
						names[row.ID] = row.Name
					}
				}
			}
		}
		var fields []string
		for _, use := range uses {
			if use.Kind == string(kind) {
				entry := fmt.Sprintf("%02X", use.ID)
				if name := names[use.ID]; name != "" {
					entry += " " + name
				}
				fields = append(
					fields,
					fmt.Sprintf("%s (%s)", entry, locales.Label(use.Field)),
				)
			}
		}
		if len(fields) > 0 {
			ui.Text(locales.Label(string(kind))+": "+strings.Join(fields, ", ")).
				Style(style.FontSize(FontCaption), style.TextColor(style.Palette.TextMuted))
		}
	}
}
