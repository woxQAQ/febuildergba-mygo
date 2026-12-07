package patches

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// installStruct edits one record of a STRUCT definition's table. The legacy page
// lists the records and shows their fields; this one opens a record by index and
// edits its fields, writing the changed bytes as one undoable edit.
func (p *Page) installStruct(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "STRUCT")
	table := st.structTable(editor, definition)
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstallStruct()).Bold()
		if st.err != nil && st.structDraft == nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger).
				Selectable()
			return
		}
		if table == nil || st.structDraft == nil {
			ui.Text(c, components.ErrorText(rom.ErrStale)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
			return
		}
		draft := st.structDraft
		definitionDefinition := definition
		current := draft.Current(editor)
		components.CanvasToolbar(
			c.Key("struct-toolbar"),
			func() {
				ui.Text(c, locales.PatchesInstallRecord()).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted)
				components.TextDraft(
					p.state,
					ui.TextInput(c.Key("record-index"), &st.record).
						Width(68).
						Height(26).
						Padding(3, 6).
						FontFeatures("tnum").TextAlign(ui.End).
						Label(locales.PatchesInstallRecord()).
						Tooltip(locales.PatchesInstallRecordHelp()).
						Disabled(p.state.Busy || !current),
				)
				ui.Button(c, locales.PatchesInstallRecordOpen()).
					Disabled(p.state.Busy || !current).
					OnClick(func() {
						record, err := input.ParseInteger(st.record)
						if err != nil {
							st.err = err
							return
						}
						idx := int(record)
						st.openRecord(editor, definition, idx)
						if idx >= 0 && idx < table.Count {
							st.page = (idx / structRecordPage) * structRecordPage
						}
					})
			},
			func() {
				p.structExpand(c, editor, definition, st, table)
			},
			func() {
				p.structData(c, editor, definition, st)
			},
		)
		ui.Textf(c, "%s 0x%08X · %d×%d B",
			locales.PatchesInstallTable(),
			draft.Address(),
			table.Count,
			table.Size,
		).
			FontSize(components.FontCaption).
			Font("monospace").
			TextColor(c.Theme().TextMuted)
		p.structList(c, editor, definition, st, table)
		fields := draft.Fields()
		values := draft.Values()
		// Field values that name a record or a text show that name beside them.
		references := links{
			session: p.state.Session,
		}
		components.FieldFlow(c.Key("struct-fields")).Children(func() {
			for position, field := range fields {
				label := structFieldLabel(field, position)
				help := fmt.Sprintf("%s (%d B)", label, field.Width)
				options := p.comboOptions(definitionDefinition, field.Kind)
				cell := components.FieldCell(c.Key(position), label, help, func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						if len(options) > 0 {
							p.structCombo(c, st, draft, position, options, current)
							return
						}
						components.TextDraft(
							p.state,
							ui.TextInput(c.Key("input"), &st.inputs[position]).
								Grow(1).
								MinWidth(0).
								Height(26).
								Padding(3, 6).
								FontFeatures("tnum").TextAlign(ui.End).
								Label(label).
								Tooltip(help).
								Disabled(p.state.Busy || !current).
								OnChange(func() {
									st.plan = nil
									value, err := input.ParseInteger(st.inputs[position])
									if err != nil {
										st.err = err
										return
									}
									// The draft refuses a value wider than the field.
									converted := uint32(
										value,
									) // #nosec G115 -- width checked by Set.
									if err = draft.Set(position, converted); err != nil {
										st.err = err
										return
									}
									st.err = nil
								}),
						)
						if thumb := st.thumbnail(references, field.Kind,
							values[position]); thumb != nil {
							ui.Image(c, thumb).
								Size(24, 24).
								Shrink(0).
								Label(label)
						}
					})
					if name, ok := references.Label(field.Kind,
						values[position]); ok && name != "" {
						ui.Text(c, name).
							FontSize(components.FontCaption).
							TextColor(c.Theme().TextMuted).
							SingleLine().
							Selectable()
					}
				})
				if len(options) > 0 {
					cell.Basis(220).Grow(1).MaxWidth(320).MaxWidthPercent(100)
				} else {
					w := float32(116)
					if field.Width >= 4 {
						w = 148
					}
					cell.Width(w).MaxWidthPercent(100)
				}
				_ = values
			}
		})
		if st.err != nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger).
				Selectable()
		}
		ui.Row(c).Wrap().Gap(8).Children(func() {
			ui.Button(c, locales.PatchesPreviewInstall()).
				Disabled(p.state.Busy || !current || !draft.Modified()).
				OnClick(func() {
					st.plan, st.err = editor.PlanStructWrite(draft)
				})
			if draft.Modified() || !current {
				ui.Button(c, locales.DeployReload()).
					Disabled(p.state.Busy).
					OnClick(func() {
						record := st.record
						st.reset()
						st.openRecord(editor, definition, atoiOrZero(record))
					})
			}
		})
		if st.plan != nil {
			p.installPlan(
				c,
				st.plan,
				locales.PatchesInstallStructScope(),
				func() {
					st.err = p.commitInstall(st.plan)
					if st.err == nil {
						record := st.record
						st.reset()
						st.openRecord(editor, definition, atoiOrZero(record))
					}
				},
				func() {
					st.plan = nil
				},
			)
		}
	})
}

