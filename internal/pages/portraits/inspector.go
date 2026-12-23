package portraits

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
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func portraitValue(p *portrait.Portrait, name string) int64 {
	switch name {
	case mouthXField:
		return int64(p.Mouth.X)
	case mouthYField:
		return int64(p.Mouth.Y)
	case eyeXField:
		return int64(p.Eyes.X)
	case eyeYField:
		return int64(p.Eyes.Y)
	case blinkField:
		return int64(p.Blink)
	}
	return 0
}

func (page *Page) number(
	p *portrait.Portrait,
	v *viewState,
	name string,
) {
	value := portraitValue(p, name)
	draft := v.drafts[name]
	if draft == nil {
		draft = &numberDraft{
			text:  strconv.FormatInt(value, 10),
			value: value,
			epoch: page.state.HistoryEpoch,
		}
		v.drafts[name] = draft
	}
	if draft.value != value || draft.epoch != page.state.HistoryEpoch {
		draft.text = strconv.FormatInt(value, 10)
		draft.value = value
		draft.epoch = page.state.HistoryEpoch
		draft.invalid = false
	}
	commit := func(next int64) {
		if err := page.state.Edit(func() error {
			return page.state.Session.Portraits.Set(
				p,
				map[string]int64{
					name: next,
				},
			)
		}); err != nil {
			page.state.SetErr(err)
			return
		}
		draft.value = next
		draft.invalid = false
		page.state.SetErr(nil)
		if name == mouthXField || name == mouthYField {
			v.part = 0
		} else if name != blinkField {
			v.part = 1
		}
	}
	input := binding.Text(&draft.text, ui.TextInput).
		OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyZ && k.Mods == ui.Cmd:
				page.state.Undo()
			case k.Key == ui.KeyZ && k.Mods == ui.Cmd|ui.Shift:
				page.state.Redo()
			case k.Key == ui.KeyUp && k.Mods == 0:
				if draft.value < 255 {
					commit(draft.value + 1)
				}
			case k.Key == ui.KeyDown && k.Mods == 0:
				if draft.value > 0 {
					commit(draft.value - 1)
				}
			default:
				return false
			}
			fresh, err := page.state.Session.Portraits.Read(p.Entry.ID)
			if err == nil {
				current := portraitValue(fresh, name)
				draft.value = current
				draft.invalid = false
				draft.epoch = page.state.HistoryEpoch
				draft.text = strconv.FormatInt(current, 10)
				k.SetText(draft.text)
			}
			return true
		}).Key(name).
		Style(style.Width(64), style.Height(26), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).
		Label(locales.Label(name)).
		Disabled(page.state.Busy).
		OnChange(func() {
			parsed, err := input.ParseInteger(draft.text)
			if err != nil || parsed < 0 || parsed > 255 {
				draft.invalid = true
				return
			}
			commit(parsed)
		})
	ui.Watch(input.Focused, func(focused, _ bool) {
		if !focused {
			return
		}
		before := v.part

		if name == mouthXField || name == mouthYField {
			v.part = 0
		} else if name != blinkField {
			v.part = 1
		}

		if before != v.part {
			binding.Changed()
		}
	})
	if draft.invalid {
		message := locales.AllowedRange() + ": 0…255"
		input.Error(message).Tooltip(message)
	}
	// Positions commit immediately, so undo belongs to the document history
	// while this field holds the focus.
	components.DocumentField(page.state, input)
	stepVal := draft.value
	binding.StepperInt(&stepVal, 0, 255, 1).
		Key(name + "_step").
		Style(style.Height(26)).
		Label(locales.Label(name)).
		Disabled(page.state.Busy).
		OnChange(func() {
			commit(stepVal)
			draft.text = strconv.FormatInt(draft.value, 10)
		})
}

