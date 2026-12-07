package records

import (
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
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
	var ids []int
	for _, row := range rows {
		if p.chosen.Has(row.ID) {
			ids = append(ids, row.ID)
		}
	}
	return ids
}

func (a *Page) batchEditor(c *ui.Context, table *records.Table, ids []int) {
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
	available := components.ContentWidth(c, a.state, p.sidebar.Width(), 32)
	ui.Column(c.Key("batch")).Fill().MinHeight(0).Padding(16).Children(func() {
		components.FormMeasure(c.Key("batch-measure"), available, 760).
			Grow(1).
			MinHeight(0).
			Gap(12).
			Children(func() {
				components.PageHeader(c.Key("batch-header"), components.PageHeaderOptions{
					Title: locales.BatchTitle(len(ids)),
					Help:  locales.BatchScope(),
					Actions: func() {
						ui.Button(c.Key("batch-exit"), locales.BatchExit()).
							Disabled(a.state.Busy).
							OnClick(func() {
								p.chosen.Clear()
								if len(ids) > 0 {
									p.chosen.Add(ids[0])
								}
								p.batch.err = nil
							})
					},
				})
				components.FieldFlow(c.Key("batch-controls")).Children(func() {
					components.FieldCell(c.Key("batch-field"), locales.BatchField(), "", func() {
						ui.Select(c, &b.choice, labels).
							FillWidth().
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
					}).Basis(280).Grow(1).MaxWidth(420).MaxWidthPercent(100)
					components.FieldCell(c.Key("batch-value"), locales.BatchValue(), "", func() {
						components.TextDraft(
							a.state,
							ui.TextInput(c, &b.value).
								Label(locales.BatchValue()).
								Placeholder(locales.BatchValue()).
								FillWidth().
								Disabled(a.state.Busy || selected == nil),
						)
					}).Width(160).MaxWidthPercent(100)
					ui.PrimaryButton(c, locales.ApplyBatch()).
						Disabled(a.state.Busy || !valid).
						OnClick(func() {
							a.applyBatch()
						})
				})
				if selected != nil {
					low, high := selected.Bounds()
					ui.Textf(c, "%s: %d…%d", locales.AllowedRange(), low, high).
						FontSize(components.FontCaption).
						FontFeatures("tnum").
						TextColor(c.Theme().TextMuted)
				}
				components.InlineError(c, b.err)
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
				ui.Table(c, nil, cols, len(ids), func(row, col int) {
					id := ids[row]
					switch col {
					case 0:
						ui.Textf(c, "%02X", id).FontFeatures("tnum")
					case 1:
						for _, record := range table.Rows {
							if record.ID == id {
								ui.Text(c, record.Name).SingleLine()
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
								ui.Textf(c, "%d", before).FontFeatures("tnum")
							}
						}
					case 3:
						if valid {
							ui.Textf(c, "%d", value).FontFeatures("tnum")
						}
					}
				}).Grow(1).MinHeight(0).Label(locales.BatchPreview())
			})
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
	p.batch.err = a.state.Edit(func() error {
		return a.state.Session.Records.Set(
			records.Kinds[a.tab],
			ids,
			p.batch.field,
			value,
		)
	})
	if p.batch.err == nil {
		a.state.HistoryEpoch++
		a.state.SetErr(nil)
	}
}