// structRecordPage is how many records the list shows at a time.
const structRecordPage = 16

// structList shows the records around the one being edited. The legacy page keeps
// a scrolling list named through LISTNAME; this one pages through indices and names
// each record by the value of its first field.
func (p *Page) structList(
	c *ui.Context,
	editor *patch.Editor,
	definition *patch.Definition,
	st *installState,
	table *patch.StructTable,
) {
	snapshot := p.state.Session.Document.Snapshot().Data
	from := min(st.page, table.Count-1)
	to := min(from+structRecordPage, table.Count)
	ui.Row(c.Key("struct-pager")).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.PatchesInstallRecords(strconv.Itoa(from),
			strconv.Itoa(to), strconv.Itoa(table.Count))).
			FontSize(components.FontCaption).
			FontFeatures("tnum").
			TextColor(c.Theme().TextMuted)
		ui.Button(c.Key("prev"), locales.PatchesRecordsPrev()).
			Disabled(p.state.Busy || from == 0).
			OnClick(func() {
				st.page = max(0, from-structRecordPage)
			})
		ui.Button(c.Key("next"), locales.PatchesRecordsNext()).
			Disabled(p.state.Busy || to >= table.Count).
			OnClick(func() {
				st.page = to
			})
	})
	ui.Row(c.Key("struct-records")).Wrap().Gap(4).Children(func() {
		for index := from; index < to; index++ {
			record := index
			name := fmt.Sprintf("#%d %s", index,
				p.structRecordName(snapshot, definition, table, index))
			ui.Button(c.Key(record), name).
				Selected(record == st.structDraft.Index()).
				Disabled(p.state.Busy).
				OnClick(func() {
					st.record = strconv.Itoa(record)
					st.openRecord(editor, definition, record)
				})
		}
	})
}

// structData exchanges a definition's records as the data file the patch maker ships:
// exporting writes them out, importing writes them back as one undoable edit.
func (p *Page) structData(
	c *ui.Context,
	editor *patch.Editor,
	definition *patch.Definition,
	st *installState,
) {
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Button(c, locales.PatchesExportRecords()).
			Disabled(p.state.Busy || p.actions.ExportPatchData == nil).
			OnClick(func() {
				content, err := editor.ExportStruct(definition)
				if err != nil {
					st.err = err
					return
				}
				p.actions.ExportPatchData(
					patch.StructDataName(definition),
					content,
				)
			})
		ui.Button(c, locales.PatchesImportRecords()).
			Disabled(p.state.Busy || p.actions.ImportPatchData == nil).
			OnClick(func() {
				if p.actions.ImportPatchData == nil {
					return
				}
				p.actions.ImportPatchData(func(content []byte, err error) {
					if err != nil {
						st.err = err
						return
					}
					if len(content) == 0 {
						return
					}
					st.plan, st.err = editor.PlanStructImport(
						definition,
						content,
					)
				})
			})
	})
}

// structExpand grows the table past the end of the image and repoints its slot,
// which is what the pinned page's list expansion does. A table given by address
// cannot move, so it cannot grow.
func (p *Page) structExpand(
	c *ui.Context,
	editor *patch.Editor,
	definition *patch.Definition,
	st *installState,
	table *patch.StructTable,
) {
	spec := definition.Install.Struct
	if spec.Pointer == "" {
		return
	}
	if st.expand == "" {
		st.expand = strconv.Itoa(table.Count)
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.PatchesInstallExpand()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		components.TextDraft(
			p.state,
			ui.TextInput(c, &st.expand).
				Width(68).
				Height(26).
				Padding(3, 6).
				FontFeatures("tnum").TextAlign(ui.End).
				Label(locales.PatchesInstallExpand()).
				Tooltip(locales.PatchesInstallExpandHelp()).
				Disabled(p.state.Busy),
		)
		ui.Button(c, locales.PatchesInstallExpandRun()).
			Disabled(p.state.Busy).
			OnClick(func() {
				count, err := input.ParseInteger(st.expand)
				if err != nil {
					st.err = err
					return
				}
				st.plan, st.err = editor.PlanStructExpand(
					definition,
					int(count),
				)
			})
	})
}

// structRecordName names a record the way the definition asks: the field LISTNAME
// names, shown as text when it names a text ID, otherwise by the value of the record's
// widest field.
func (p *Page) structRecordName(
	image []byte,
	definition *patch.Definition,
	table *patch.StructTable,
	index int,
) string {
	if field, ok := table.ListField(definition.Install.Struct.ListName); ok {
		if value, found := table.ListValue(image, index, field); found {
			if strings.EqualFold(field.Kind, "TEXT") {
				// A text ID is sixteen bits; a wider value is not one.
				text, err := p.state.Session.Texts.Value(uint16(value & 0xFFFF))
				if err == nil && text.Plain != "" {
					return text.Plain
				}
			}
			return fmt.Sprintf("%0*X", field.Width*2, value)
		}
	}
	return widestFieldName(image, table, index)
}

