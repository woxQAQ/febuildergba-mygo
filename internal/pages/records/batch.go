package records

import (
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type batchDraft struct {
	field    string
	choice   string
	value    string
	language string
	err      error
}

func (p *pane) selectedIDs(rows []records.Row) []int {
	return ui.Untrack(func() []int {
		var ids []int
		for _, row := range rows {
			if p.chosen.Has(row.ID) {
				ids = append(ids, row.ID)
			}
		}
		return ids
	})
}

func (a *Page) batchEditor(table *records.Table, ids []int) {
	p := &a.panes[a.tab]
	b := &p.batch
	labels := make([]string, len(table.Fields))
	var selected *records.Field
	for i := range table.Fields {
		f := &table.Fields[i]
		labels[i] = locales.Label(f.Group) + " / " + locales.Label(f.ID)
		if f.ID == b.field {
			selected = f
		}
	}
	if b.language != i18n.Locale() {
		for i, f := range table.Fields {
			if f.ID == b.field {
				b.choice = labels[i]
			}
		}
		b.language = i18n.Locale()
	}
	value, parseErr := input.ParseInteger(b.value)
	valid := selected != nil && parseErr == nil
	if selected != nil {
		low, high := selected.Bounds()
		valid = valid && value >= low && value <= high
	}
	ui.Column().
		Key("batch").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Padding(16), style.Gap(12)).
		Children(func() {
			components.PageHeader(components.PageHeaderOptions{
				Title: locales.BatchTitle(len(ids)),
				Help:  locales.BatchScope(),
				Actions: func() {
					ui.Button(locales.BatchExit()).Key("batch-exit").
						Disabled(a.state.Busy).
						OnClick(binding.Action(func() {
							p.chosen.Clear()
							if len(ids) > 0 {
								p.chosen.Add(ids[0])
							}
							p.batch.err = nil
						}))
				},
			})
			components.FieldFlow().Children(func() {
				components.FieldCell(locales.BatchField(), "", func() {
					binding.Choice(&b.choice, labels).
						Style(style.Width(style.Fill)).
						Label(locales.BatchField()).
						Disabled(a.state.Busy).
						OnChange(func() {
							for i, label := range labels {
								if label == b.choice {
									b.field = table.Fields[i].ID
									b.value = ""
									b.err = nil
									break
								}
							}
						})
				}).Style(style.Basis(280)).Style(style.Grow(1)).Style(style.MaxWidth(420)).Style(style.MaxWidth(style.Percent(100)))
				components.FieldCell(locales.BatchValue(), "", func() {
					components.TextDraft(
						a.state,
						binding.Text(&b.value, ui.TextInput).
							Placeholder(locales.BatchValue()).
							Label(locales.BatchValue()).
							Style(style.Width(style.Fill)).
							Disabled(a.state.Busy || selected == nil),
					)
				}).Style(style.Width(160)).Style(style.MaxWidth(style.Percent(100)))
				ui.PrimaryButton(locales.ApplyBatch()).
					Disabled(a.state.Busy || !valid).
					OnClick(binding.Action(func() {
						a.applyBatch()
					}))
			})
			if selected != nil {
				low, high := selected.Bounds()
				ui.Textf("%s: %d…%d", locales.AllowedRange(), low, high).
					Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
			}
			components.InlineError(b.err)
			cols := []ui.TableColumn{
				{
					ID:    "id",
					Title: "ID",
					Width: 48,
				},
				{
					ID:    "name",
					Title: locales.Name(),
				},
				{
					ID:    "before",
					Title: locales.Before(),
					Width: 100,
				},
				{
					ID:    "after",
					Title: locales.After(),
					Width: 100,
				},
			}
			binding.Table(nil, cols, len(ids), func(row, col int) {
				id := ids[row]
				switch col {
				case 0:
					ui.Textf("%02X", id).Style(style.FontFeatures("tnum"))
				case 1:
					for _, record := range table.Rows {
						if record.ID == id {
							ui.Text(record.Name).Style(style.SingleLine(true))
							break
						}
					}
				case 2:
					if selected != nil {
						before, err := a.state.Session.Records.Value(
							table.Kind,
							id,
							selected.ID,
						)
						if err == nil {
							ui.Textf("%d", before).
								Style(style.FontFeatures("tnum"))
						}
					}
				case 3:
					if valid {
						ui.Textf("%d", value).Style(style.FontFeatures("tnum"))
					}
				}
			}).Style(style.Grow(1), style.MinHeight(0)).Label(locales.BatchPreview())
		})
}

func (a *Page) applyBatch() {
	if a.state.Busy || a.state.Session == nil || a.tab >= len(a.panes) {
		return
	}
	p := &a.panes[a.tab]
	ids := p.selectedIDs(a.rows())
	if len(ids) < 2 {
		p.batch.err = edit.ErrField
		return
	}
	value, err := input.ParseInteger(p.batch.value)
	if err != nil {
		p.batch.err = edit.ErrValue
		return
	}
	p.batch.err = a.state.ApplyDraft(func() error {
		return a.state.Session.Records.Set(
			records.Kinds[a.tab],
			ids,
			p.batch.field,
			value,
		)
	})
	if p.batch.err == nil {
		a.state.SetErr(nil)
	}
}
