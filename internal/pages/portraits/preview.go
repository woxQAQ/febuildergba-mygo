package portraits

import (
	"fmt"
	"image"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/portrait"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type positionDrag struct {
	portrait *portrait.Portrait
	part     int
	start    image.Point
	dx       float32
	dy       float32
}

func (page *Page) positions(p *portrait.Portrait) (image.Point, image.Point) {
	mouth, eyes := p.Mouth, p.Eyes
	if d := page.drag; d != nil && d.portrait == p {
		scale := float32(page.viewFor(p.Entry.ID).zoom + 1)
		point := image.Pt(
			max(0, min(8, d.start.X+int(math.Round(float64(d.dx/(8*scale)))))),
			max(0, min(8, d.start.Y+int(math.Round(float64(d.dy/(8*scale)))))),
		)
		if d.part == 0 {
			mouth = point
		} else {
			eyes = point
		}
	}
	return mouth, eyes
}

func (page *Page) frames(p *portrait.Portrait, v *viewState) {
	mouth, eyes := page.positions(p)
	key := fmt.Sprint(p.Entry.ID, p.Revision(), v.eye, v.mouth, mouth, eyes)
	if key == page.frameKey {
		return
	}
	page.frameKey = key
	page.main, page.check = nil, nil
	frame, err := p.FrameAt(v.eye-1, v.mouth, mouth, eyes)
	page.frameErr = err
	if err != nil {
		frame, _ = p.FrameAt(v.eye-1, 0, mouth, eyes)
		if frame == nil {
			frame = p.Main
		}
	}
	if frame != nil {
		page.main = ui.NewBitmap(frame)
		page.main.Pixelated()
	}
	checkEye, checkMouth := 0, min(3, p.MouthFrames())
	if p.HasEyes {
		checkEye, checkMouth = 2, 2
	}
	check, _ := p.FrameAt(checkEye, checkMouth, mouth, eyes)
	if check != nil && p.MouthFrames() > 0 {
		page.check = ui.NewBitmap(check)
		page.check.Pixelated()
	}
}

func (page *Page) workspace(p *portrait.Portrait, v *viewState) {
	c := ui.Current()
	if page.drag != nil && page.drag.portrait != p {
		page.drag = nil
	}
	page.frames(p, v)
	page.editor.RenderPreview(page.state)

	hasSheet := page.sheet != nil || p.SheetErr != nil
	if !hasSheet {
		v.section = 0
	}
	var groups []func()
	if hasSheet {
		groups = append(groups, func() {
			binding.Segmented(&v.section, locales.Label("portrait_effect"), locales.Label("portrait_sheet")).
				Key("section").
				Label(locales.Label("portrait_view"))
		})
	}
	groups = append(groups, func() {
		binding.Segmented(&v.zoom, "1×", "2×", "3×", "4×").Key("zoom").
			Label(locales.PreviewZoom())
	})
	if v.section == 0 && len(p.Fields) > 0 {
		groups = append(groups, func() {
			binding.Checkbox(&v.markers, locales.Label("portrait_markers"))
			if p.HasEyes {
				binding.Segmented(&v.part, locales.Label(mouthPart), locales.Label("portrait_eyes")).
					Key("part").
					Label(locales.Label("portrait_part"))
			} else {
				v.part = 0
			}
		})
	}
	components.CanvasToolbar(groups...)

	t := ui.Untrack(c.Theme)
	ui.Column().Key("portrait-stage").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Padding(20), style.Gap(16), style.Background(components.StageSurface(t)), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(t.Radius)).
		Children(func() {
			if v.section == 1 {
				page.sheetView(p, v)
			} else {
				page.effectView(p, v)
			}
		})
	if page.frameErr != nil && page.main != nil {
		page.imageError(page.frameErr)
	}
	if v.section == 0 {
		page.expressionControls(p, v)
	}
}

