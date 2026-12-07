package patches

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// installImage shows the picture a definition's slot holds and imports an
// operator's picture into it. The legacy page for these definitions is a picture
// editor, so there is nothing to install until a picture is chosen.
func (p *Page) installImage(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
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
	t := c.Theme()
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstallPicture()).Bold()
		ui.Textf(c, "%d×%d · %s", spec.Width, spec.Height,
			locales.PatchesInstallPalettes(strconv.Itoa(spec.Palettes))).
			FontSize(components.FontCaption).
			TextColor(t.TextMuted)
		ui.Row(c).Wrap().Gap(12).AlignItems(ui.Start).Children(func() {
			if st.picture != nil {
				ui.Column(c.Key("current")).MaxWidthPercent(100).Gap(4).Children(func() {
					ui.Text(c, locales.Before()).
						FontSize(components.FontCaption).
						TextColor(t.TextMuted)
					ui.ScrollHorizontal(c.Key("current-scroll")).
						MaxWidthPercent(100).
						Padding(6).
						Background(components.StageSurface(t)).
						Border(1, t.Border).
						Radius(t.Radius).
						Children(func() {
							ui.Image(c, st.picture).
								Size(float32(spec.Width)*2, float32(spec.Height)*2).
								Shrink(0).
								Label(locales.PatchesInstallPicture())
						})
				})
			}
			if st.imported != nil {
				ui.Column(c.Key("imported")).MaxWidthPercent(100).Gap(4).Children(func() {
					ui.Text(c, locales.After()).
						FontSize(components.FontCaption).
						TextColor(t.TextMuted)
					ui.ScrollHorizontal(c.Key("imported-scroll")).
						MaxWidthPercent(100).
						Padding(6).
						Background(components.StageSurface(t)).
						Border(1, t.Border).
						Radius(t.Radius).
						Children(func() {
							ui.Image(c, st.imported).
								Size(float32(spec.Width)*2, float32(spec.Height)*2).
								Shrink(0).
								Label(locales.ImportedImage())
						})
				})
			}
			ui.Column(c).Gap(6).Children(func() {
				ui.Button(c, locales.PatchesImportPicture()).
					AlignSelf(ui.Start).
					Disabled(p.state.Busy || p.actions.ImportPNG == nil).
					OnClick(func() {
						p.importPicture(editor, definition, st)
					})
				components.InlineError(c, st.err)
			})
		})
		if st.plan != nil {
			p.installPlan(
				c,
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
