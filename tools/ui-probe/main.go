// ui-probe exercises native capabilities needed by later map and script
// editors.
package main

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
)

type probe struct {
	bitmap *ui.Bitmap
	code   *editor.State
	zoom   int
}

func newProbe() *probe {
	pixels := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			c := color.RGBA{
				R: 48,
				G: 85,
				B: 112,
				A: 255,
			}
			if (x/8+y/8)%2 == 0 {
				c = color.RGBA{
					R: 216,
					G: 226,
					B: 232,
					A: 255,
				}
			}
			pixels.SetRGBA(x, y, c)
		}
	}
	bitmap := ui.NewBitmap(pixels)
	bitmap.Pixelated()
	code := &editor.State{
		Buffer: editor.NewBuffer(
			strings.Repeat("// 章节脚本 / Chapter script\n", 10000),
		),
	}
	return &probe{
		bitmap: bitmap,
		code:   code,
		zoom:   3,
	}
}

func (p *probe) view() {
	ui.Column().
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12)).
		Children(func() {
			ui.Text("原生交互验证 / Native interaction probe").
				Style(style.FontSize(components.FontTitle), style.FontWeight(style.Bold))
			ui.Text("此窗口使用合成图块和 10,000 行文本，不读写 ROM。")
			ui.Row().Style(style.Gap(12), style.Grow(1)).Children(func() {
				ui.Column().
					Style(style.Width(300), style.Gap(10)).
					Children(func() {
						zoom := ui.NewSignal(p.zoom)
						pixel := ui.NewSignal(image.Pt(-1, -1))
						ui.Tabs(zoom, "1×", "2×", "4×", "8×")
						ui.DynamicOn(zoom.Get, func(n int) {
							scale := float32(uint32(1) << n)
							canvas := ui.Image(p.bitmap).
								Style(style.Width(32*scale), style.Height(32*scale), style.Cursor(style.CursorCrosshair)).
								Label("Tile canvas")
							binding.Pick(
								canvas,
								func(x, y float32) { pixel.Set(image.Pt(int(x/scale), int(y/scale))) },
							)
						})
						ui.Text(
							func() string { p := pixel.Get(); return fmt.Sprintf("Pixel: %d, %d", p.X, p.Y) },
						)
						input := ui.NewSignal("")
						ui.TextInput(input).
							Placeholder("中文输入法 / IME").
							Label("IME input")
						ui.Text(input)
					})
				editor.View(p.code).
					Label("Script editor").
					Style(style.Grow(1)).
					Style(style.Height(560))
			})
		})
}

func main() {
	p := newProbe()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(
			mygo.WindowOptions{
				Title:   "FEBuilderGBA native probe",
				Width:   1100,
				Height:  700,
				Content: ui.View(p.view),
			},
		)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