func (page *Page) sheetView(p *portrait.Portrait, v *viewState) {
	c := ui.Current()
	if page.sheet != nil {
		t := ui.Untrack(c.Theme)
		bounds := p.Sheet.Bounds()
		scale := float32(v.zoom + 1)
		ui.Column().Key("sheet-content").
			Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(10), style.Align(style.Center)).
			Children(func() {
				ui.ScrollView().
					Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.MaxWidth(style.Percent(
						100))).
					Key("portrait-sheet-scroll").
					Children(func() {
						ui.Box().
							Style(style.Padding(4), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(max(t.Radius-1, 2)), style.NoShrink(true)).
							Children(func() {
								ui.Image(page.sheet).
									Style(style.Width(float32(bounds.Dx())*scale), style.Height(float32(bounds.Dy())*scale), style.NoShrink(true)).
									Label(locales.Label("portrait_sheet"))
							})
					})
				ui.Textf("%d × %d px", bounds.Dx(), bounds.Dy()).
					Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
			})
	} else {
		page.imageError(p.SheetErr)
	}
}

func (page *Page) effectView(
	p *portrait.Portrait,
	v *viewState,
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	hasSecondary := !p.Entry.ClassCard &&
		(page.mini != nil || p.MiniErr != nil || page.check != nil)
	ui.Row().Key("effect-row").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Wrap(true), style.Gap(24), style.Justify(style.Center), style.Align(style.Start)).
		Children(func() {
			ui.Column().Key("main-col").
				Style(style.Gap(8), style.Align(style.Center)).
				Children(func() {
					caption := locales.Label("portrait_main")
					if p.Main != nil {
						b := p.Main.Bounds()
						caption = fmt.Sprintf(
							"%s · %d×%d",
							caption,
							b.Dx(),
							b.Dy(),
						)
					}
					ui.Text(caption).
						Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
					if page.main != nil {
						ui.Box().
							Style(style.Padding(4), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(max(t.Radius-1, 2))).
							Children(func() {
								page.canvas(p, v)
							})
					} else {
						page.imageError(page.frameErr)
					}
				})
			if hasSecondary {
				page.secondaryPreview(p)
			}
		})
}

func (page *Page) expressionControls(
	p *portrait.Portrait,
	v *viewState,
) {
	if !p.HasEyes && p.MouthFrames() == 0 {
		return
	}
	ui.Column().Key("expression-controls").Style(style.Gap(8)).Children(func() {
		if p.HasEyes {
			ui.Row().
				Style(style.Wrap(true), style.Gap(10), style.Align(style.Center)).
				Children(func() {
					ui.Text(locales.Label("portrait_eye_label")).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.MinWidth(52))
					binding.Segmented(&v.eye, locales.Label("portrait_default"), locales.Label("portrait_open"), locales.Label("portrait_half"), locales.Label("portrait_closed")).
						Key("eye").
						Label(locales.Label("portrait_eye_frame"))
				})
		}
		if p.MouthFrames() > 0 {
			labels := []string{locales.Label("portrait_original")}
			for frame := 1; frame <= p.MouthFrames(); frame++ {
				labels = append(labels, fmt.Sprint(frame))
			}
			ui.Row().
				Style(style.Wrap(true), style.Gap(10), style.Align(style.Center)).
				Children(func() {
					ui.Text(locales.Label("portrait_mouth_label")).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.MinWidth(52))
					binding.Segmented(&v.mouth, labels...).Key("mouth").
						Label(locales.Label("portrait_mouth_frame"))
				})
		}
	})
}

