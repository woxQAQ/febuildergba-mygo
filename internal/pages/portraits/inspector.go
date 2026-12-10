package portraits

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/graphics"
	"github.com/woxQAQ/febuildergba-mygo/game/portrait"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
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
	c *ui.Context,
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
	input := ui.TextInput(c.Key(name), &draft.text).
		Width(64).
		Height(26).
		Padding(3, 6).
		FontFeatures("tnum").
		TextAlign(ui.End).
		Label(locales.Label(name)).
		Disabled(page.state.Busy).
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
				k.SetText(strconv.FormatInt(current, 10))
			}
			return true
		}).
		OnChange(func() {
			parsed, err := input.ParseInteger(draft.text)
			if err != nil || parsed < 0 || parsed > 255 {
				draft.invalid = true
				return
			}
			commit(parsed)
		})
	if input.Focused() {
		if name == mouthXField || name == mouthYField {
			v.part = 0
		} else if name != blinkField {
			v.part = 1
		}
	}
	if draft.invalid {
		message := locales.AllowedRange() + ": 0…255"
		input.Error(message).Tooltip(message)
	}
	// Positions commit immediately, so undo belongs to the document history
	// while this field holds the focus.
	components.DocumentField(page.state, input)
}

func (page *Page) positionInputs(
	c *ui.Context,
	p *portrait.Portrait,
	v *viewState,
) {
	ui.Column(c).Gap(8).Children(func() {
		ui.Text(c, locales.Label("portrait_position")).Bold()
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
			ui.Row(c.Key(part.name)).
				Gap(6).
				AlignItems(ui.Center).
				Children(func() {
					ui.Text(c, locales.Label(part.label)).
						MinWidth(52)
					ui.Text(c, "X").FontSize(components.FontCaption)
					page.number(c, p, v, part.name+"_x")
					ui.Text(c, "Y").FontSize(components.FontCaption)
					page.number(c, p, v, part.name+"_y")
				})
		}
	})
}

