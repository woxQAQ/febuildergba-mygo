package records

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (a *form) chapterFields(
	c *ui.Context,
	row records.Row,
	table *records.Table,
	available float32,
) {
	sections := make(map[string][]records.Field)
	groups := []string{records.GroupGeneral}
	for _, field := range table.Fields {
		group := field.Group
		if group == records.GroupBase {
			group = records.GroupGeneral
		}
		if group != records.GroupGeneral && group != records.GroupAdvanced &&
			sections[group] == nil {
			groups = append(groups, group)
		}
		sections[group] = append(sections[group], field)
	}
	groups = append(groups, records.GroupAdvanced)
	ui.Column(c.Key("chapter-fields")).
		WidthPercent(100).
		MinWidth(0).
		Gap(16).
		Children(func() {
			for _, group := range groups {
				fields := sections[group]
				if len(fields) == 0 {
					continue
				}
				var scalarFields, textFields []records.Field
				for _, field := range fields {
					if field.Text != text.NoRole &&
						group != records.GroupAdvanced {
						textFields = append(textFields, field)
					} else {
						scalarFields = append(scalarFields, field)
					}
				}
				ui.Column(c.Key(group)).
					WidthPercent(100).
					MinWidth(0).
					Gap(8).
					Children(func() {
						title := locales.Label(group)
						if group == records.GroupAdvanced {
							title = locales.Advanced()
						}
						components.SectionHeader(c, title, "", nil)
						if len(scalarFields) > 0 {
							components.FieldGrid(c.Key("scalars"), available, 190, 3).
								Children(func() {
									for _, field := range scalarFields {
										inputWidth := float32(56)
										if field.Width > 2 {
											inputWidth = 104
										} else if field.Width == 2 {
											inputWidth = 72
										}
										a.inlineField(
											c,
											records.Chapters,
											row,
											field,
											inputWidth,
											0,
											group == records.GroupAdvanced,
										)
									}
								})
						}
						if len(textFields) > 0 {
							components.FieldGrid(c.Key("texts"), available, 300, 2).
								Children(func() {
									for _, field := range textFields {
										a.textReferenceField(
											c,
											records.Chapters,
											row,
											field,
										)
									}
								})
						}
					})
			}
		})
}