func (page *Page) secondaryPreview(p *portrait.Portrait) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Column().
		Key("secondary-col").
		Style(style.Gap(16), style.Align(style.Start)).
		Children(func() {
			ui.Column().Key("mini-col").Style(style.Gap(8)).Children(func() {
				caption := locales.Label("portrait_mini")
				if p.Mini != nil {
					b := p.Mini.Bounds()
					caption = fmt.Sprintf("%s · %d×%d", caption, b.Dx(), b.Dy())
				}
				ui.Text(caption).
					Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
				if page.mini != nil {
					ui.Box().
						Style(style.Padding(4), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(max(t.Radius-1, 2))).
						Children(func() {
							ui.Image(page.mini).
								Style(style.Width(64), style.Height(64)).
								Label(locales.Label("portrait_mini"))
						})
				} else {
					page.imageError(p.MiniErr)
				}
			})
			if page.check != nil {
				label := "portrait_expression"
				if p.HasEyes {
					label = "portrait_closed_mouth"
				}
				ui.Column().
					Key("check-col").
					Style(style.Gap(8)).
					Children(func() {
						ui.Text(locales.Label(label)).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
						ui.Box().
							Style(style.Padding(4), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(max(t.Radius-1, 2))).
							Children(func() {
								ui.Image(page.check).
									Style(style.Width(192), style.Height(160)).
									Label(locales.Label("portrait_expression"))
							})
					})
			}
		})
}

func (page *Page) imageError(err error) {
	if err != nil {
		ui.Text(components.ErrorText(err)).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
	} else {
		ui.Text(locales.PortraitEmpty()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
	}
}

func (page *Page) canvas(p *portrait.Portrait, v *viewState) {
	bounds := p.Main.Bounds()
	scale := float32(v.zoom + 1)
	mouth, eyes := page.positions(p)
	point := mouth
	if v.part == 1 {
		point = eyes
	}
	canvas := ui.Image(page.main).
		Style(style.Width(float32(bounds.Dx())*scale), style.Height(float32(bounds.Dy())*scale), style.Background(style.Palette.Surface)).
		Label(locales.ImagePreview())
	if !v.markers || len(p.Fields) == 0 || page.state.Busy {
		page.drag = nil
		return
	}
	canvas.Style(style.Cursor(style.CursorCrosshair))
	var start ui.Point
	var drag *positionDrag
	ui.OnCleanup(func() {
		if page.drag == drag {
			page.drag = nil
		}
	})
	canvas.OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerCancel {
			page.drag = nil
			drag = nil
			canvas.Repaint()
			return
		}
		if e.Button != 0 {
			return
		}
		if e.Kind == ui.PointerPress {
			if e.X < float32(point.X*8)*scale ||
				e.X >= float32(point.X*8+32)*scale ||
				e.Y < float32(point.Y*8)*scale ||
				e.Y >= float32(point.Y*8+16)*scale {
				return
			}
			start = e.Window
			drag = &positionDrag{portrait: p, part: v.part, start: point}
			page.drag = drag
		}
		if drag == nil || drag != page.drag {
			return
		}
		drag.dx, drag.dy = e.Window.X-start.X, e.Window.Y-start.Y
		canvas.Repaint()
		if e.Kind == ui.PointerRelease {
			d := drag
			if !page.state.Busy && (d.dx != 0 || d.dy != 0) {
				mouthAt, eyesAt := page.positions(p)
				name, position := mouthPart, mouthAt
				if d.part == 1 {
					name, position = eyePart, eyesAt
				}
				page.state.SetErr(page.state.Edit(func() error {
					return page.state.Session.Portraits.Set(
						d.portrait,
						map[string]int64{
							name + "_x": int64(position.X),
							name + "_y": int64(position.Y),
						},
					)
				}))
			}
			page.drag = nil
			drag = nil
			binding.Changed()
		}
	})
	accent := style.Palette.Accent
	canvas.DrawOver(func(painter *ui.Painter, r ui.Rect) {
		mouthAt, eyesAt := page.positions(p)
		point := mouthAt
		if v.part == 1 {
			point = eyesAt
		}
		painter.Border(
			ui.Rect{
				X: r.X + float32(point.X*8)*scale,
				Y: r.Y + float32(point.Y*8)*scale,
				W: 32 * scale,
				H: 16 * scale,
			},
			accent,
			1, 0,
		)
	})
}
