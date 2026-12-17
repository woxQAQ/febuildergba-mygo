package patches

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// installStruct edits one record of a STRUCT definition's table. The legacy page
// lists the records and shows their fields; this one opens a record by index and
// edits its fields, writing the changed bytes as one undoable edit.
func (p *Page) installStruct(
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "STRUCT")
	table := st.structTable(editor, definition)
	ui.Column().Key("install").Style(style.Gap(8)).Children(func() {
		ui.Text(locales.PatchesInstallStruct()).
			Style(style.FontWeight(style.Bold))
		if st.err != nil && st.structDraft == nil {
			ui.Text(components.ErrorText(st.err)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger)).
				Selectable()
			return
		}
		if table == nil || st.structDraft == nil {
			ui.Text(components.ErrorText(rom.ErrStale)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			return
		}
		draft := st.structDraft
		definitionDefinition := definition
		current := draft.Current(editor)
		components.CanvasToolbar(
			func() {
				ui.Text(locales.PatchesInstallRecord()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
				components.TextDraft(
					p.state,
					binding.Text(&st.record, ui.TextInput).Key("record-index").
						Style(style.Width(68), style.Height(26), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).
						Label(locales.PatchesInstallRecord()).
						Tooltip(locales.PatchesInstallRecordHelp()).
						Disabled(p.state.Busy || !current),
				)
				ui.Button(locales.PatchesInstallRecordOpen()).
					Disabled(p.state.Busy || !current).
					OnClick(binding.Action(func() {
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
					}))
			},
			func() {
				p.structExpand(editor, definition, st, table)
			},
			func() {
				p.structData(editor, definition, st)
			},
		)
		ui.Textf("%s 0x%08X · %d×%d B",
			locales.PatchesInstallTable(),
			draft.Address(),
			table.Count,
			table.Size,
		).
			Style(style.FontSize(components.FontCaption), style.Font("monospace"), style.TextColor(style.Palette.TextMuted))
		p.structList(editor, definition, st, table)
		fields := draft.Fields()
		values := draft.Values()
		// Field values that name a record or a text show that name beside them.
		references := links{
			session: p.state.Session,
		}
		components.FieldFlow().Children(func() {
			for position, field := range fields {
				label := structFieldLabel(field, position)
				help := fmt.Sprintf("%s (%d B)", label, field.Width)
				options := p.comboOptions(definitionDefinition, field.Kind)
				cell := components.FieldCell(label, help, func() {
					ui.Row().
						Style(style.Gap(6), style.Align(style.Center)).
						Children(func() {
							if len(options) > 0 {
								p.structCombo(
									st,
									draft,
									position,
									options,
									current,
								)
								return
							}
							components.TextDraft(
								p.state,
								binding.Text(&st.inputs[position], ui.TextInput).
									Key("input").
									Style(style.Grow(1), style.MinWidth(0), style.Height(26), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).
									Label(label).
									Tooltip(help).
									Disabled(p.state.Busy || !current).
									OnChange(func() {
										st.plan = nil
										value, err := input.ParseInteger(
											st.inputs[position],
										)
										if err != nil {
											st.err = err
											return
										}
										// The draft refuses a value wider than the field.
										converted := uint32(
											value,
										) // #nosec G115 -- width checked by Set.
										if err = draft.Set(
											position,
											converted,
										); err != nil {
											st.err = err
											return
										}
										st.err = nil
									}),
							)
							if thumb := st.thumbnail(references, field.Kind,
								values[position]); thumb != nil {
								ui.Image(thumb).
									Style(style.Width(24), style.Height(24), style.NoShrink(true)).
									Label(label)
							}
						})
					if name, ok := references.Label(field.Kind,
						values[position]); ok && name != "" {
						ui.Text(name).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).
							Selectable()
					}
				})
				if len(options) > 0 {
					cell.Style(style.Basis(220)).
						Style(style.Grow(1)).
						Style(style.MaxWidth(320)).
						Style(style.MaxWidth(style.Percent(100)))
				} else {
					w := float32(116)
					if field.Width >= 4 {
						w = 148
					}
					cell.Style(style.Width(w)).
						Style(style.MaxWidth(style.Percent(100)))
				}
				_ = values
			}
		})
		if st.err != nil {
			ui.Text(components.ErrorText(st.err)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger)).
				Selectable()
		}
		ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
			ui.Button(locales.PatchesPreviewInstall()).
				Disabled(p.state.Busy || !current || !draft.Modified()).
				OnClick(binding.Action(func() {
					st.plan, st.err = editor.PlanStructWrite(draft)
				}))
			if draft.Modified() || !current {
				ui.Button(locales.DeployReload()).
					Disabled(p.state.Busy).
					OnClick(binding.Action(func() {
						record := st.record
						st.reset()
						st.openRecord(editor, definition, atoiOrZero(record))
					}))
			}
		})
		if st.plan != nil {
			p.installPlan(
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
	editor *patch.Editor,
	definition *patch.Definition,
	st *installState,
	table *patch.StructTable,
) {
	snapshot := p.state.Session.Document.Snapshot().Data
	from := min(st.page, table.Count-1)
	to := min(from+structRecordPage, table.Count)
	ui.Row().
		Key("struct-pager").
		Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
		Children(func() {
			ui.Text(locales.PatchesInstallRecords(strconv.Itoa(from),
				strconv.Itoa(to), strconv.Itoa(table.Count))).
				Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
			ui.Button(locales.PatchesRecordsPrev()).Key("prev").
				Disabled(p.state.Busy || from == 0).
				OnClick(binding.Action(func() {
					st.page = max(0, from-structRecordPage)
				}))
			ui.Button(locales.PatchesRecordsNext()).Key("next").
				Disabled(p.state.Busy || to >= table.Count).
				OnClick(binding.Action(func() {
					st.page = to
				}))
		})
	ui.Row().
		Key("struct-records").
		Style(style.Wrap(true), style.Gap(4)).
		Children(func() {
			for index := from; index < to; index++ {
				record := index
				name := fmt.Sprintf("#%d %s", index,
					p.structRecordName(snapshot, definition, table, index))
				ui.Button(name).Key(record).
					Selected(record == st.structDraft.Index()).
					Disabled(p.state.Busy).
					OnClick(binding.Action(func() {
						st.record = strconv.Itoa(record)
						st.openRecord(editor, definition, record)
					}))
			}
		})
}

// structData exchanges a definition's records as the data file the patch maker ships:
// exporting writes them out, importing writes them back as one undoable edit.
func (p *Page) structData(
	editor *patch.Editor,
	definition *patch.Definition,
	st *installState,
) {
	ui.Row().
		Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
		Children(func() {
			ui.Button(locales.PatchesExportRecords()).
				Disabled(p.state.Busy || p.actions.ExportPatchData == nil).
				OnClick(binding.Action(func() {
					content, err := editor.ExportStruct(definition)
					if err != nil {
						st.err = err
						return
					}
					p.actions.ExportPatchData(
						patch.StructDataName(definition),
						content,
					)
				}))
			ui.Button(locales.PatchesImportRecords()).
				Disabled(p.state.Busy || p.actions.ImportPatchData == nil).
				OnClick(binding.Action(func() {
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
				}))
		})
}

// structExpand grows the table past the end of the image and repoints its slot,
// which is what the pinned page's list expansion does. A table given by address
// cannot move, so it cannot grow.
func (p *Page) structExpand(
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
	ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		ui.Text(locales.PatchesInstallExpand()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		components.TextDraft(
			p.state,
			binding.Text(&st.expand, ui.TextInput).
				Style(style.Width(68), style.Height(26), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).
				Label(locales.PatchesInstallExpand()).
				Tooltip(locales.PatchesInstallExpandHelp()).
				Disabled(p.state.Busy),
		)
		ui.Button(locales.PatchesInstallExpandRun()).
			Disabled(p.state.Busy).
			OnClick(binding.Action(func() {
				count, err := input.ParseInteger(st.expand)
				if err != nil {
					st.err = err
					return
				}
				st.plan, st.err = editor.PlanStructExpand(
					definition,
					int(count),
				)
			}))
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
	binding.Choice(&st.inputs[position], labels).
		Style(style.Grow(1), style.MinWidth(0), style.MaxWidth(style.Percent(
			100))).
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