func (page *Page) positionInputs(
	p *portrait.Portrait,
	v *viewState,
) {
	ui.Column().Style(style.Gap(8)).Children(func() {
		ui.Text(locales.Label("portrait_position")).
			Style(style.FontWeight(style.Bold))
		parts := []struct {
			label string
			name  string
		}{
			{mouthPart, mouthPart},
		}
		if p.HasEyes {
			parts = append(
				parts,
				struct {
					label string
					name  string
				}{
					"portrait_eyes",
					eyePart,
				},
			)
		}
		for _, part := range parts {
			ui.Row().Key(part.name).
				Style(style.Gap(6), style.Align(style.Center)).
				Children(func() {
					ui.Text(locales.Label(part.label)).
						Style(style.MinWidth(52))
					ui.Text("X").Style(style.FontSize(components.FontCaption))
					page.number(p, v, part.name+"_x")
					ui.Text("Y").Style(style.FontSize(components.FontCaption))
					page.number(p, v, part.name+"_y")
				})
		}
	})
}

func (page *Page) blinkInput(
	p *portrait.Portrait,
	v *viewState,
) {
	ui.Column().Style(style.Gap(8)).Children(func() {
		ui.Text(locales.Label(blinkField)).Style(style.FontWeight(style.Bold))
		label := fmt.Sprintf("%d", p.Blink)
		switch p.Blink {
		case 1:
			label = locales.Label("portrait_blink_normal")
		case 6:
			label = locales.Label("portrait_blink_closed")
		}
		if v.blinkValue != p.Blink || v.blinkLabel != label {
			v.blink, v.blinkLabel, v.blinkValue = label, label, p.Blink
		}
		options := []string{
			locales.Label("portrait_blink_normal"),
			locales.Label("portrait_blink_closed"),
		}
		if p.Blink != 1 && p.Blink != 6 {
			options = append(options, label)
		}
		binding.Choice(&v.blink, options).Key("blink").
			Style(style.Width(style.Percent(100))).
			Label(locales.PortraitTable() + " / " + locales.Label(blinkField)).
			Disabled(page.state.Busy).
			OnChange(func() {
				value := int64(p.Blink)
				if v.blink == locales.Label("portrait_blink_normal") {
					value = 1
				} else if v.blink == locales.Label("portrait_blink_closed") {
					value = 6
				}
				page.state.SetErr(page.state.Edit(func() error {
					return page.state.Session.Portraits.Set(
						p,
						map[string]int64{
							blinkField: value,
						},
					)
				}))
			})
	})
}

func (page *Page) inspector(p *portrait.Portrait, v *viewState) {
	page.inspectorErrors(p)
	page.inspectorSummary(p)
	if len(p.Fields) > 0 {
		page.inspectorSection(func() {
			page.positionInputs(p, v)
			if p.HasEyes {
				page.blinkInput(p, v)
			}
		})
	}
	if len(p.Palette) > 0 {
		page.inspectorSection(func() {
			page.paletteSection(p)
		})
	}
	page.inspectorSection(func() {
		page.usesSection(p)
	})
}

func (page *Page) inspectorSection(content func()) {
	ui.Column().
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(10), style.Padding(12, 0, 0, 0), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0)).
		Children(content)
}

func (page *Page) inspectorErrors(p *portrait.Portrait) {
	for _, resource := range p.Resources {
		if resource.Err != nil {
			ui.Text(locales.Label(resource.Label)+": "+components.ErrorText(resource.Err)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
		}
	}
}

func (page *Page) inspectorSummary(p *portrait.Portrait) {
	var specs []string
	if p.Main != nil {
		b := p.Main.Bounds()
		specs = append(
			specs,
			fmt.Sprintf(
				"%s %d×%d",
				locales.Label("portrait_main"),
				b.Dx(),
				b.Dy(),
			),
		)
	}
	if p.Mini != nil && !p.Entry.ClassCard {
		b := p.Mini.Bounds()
		specs = append(
			specs,
			fmt.Sprintf(
				"%s %d×%d",
				locales.Label("portrait_mini"),
				b.Dx(),
				b.Dy(),
			),
		)
	}
	if p.Sheet != nil {
		b := p.Sheet.Bounds()
		specs = append(
			specs,
			fmt.Sprintf(
				"%s %d×%d",
				locales.Label("portrait_sheet"),
				b.Dx(),
				b.Dy(),
			),
		)
	}
	ui.Column().
		Key("summary").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(4)).
		Children(func() {
			ui.Text(portraitKind(p.Entry)).
				Style(style.FontSize(components.FontCaption), style.FontWeight(600))
			if len(specs) > 0 {
				ui.Text(strings.Join(specs, " · ")).
					Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
			}
		})
}