func (page *Page) blinkInput(
	c *ui.Context,
	p *portrait.Portrait,
	v *viewState,
) {
	ui.Column(c).Gap(8).Children(func() {
		ui.Text(c, locales.Label(blinkField)).Bold()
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
		ui.Select(c.Key("blink"), &v.blink, options).
			WidthPercent(100).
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

func (page *Page) inspector(c *ui.Context, p *portrait.Portrait, v *viewState) {
	page.inspectorErrors(c, p)
	page.inspectorSummary(c, p)
	if len(p.Fields) > 0 {
		page.inspectorSection(c.Key("position"), func() {
			page.positionInputs(c, p, v)
			if p.HasEyes {
				page.blinkInput(c, p, v)
			}
		})
	}
	if len(p.Palette) > 0 {
		page.inspectorSection(c.Key("palette"), func() {
			page.paletteSection(c, p)
		})
	}
	page.inspectorSection(c.Key("uses"), func() {
		page.usesSection(c, p)
	})
}

func (page *Page) inspectorSection(c *ui.Context, content func()) {
	ui.Column(c).
		WidthPercent(100).
		MinWidth(0).
		Gap(10).
		Padding(12, 0, 0, 0).
		BorderWidth(1, 0, 0, 0).
		BorderColor(c.Theme().Border).
		Children(content)
}

func (page *Page) inspectorErrors(c *ui.Context, p *portrait.Portrait) {
	for _, resource := range p.Resources {
		if resource.Err != nil {
			ui.Text(c, locales.Label(resource.Label)+": "+components.ErrorText(resource.Err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
	}
}

func (page *Page) inspectorSummary(c *ui.Context, p *portrait.Portrait) {
	var specs []string
	if p.Main != nil {
		b := p.Main.Bounds()
		specs = append(specs, fmt.Sprintf("%s %d×%d", locales.Label("portrait_main"), b.Dx(), b.Dy()))
	}
	if p.Mini != nil && !p.Entry.ClassCard {
		b := p.Mini.Bounds()
		specs = append(specs, fmt.Sprintf("%s %d×%d", locales.Label("portrait_mini"), b.Dx(), b.Dy()))
	}
	if p.Sheet != nil {
		b := p.Sheet.Bounds()
		specs = append(specs, fmt.Sprintf("%s %d×%d", locales.Label("portrait_sheet"), b.Dx(), b.Dy()))
	}
	ui.Column(c.Key("summary")).WidthPercent(100).MinWidth(0).Gap(4).Children(func() {
		ui.Text(c, portraitKind(p.Entry)).
			FontSize(components.FontCaption).
			FontWeight(600)
		if len(specs) > 0 {
			ui.Text(c, strings.Join(specs, " · ")).
				FontSize(components.FontCaption).
				FontFeatures("tnum").
				TextColor(c.Theme().TextMuted)
		}
	})
}

func (page *Page) paletteSection(c *ui.Context, p *portrait.Portrait) {
	t := c.Theme()
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.Label("portrait_palette")).Bold().Grow(1)
		ui.Textf(c, "%d", len(p.Palette)).
			FontSize(components.FontCaption).
			FontFeatures("tnum").
			TextColor(t.TextMuted)
	})
	ui.Grid(c.Key("swatches")).
		Columns(8).
		GapX(4).
		GapY(4).
		WidthPercent(100).
		MinWidth(0).
		Children(func() {
			for index, value := range p.Palette {
				hex := fmt.Sprintf("#%02X%02X%02X", value.R, value.G, value.B)
				tip := fmt.Sprintf("#%d  %s", index, hex)
				box := ui.Box(c.Key(index)).
					WidthPercent(100).
					Height(26).
					Radius(max(t.Radius-2, 2)).
					Background(ui.Hex(hex)).
					Border(1, t.Border).
					Tooltip(tip)
				if index == 0 {
					color := t.TextMuted
					box.Tooltip(locales.Label("portrait_transparent") + " (" + hex + ")").
						DrawOver(func(p *ui.Painter, r ui.Rect) {
							p.Line(r.X, r.Y+r.H, r.X+r.W, r.Y, 1, color)
						})
				}
			}
		})
}

func (page *Page) usesSection(c *ui.Context, p *portrait.Portrait) {
	t := c.Theme()
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.PortraitUses()).Bold().Grow(1)
		if len(p.Entry.Uses) > 0 {
			ui.Textf(c, "%d", len(p.Entry.Uses)).
				FontSize(components.FontCaption).
				FontFeatures("tnum").
				TextColor(t.TextMuted)
		}
	})
	if len(p.Entry.Uses) == 0 {
		ui.Text(c, locales.PortraitNoKnownUses()).
			FontSize(components.FontCaption).
			TextColor(t.TextMuted)
		return
	}
	ui.Column(c.Key("use-list")).WidthPercent(100).MinWidth(0).Gap(2).Children(func() {
		for _, use := range p.Entry.Uses {
			label := page.useLabel(use)
			btn := ui.ButtonBase(c.Key(use)).
				WidthPercent(100).
				Height(28).
				Padding(0, 8).
				Radius(t.Radius).
				FocusRing(true).
				Label(label).
				Tooltip(locales.Label(use.Field)).
				Disabled(page.state.Busy).
				OnClick(func() {
					page.openRecord(records.Kind(use.Kind), use.ID)
				})
			if !page.state.Busy {
				if btn.Pressed() {
					btn.Background(t.SurfacePressed)
				} else if btn.Hovered() {
					btn.Background(t.SurfaceHover)
				}
			}
			iconColor := t.TextMuted
			if !page.state.Busy && btn.Hovered() {
				iconColor = t.Accent
			}
			btn.Children(func() {
				ui.Row(c).
					WidthPercent(100).
					MinWidth(0).
					Gap(6).
					AlignItems(ui.Center).
					Children(func() {
						ui.Text(c, label).
							FontSize(components.FontCaption).
							SingleLine().
							Grow(1).
							MinWidth(0)
						ui.Icon(c, icons.Lucide.ArrowUpRight()).
							Size(14, 14).
							TextColor(iconColor).
							Shrink(0)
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
