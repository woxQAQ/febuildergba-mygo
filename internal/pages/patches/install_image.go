package patches

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// installImage shows the picture a definition's slot holds and imports an
// operator's picture into it. The legacy page for these definitions is a picture
// editor, so there is nothing to install until a picture is chosen.
func (p *Page) installImage(
	index int,
	definition *patch.Definition,
) {
	c := ui.Current()
	editor := p.state.Session.PatchInstall
	spec := definition.Install.Image
	st := p.installState(index, "IMAGE")
	if st.picture == nil {
		if picture, err := editor.CurrentImage(definition); err == nil {
			st.picture = ui.NewBitmap(picture).Pixelated()
		} else if st.err == nil {
			st.err = err
		}
	}
	t := ui.Untrack(c.Theme)
	ui.Column().Key("install").Style(style.Gap(8)).Children(func() {
		ui.Text(locales.PatchesInstallPicture()).
			Style(style.FontWeight(style.Bold))
		ui.Textf("%d×%d · %s", spec.Width, spec.Height,
			locales.PatchesInstallPalettes(strconv.Itoa(spec.Palettes))).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		ui.Row().
			Style(style.Wrap(true), style.Gap(12), style.Align(style.Start)).
			Children(func() {
				if st.picture != nil {
					ui.Column().
						Key("current").
						Style(style.MaxWidth(style.Percent(100)), style.Gap(4)).
						Children(func() {
							ui.Text(locales.Before()).
								Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
							ui.ScrollView().
								Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.MaxWidth(style.Percent(
									100),
								), style.Padding(6), style.Background(components.StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius)).
								Key("current-scroll").
								Children(func() {
									ui.Image(st.picture).
										Style(style.Width(float32(spec.Width)*2), style.Height(float32(spec.Height)*2), style.NoShrink(true)).
										Label(locales.PatchesInstallPicture())
								})
						})
				}
				if st.imported != nil {
					ui.Column().
						Key("imported").
						Style(style.MaxWidth(style.Percent(100)), style.Gap(4)).
						Children(func() {
							ui.Text(locales.After()).
								Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
							ui.ScrollView().
								Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.MaxWidth(style.Percent(
									100),
								), style.Padding(6), style.Background(components.StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius)).
								Key("imported-scroll").
								Children(func() {
									ui.Image(st.imported).
										Style(style.Width(float32(spec.Width)*2), style.Height(float32(spec.Height)*2), style.NoShrink(true)).
										Label(locales.ImportedImage())
								})
						})
				}
				ui.Column().Style(style.Gap(6)).Children(func() {
					ui.Button(locales.PatchesImportPicture()).
						Style(style.AlignSelf(style.Start)).
						Disabled(p.state.Busy || p.actions.ImportPNG == nil).
						OnClick(binding.Action(func() {
							p.importPicture(editor, definition, st)
						}))
					components.InlineError(st.err)
				})
			})
		if st.plan != nil {
			p.installPlan(
				st.plan,
				locales.PatchesInstallImageScope(),
				func() {
					st.err = p.commitInstall(st.plan)
					if st.err == nil {
						st.plan, st.imported, st.picture = nil, nil, nil
					}
				},
				func() {
					st.plan, st.imported = nil, nil
				},
			)
		}
	})
}

// importPicture asks the window for a picture and freezes the plan that writes
// it. The result is applied only to the definition and session it started on.
func (p *Page) importPicture(
	editor *patch.Editor,
	definition *patch.Definition,
	st *installState,
) {
	if p.state.Busy || p.actions.ImportPNG == nil || p.state.Session == nil {
		return
	}
	session := p.state.Session
	request := &imageRequest{
		definition: definition,
	}
	st.request = request
	p.actions.ImportPNG(func(content []byte, err error) {
		if st.request != request || p.state.Session != session ||
			p.state.Session.PatchInstall != editor {
			return
		}
		st.request = nil
		if err != nil {
			st.err = err
			return
		}
		if len(content) == 0 {
			return
		}
		plan, err := editor.PlanImageInstall(definition, content)
		if err != nil {
			st.plan, st.imported, st.err = nil, nil, err
			return
		}
		st.err, st.plan = nil, plan
		if picture := plan.Picture(); picture != nil {
			st.imported = ui.NewBitmap(picture)
			st.imported.Pixelated()
		}
	})
}