func (page *Page) paletteSection(p *portrait.Portrait) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Row().
		Style(style.Width(style.Percent(100)), style.Align(style.Center)).
		Children(func() {
			ui.Text(locales.Label("portrait_palette")).
				Style(style.FontWeight(style.Bold), style.Grow(1))
			ui.Textf("%d", len(p.Palette)).
				Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
		})
	ui.Box().Key("swatches").
		Style(style.Columns(style.Repeat(8, style.Fr(1))), style.GapX(4), style.GapY(4), style.Width(style.Percent(
			100)), style.MinWidth(0)).
		Children(func() {
			for index, value := range p.Palette {
				hex := fmt.Sprintf("#%02X%02X%02X", value.R, value.G, value.B)
				tip := fmt.Sprintf("#%d  %s", index, hex)
				box := ui.Box().Key(index).
					Style(style.Width(style.Percent(100)), style.Height(26), style.Radius(max(t.Radius-2, 2)), style.Background(style.Hex(hex)), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
					Tooltip(tip)
				if index == 0 {
					color := style.Palette.TextMuted
					box.Tooltip(locales.Label("portrait_transparent") + " (" + hex + ")").
						DrawOver(func(p *ui.Painter, r ui.Rect) {
							p.Line(r.X, r.Y+r.H, r.X+r.W, r.Y, 1, color)
						})
				}
			}
		})
}

func (page *Page) usesSection(p *portrait.Portrait) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Row().
		Style(style.Width(style.Percent(100)), style.Align(style.Center)).
		Children(func() {
			ui.Text(locales.PortraitUses()).
				Style(style.FontWeight(style.Bold), style.Grow(1))
			if len(p.Entry.Uses) > 0 {
				ui.Textf("%d", len(p.Entry.Uses)).
					Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
			}
		})
	if len(p.Entry.Uses) == 0 {
		ui.Text(locales.PortraitNoKnownUses()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		return
	}
	ui.Column().
		Key("use-list").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(2)).
		Children(func() {
			for _, use := range p.Entry.Uses {
				label := page.useLabel(use)
				btn := ui.ButtonBase().Key(use).
					Style(style.Width(style.Percent(100)), style.Height(28), style.Padding(0, 8), style.Radius(t.Radius)).
					FocusRing(true).
					Label(label).
					Tooltip(locales.Label(use.Field)).
					Disabled(page.state.Busy).
					OnClick(binding.Action(func() {
						page.openRecord(records.Kind(use.Kind), use.ID)
					}))
				btn.Style(
					style.Hover(style.Background(style.Palette.SurfaceHover)),
					style.Pressed(
						style.Background(style.Palette.SurfacePressed),
					),
				)
				iconColor := style.Palette.TextMuted
				btn.Children(func() {
					ui.Row().
						Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).
						Children(func() {
							ui.Text(label).
								Style(style.FontSize(components.FontCaption), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
							ui.Icon(icons.Lucide.ArrowUpRight()).
								Style(style.Width(14), style.Height(14), style.TextColor(iconColor), style.NoShrink(true))
						})
				})
			}
		})
}

func (page *Page) useLabel(use graphics.Use) string {
	label := fmt.Sprintf("%s %02X", locales.Label(use.Kind), use.ID)
	table := page.state.Session.Records.Table(records.Kind(use.Kind))
	if table == nil {
		return label
	}
	for _, row := range table.Rows {
		if row.ID == use.ID && row.Name != "" {
			return label + " · " + row.Name
		}
	}
	return label
}