// widestFieldName names a record by its widest field.
func widestFieldName(
	image []byte,
	table *patch.StructTable,
	index int,
) string {
	values, err := table.Values(image, index)
	if err != nil || len(values) == 0 {
		return "?"
	}
	widest := 0
	for position, field := range table.Fields {
		if field.Width > table.Fields[widest].Width {
			widest = position
		}
	}
	return fmt.Sprintf("%0*X", table.Fields[widest].Width*2, values[widest])
}

// comboOptions reads the resource a field's kind names, if it names one.
func (p *Page) comboOptions(
	definition *patch.Definition,
	kind string,
) []patch.ComboOption {
	if !strings.HasPrefix(strings.TrimSpace(kind), "$COMBO") {
		return nil
	}
	catalog := patch.Catalog{
		FS: patch.Bundled(),
	}
	options, err := catalog.ComboOptions(definition, kind)
	if err != nil {
		return nil
	}
	return options
}

// structCombo shows a field whose kind names a resource as a choice among its
// entries, which is what the pinned page's COMBO control does. The field's input holds
// the chosen label, and the value follows from the resource.
func (p *Page) structCombo(
	c *ui.Context,
	st *installState,
	draft *patch.StructDraft,
	position int,
	options []patch.ComboOption,
	current bool,
) {
	labels := make([]string, 0, len(options))
	byLabel := make(map[string]uint32, len(options))
	value := draft.Values()[position]
	for _, option := range options {
		labels = append(labels, option.Label)
		byLabel[option.Label] = option.Value
		if option.Value == value {
			st.inputs[position] = option.Label
		}
	}
	ui.Select(c, &st.inputs[position], labels).
		Grow(1).
		MinWidth(0).
		MaxWidthPercent(100).
		Label(structFieldLabel(draft.Fields()[position], position)).
		Disabled(p.state.Busy || !current).
		OnChange(func() {
			chosen, ok := byLabel[st.inputs[position]]
			if !ok {
				return
			}
			st.plan = nil
			if err := draft.Set(position, chosen); err != nil {
				st.err = err
				return
			}
			st.err = nil
		})
}

// thumbnail returns the picture a field names, decoding it once per value. The
// section renders every frame, so a picture that is already known is reused.
func (st *installState) thumbnail(
	references links,
	kind string,
	value uint32,
) *ui.Bitmap {
	key := strings.ToUpper(
		strings.TrimSpace(kind),
	) + ":" + strconv.FormatUint(
		uint64(value),
		16,
	)
	if thumb, seen := st.thumbs[key]; seen {
		return thumb
	}
	thumb := references.Thumbnail(kind, value)
	if st.thumbs == nil {
		st.thumbs = make(map[string]*ui.Bitmap)
	}
	st.thumbs[key] = thumb
	return thumb
}

// structTable resolves the definition's table once per draft, so the section can
// report the geometry before a record is opened.
func (st *installState) structTable(
	editor *patch.Editor,
	definition *patch.Definition,
) *patch.StructTable {
	if st.structDraft == nil {
		if st.record == "" {
			st.record = "0"
		}
		st.openRecord(editor, definition, atoiOrZero(st.record))
	}
	if st.structDraft == nil {
		return nil
	}
	return st.structDraft.Table()
}

// openRecord replaces the draft with the record at the given index.
func (st *installState) openRecord(
	editor *patch.Editor,
	definition *patch.Definition,
	index int,
) {
	draft, err := editor.NewStructDraft(definition, index)
	if err != nil {
		st.structDraft, st.plan, st.err = nil, nil, err
		return
	}
	st.structDraft, st.plan, st.err = draft, nil, nil
	st.inputs = make([]string, len(draft.Values()))
	for position, value := range draft.Values() {
		st.inputs[position] = fmt.Sprintf("0x%X", value)
	}
}

// reset clears the section's draft state.
func (st *installState) reset() {
	st.structDraft, st.plan, st.err, st.inputs = nil, nil, nil, nil
}

// structFieldLabel names a field: the operator's language first, the definition's
// own name second, and the type and offset when the definition carries neither.
func structFieldLabel(field patch.StructField, position int) string {
	locale := i18n.Locale()
	base := i18n.Base(locale)
	for _, candidate := range []string{locale, base, "en", "ja", "zh"} {
		if label := field.Labels[candidate]; label != "" {
			return label
		}
	}
	return fmt.Sprintf("%s%d", field.Type, field.Offset)
}

// atoiOrZero parses an input value, falling back to the first record.
func atoiOrZero(text string) int {
	value, err := input.ParseInteger(text)
	if err != nil {
		return 0
	}
	return int(value)
}
